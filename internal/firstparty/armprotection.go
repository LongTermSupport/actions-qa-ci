package firstparty

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/LongTermSupport/actions-qa-ci/internal/branchprotection"
	"github.com/LongTermSupport/actions-qa-ci/internal/check"
	"github.com/LongTermSupport/actions-qa-ci/internal/finding"
	"github.com/LongTermSupport/actions-qa-ci/internal/registry"
)

// ArmProtection is the identifier of the check, made only under --online, that the protection of the
// default branch exists, requires the arm64 leg of every job whose amd64 leg it requires, and
// requires only checks some job produces.
const ArmProtection = finding.ToolPrefix + ".armProtection"

// armProtectionRule is the registry entry of the check. It has no offline form: it reads the
// protection of the repository, which only the online lane does.
func armProtectionRule() registry.Rule {
	return registry.Rule{
		ID:      ArmProtection,
		Summary: "Under --online: the default branch is protected with required status checks, each job that has an arm64 leg has it required whenever another leg of it is, and every required check is one some job produces",
	}
}

// matrixName matches a matrix reference inside a job name: ${{ matrix.key }} or ${{ matrix.key.field }}.
var matrixName = regexp.MustCompile(`\$\{\{\s*matrix((?:\.[A-Za-z_][A-Za-z0-9_-]*)+)\s*\}\}`)

// producedCheck is the name of one check run a job leg reports, and whether the leg runs on arm64.
type producedCheck struct {
	name string
	arm  bool
}

// jobChecks are the check run names a step-running job reports, one for each leg of its matrix. The
// second result is false when a name or a runner could not be read, so the checks of the job are not
// known.
func jobChecks(id string, body *yaml.Node) ([]producedCheck, bool) {
	expanded := matrixLegs(body)
	names, known := jobNames(id, body, expanded)
	if !known {
		return nil, false
	}

	var checks []producedCheck
	for i, l := range expanded.combinations {
		arm, readable := legOnArm(body, l)
		if !readable {
			return nil, false
		}
		checks = append(checks, producedCheck{name: names[i], arm: arm})
	}

	return checks, true
}

// jobNames are the names GitHub gives the legs of a job, in the order of its combinations: the
// job's name (its id when it has none, or an empty one) with the matrix references replaced, or,
// when the name holds no expression, with the leg's values after it (legName). The second result is
// false when a name could not be read.
func jobNames(id string, body *yaml.Node, expanded legs) ([]string, bool) {
	template := id
	if name := valueOf(body, "name"); name != nil && name.Kind == yaml.ScalarNode && name.ShortTag() != "!!null" && name.Value != "" {
		template = name.Value
	}
	_, strategy := entry(body, "strategy")
	_, matrix := entry(strategy, "matrix")
	suffixed := matrix != nil && !strings.Contains(template, "${{")
	if !expanded.complete || !expanded.includesKnown {
		return nil, false
	}

	names := make([]string, 0, len(expanded.combinations))
	for i, l := range expanded.combinations {
		name, ok := expandName(template, l)
		if suffixed {
			name, ok = legName(template, matrix, expanded, i)
		}
		if !ok {
			return nil, false
		}
		names = append(names, name)
	}

	return names, true
}

// expandName replaces each matrix reference of a job name with its value in the leg. It is false
// when the name holds any other expression, or a reference the leg has no value for.
func expandName(template string, l leg) (string, bool) {
	known := true
	expanded := matrixName.ReplaceAllStringFunc(template, func(reference string) string {
		fields := strings.Split(strings.TrimPrefix(matrixName.FindStringSubmatch(reference)[1], "."), ".")
		value := l.lookup(fields)
		if value == nil || value.Kind != yaml.ScalarNode {
			known = false

			return reference
		}

		return value.Value
	})

	return expanded, known && !strings.Contains(expanded, "${{")
}

// pullRequestJob is a job of a workflow that a pull request starts, with the check names it reports.
type pullRequestJob struct {
	workflow string
	id       string
	key      *yaml.Node
	checks   []producedCheck
	known    bool
	calls    bool
	// callers are the names of the legs of a job that calls a reusable workflow.
	callers []string
	// filter is the filter of the workflow's trigger that keeps it from starting for some pull
	// request to the branch, or empty.
	filter string
}

// reports says whether a context is one of the job's check runs: one of its legs, or, for a job
// that calls a reusable workflow, a name under one of its legs.
func (j pullRequestJob) reports(context string) bool {
	return slices.ContainsFunc(j.checks, func(c producedCheck) bool { return c.name == context }) ||
		slices.ContainsFunc(j.callers, func(name string) bool { return strings.HasPrefix(context, name+" / ") })
}

// pullRequestJobs reads the jobs of every workflow directly in .github/workflows that a pull request
// starts. A workflow that cannot be read is an error: its checks, and so the verdict, are unknown.
func pullRequestJobs(root, branch string) ([]pullRequestJob, error) {
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(workflowDirectory)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("cannot list %s: %w", workflowDirectory, err)
	}

	var jobs []pullRequestJob
	for _, e := range entries {
		file := path.Join(workflowDirectory, e.Name())
		if !check.IsWorkflow(file) {
			continue
		}
		data, problem, err := readTemplateFile(root, file)
		if err != nil {
			return nil, err
		}
		if problem != "" {
			return nil, fmt.Errorf("%w: %s %s, so the checks it produces are unknown", check.ErrNotAnalysable, file, problem)
		}
		var document yaml.Node
		if err := yaml.Unmarshal(data, &document); err != nil || len(document.Content) == 0 || document.Content[0].Kind != yaml.MappingNode {
			return nil, fmt.Errorf("%w: %s is not a workflow, so the checks it produces are unknown", check.ErrNotAnalysable, file)
		}
		top := document.Content[0]
		if !triggersOnPullRequest(valueOf(top, "on")) {
			continue
		}
		jobsNode := valueOf(top, "jobs")
		if jobsNode == nil || jobsNode.Kind != yaml.MappingNode {
			continue
		}
		filter := startFilter(triggers(top)["pull_request"].config, branch)
		for i := 0; i+1 < len(jobsNode.Content); i += 2 {
			id, body := jobsNode.Content[i].Value, resolve(jobsNode.Content[i+1])
			j := pullRequestJob{workflow: file, id: id, key: jobsNode.Content[i], filter: filter}
			if written(body, "uses") {
				j.calls = true
				j.callers, j.known = jobNames(id, body, matrixLegs(body))
			} else {
				j.checks, j.known = jobChecks(id, body)
			}
			jobs = append(jobs, j)
		}
	}

	return jobs, nil
}

// CheckArmProtection is the check on the protection of the default branch, run once for the project
// whether or not it has a record. Its findings are at the record's path when they are about the
// protection as a whole, and at the job when they are about one job.
func CheckArmProtection(read ReadProtection) func(recordFile string) ([]finding.Finding, error) {
	return func(recordFile string) ([]finding.Finding, error) {
		protection, err := read(branchprotection.DefaultBranch)
		if err != nil {
			return nil, fmt.Errorf("%w: the protection of the default branch cannot be read: %w", check.ErrNotAnalysable, err)
		}
		root, err := workingRoot()
		if err != nil {
			return nil, err
		}
		jobs, err := pullRequestJobs(root, protection.Branch)
		if err != nil {
			return nil, err
		}

		var found []finding.Finding
		report := func(file string, line, column int, message string) error {
			f, err := newFinding(ArmProtection, file, line, column, message)
			if err == nil {
				found = append(found, f)
			}

			return err
		}

		if len(protection.Contexts) == 0 {
			message := fmt.Sprintf("the branch %s requires no status check, so no check, on any architecture, can stop a merge: protect it and require the checks of its pull request workflows, each architecture's leg included", protection.Branch)
			if err := report(recordFile, 1, 1, message); err != nil {
				return nil, err
			}

			return found, nil
		}

		required := map[string]bool{}
		for _, context := range protection.Contexts {
			required[context] = true
		}

		allKnown := true
		for _, j := range jobs {
			if !j.known {
				allKnown = false
			}
		}

		for _, j := range jobs {
			if !j.known || j.calls {
				continue
			}
			requiredOther, missingArm := "", ""
			for _, c := range j.checks {
				switch {
				case !c.arm && required[c.name] && requiredOther == "":
					requiredOther = c.name
				case c.arm && !required[c.name] && missingArm == "":
					missingArm = c.name
				}
			}
			if requiredOther == "" || missingArm == "" {
				continue
			}
			message := fmt.Sprintf("the branch %s requires %q, a leg of job %s, but not %q, its arm64 leg, so a merge does not wait for arm64: require it too", protection.Branch, requiredOther, j.id, missingArm)
			if err := report(j.workflow, j.key.Line, j.key.Column, message); err != nil {
				return nil, err
			}
		}

		if allKnown {
			for _, context := range protection.Contexts {
				always := func(j pullRequestJob) bool { return j.filter == "" && j.reports(context) }
				if slices.ContainsFunc(jobs, always) {
					continue
				}
				message := fmt.Sprintf("the branch %s requires %q, which no job of a pull request workflow reports, so it never appears and a merge waits for ever: remove it from the protection, or fix the name", protection.Branch, context)
				if at := slices.IndexFunc(jobs, func(j pullRequestJob) bool { return j.reports(context) }); at >= 0 {
					j := jobs[at]
					message = fmt.Sprintf("the branch %s requires %q, which job %s in %s reports, but its workflow's pull_request trigger does not start for every pull request to the branch, because of its %s filter, and a merge waits for a check that never appears: start the workflow for every pull request and skip inside it", protection.Branch, context, j.id, j.workflow, j.filter)
				}
				if err := report(recordFile, 1, 1, message); err != nil {
					return nil, err
				}
			}
		}
		finding.Sort(found)

		return found, nil
	}
}
