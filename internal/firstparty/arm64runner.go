package firstparty

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/LongTermSupport/actions-qa-ci/internal/finding"
	"github.com/LongTermSupport/actions-qa-ci/internal/record"
	"github.com/LongTermSupport/actions-qa-ci/internal/registry"
)

// Arm64Runner is the identifier of the check that a workflow building or testing code runs it on
// arm64 as well.
const Arm64Runner = finding.ToolPrefix + ".arm64Runner"

// arm64RunnerRule is the check that a code change is built and tested on arm64.
func arm64RunnerRule() registry.Rule {
	return registry.Rule{
		ID:      Arm64Runner,
		Summary: "A workflow that builds or tests code runs it on arm64 as well, unless the project record opts out with a reason",
		Check:   CheckArm64Runner,
	}
}

// codeEvents are the triggers that start a workflow for a change to the code: a workflow started
// by any of them is judged.
var codeEvents = []string{"push", "pull_request", "pull_request_target", "merge_group"}

// armHostedMacOS are the GitHub-hosted macOS labels that run on Apple silicon. A -large or -intel
// label runs on Intel and is not among them.
var armHostedMacOS = []string{"macos-14", "macos-15", "macos-26", "macos-latest"}

// armArchLabels are the labels a self-hosted runner, or a runner group, names its architecture with.
var armArchLabels = []string{"arm64", "aarch64"}

// matrixValue matches a runs-on, or one label of it, that is a single matrix value.
var matrixValue = regexp.MustCompile(`^\$\{\{\s*matrix\.([A-Za-z_][A-Za-z0-9_-]*)\s*\}\}$`)

// maxCombinations bounds the matrix a runner is resolved from; GitHub itself runs at most 256 jobs
// of one matrix, so a matrix larger than this is not read.
const maxCombinations = 4096

// armLabel says whether one runner label names an arm64 runner.
func armLabel(label string) bool {
	label = strings.ToLower(strings.TrimSpace(label))

	return strings.HasSuffix(label, "-arm") || slices.Contains(armHostedMacOS, label) || slices.Contains(armArchLabels, label)
}

// CheckArm64Runner is the check on one workflow that a push, a pull request or a merge queue
// starts: a finding at its jobs key when it has a job that runs code (a run: or a uses: step)
// and none of those jobs runs on an arm64 runner. A job that calls a reusable workflow is not
// judged, because its runner is chosen in the called workflow.
func CheckArm64Runner(file string) ([]finding.Finding, error) {
	top, err := readWorkflow(file)
	if err != nil || top == nil {
		return nil, err
	}
	on := triggers(top)
	if !slices.ContainsFunc(codeEvents, func(event string) bool { _, ok := on[event]; return ok }) {
		return nil, nil
	}
	jobsKey, jobs := entry(top, "jobs")
	if jobs == nil || jobs.Kind != yaml.MappingNode {
		return nil, nil
	}

	var code, unread []string
	for i := 0; i+1 < len(jobs.Content); i += 2 {
		id, body := jobs.Content[i].Value, resolve(jobs.Content[i+1])
		if written(body, "uses") || !runsCode(body) {
			continue
		}
		arm, readable := runsOnArm(body)
		if arm {
			return nil, nil
		}
		code = append(code, id)
		if !readable {
			unread = append(unread, "job "+id)
		}
	}
	if len(code) == 0 {
		return nil, nil
	}

	name := file
	if _, named := entry(top, "name"); named != nil && named.Kind == yaml.ScalarNode && named.Value != "" {
		name = fmt.Sprintf("%s (%s)", named.Value, file)
	}
	message := fmt.Sprintf("workflow %s builds or tests code in jobs %s and runs none of it on arm64. Run a code-running job on arm64 as well, for example strategy: {matrix: {runner: [ubuntu-24.04, ubuntu-24.04-arm]}} with runs-on: ${{ matrix.runner }}", name, strings.Join(code, ", "))
	if len(unread) > 0 {
		message += fmt.Sprintf(". The runner of %s could not be read (an expression this check does not resolve), so it is not taken to be arm64", strings.Join(unread, ", "))
	}
	message += fmt.Sprintf(". If the workflow must not run on arm64, an exception for %s with this path in %s declares it and states why, as `actions-qa rule-doc %s` shows", Arm64Runner, record.Path, Arm64Runner)
	f, err := newFinding(Arm64Runner, file, jobsKey.Line, jobsKey.Column, message)
	if err != nil {
		return nil, err
	}

	return []finding.Finding{f}, nil
}

// runsCode says whether a job has a step that runs a script or an action.
func runsCode(job *yaml.Node) bool {
	_, steps := entry(job, "steps")
	if steps == nil || steps.Kind != yaml.SequenceNode {
		return false
	}

	return slices.ContainsFunc(steps.Content, func(step *yaml.Node) bool {
		return written(step, "run") || written(step, "uses")
	})
}

// runsOnArm says whether some run of a job is on an arm64 runner. The second result is false when
// some runner of the job could not be read: an expression other than a matrix value, a matrix
// that is an expression, or a runs-on that is missing.
func runsOnArm(job *yaml.Node) (bool, bool) {
	_, runsOn := entry(job, "runs-on")
	if runsOn == nil {
		return false, false
	}
	values, readable := []*yaml.Node{runsOn}, true
	if runsOn.Kind == yaml.ScalarNode && strings.Contains(runsOn.Value, "${{") {
		key := matrixValue.FindStringSubmatch(strings.TrimSpace(runsOn.Value))
		if key == nil {
			return false, false
		}
		values, readable = matrixValues(job, key[1])
	}

	for _, value := range values {
		sets, ok := labelSets(job, value)
		readable = readable && ok
		if slices.ContainsFunc(sets, func(set []string) bool { return slices.ContainsFunc(set, armLabel) }) {
			return true, true
		}
	}

	return false, readable
}

// labelSets are the sets of labels one runs-on value selects a runner by: a label, a list of
// labels, or a group with its labels. A label that is a matrix value gives one set for each of
// its values. The second result is false when a label could not be read.
func labelSets(job, value *yaml.Node) ([][]string, bool) {
	value = resolve(value)
	switch value.Kind {
	case yaml.ScalarNode:
		if strings.Contains(value.Value, "${{") {
			return nil, false
		}

		return [][]string{{value.Value}}, true
	case yaml.SequenceNode:
		return listLabelSets(job, value)
	case yaml.MappingNode:
		labels, stated := list(value, "labels")
		if !stated {
			return [][]string{nil}, true
		}
		if slices.ContainsFunc(labels, func(label string) bool { return strings.Contains(label, "${{") }) {
			return nil, false
		}

		return [][]string{labels}, true
	}

	return nil, false
}

// listLabelSets are the label sets of a runs-on list, one for each value of a label that is a
// matrix value.
func listLabelSets(job, value *yaml.Node) ([][]string, bool) {
	sets, readable := [][]string{{}}, true
	for _, item := range value.Content {
		item = resolve(item)
		if item.Kind != yaml.ScalarNode {
			return nil, false
		}
		choices := []string{item.Value}
		if key := matrixValue.FindStringSubmatch(strings.TrimSpace(item.Value)); key != nil {
			nodes, ok := matrixValues(job, key[1])
			readable = readable && ok
			choices = nil
			for _, node := range nodes {
				if node = resolve(node); node != nil && node.Kind == yaml.ScalarNode {
					choices = append(choices, node.Value)
				}
			}
		} else if strings.Contains(item.Value, "${{") {
			return nil, false
		}
		var grown [][]string
		for _, set := range sets {
			for _, choice := range choices {
				grown = append(grown, append(slices.Clone(set), choice))
			}
		}
		sets = grown
	}

	return sets, readable
}

// matrixValues are the values a key of a job's matrix takes, as GitHub expands the matrix: every
// combination of the matrix's keys, less those an exclude entry matches in every key it names,
// with the value of the key in each include entry added. The second result is false when the
// values could not all be read: the matrix, the key, or the excludes are an expression, or the
// key is in neither the matrix nor an include. An include that is an expression adds values that
// are not known, but cannot remove those that are.
func matrixValues(job *yaml.Node, key string) ([]*yaml.Node, bool) {
	_, strategy := entry(job, "strategy")
	_, matrix := entry(strategy, "matrix")
	if matrix == nil || matrix.Kind != yaml.MappingNode {
		return nil, false
	}

	combinations := []map[string]*yaml.Node{{}}
	known := false
	var excludes, includes *yaml.Node
	for i := 0; i+1 < len(matrix.Content); i += 2 {
		name, values := matrix.Content[i].Value, resolve(matrix.Content[i+1])
		switch {
		case name == "exclude":
			excludes = values
		case name == "include":
			includes = values
		case values.Kind != yaml.SequenceNode && name == key:
			return nil, false
		default:
			// A key whose values are an expression takes one value that is not known (nil).
			options := []*yaml.Node{nil}
			if values.Kind == yaml.SequenceNode {
				options = values.Content
			}
			known = known || name == key
			if len(combinations)*len(options) > maxCombinations {
				return nil, false
			}
			var grown []map[string]*yaml.Node
			for _, combination := range combinations {
				for _, option := range options {
					next := maps.Clone(combination)
					next[name] = option
					grown = append(grown, next)
				}
			}
			combinations = grown
		}
	}

	combinations, ok := excluded(combinations, excludes)
	if !ok {
		return nil, false
	}
	var values []*yaml.Node
	if known {
		for _, combination := range combinations {
			values = append(values, combination[key])
		}
	}
	readable := true
	if includes != nil && includes.Kind != yaml.SequenceNode {
		readable = false
	} else if includes != nil {
		for _, include := range includes.Content {
			if _, value := entry(include, key); value != nil {
				values, known = append(values, value), true
			}
		}
	}

	return values, known && readable
}

// excluded is the combinations an exclude list leaves. The second result is false when the list,
// or a value an entry is compared with, is not known.
func excluded(combinations []map[string]*yaml.Node, excludes *yaml.Node) ([]map[string]*yaml.Node, bool) {
	if excludes == nil {
		return combinations, true
	}
	if excludes.Kind != yaml.SequenceNode {
		return nil, false
	}
	for _, exclude := range excludes.Content {
		exclude = resolve(exclude)
		if exclude.Kind != yaml.MappingNode {
			return nil, false
		}
		var kept []map[string]*yaml.Node
		for _, combination := range combinations {
			matches, certain := excludeMatches(exclude, combination)
			if !certain {
				return nil, false
			}
			if !matches {
				kept = append(kept, combination)
			}
		}
		combinations = kept
	}

	return combinations, true
}

// excludeMatches says whether an exclude entry matches a combination: every key it names has the
// same value there. The second result is false when a value compared is not known.
func excludeMatches(exclude *yaml.Node, combination map[string]*yaml.Node) (bool, bool) {
	for i := 0; i+1 < len(exclude.Content); i += 2 {
		value, present := combination[exclude.Content[i].Value]
		switch {
		case !present:
			return false, true
		case value == nil:
			return false, false
		case !sameNode(value, exclude.Content[i+1]):
			return false, true
		}
	}

	return true, true
}

// sameNode says whether two YAML values are equal: the same scalar text, or the same items or
// entries in the same order.
func sameNode(a, b *yaml.Node) bool {
	a, b = resolve(a), resolve(b)
	if a.Kind != b.Kind || len(a.Content) != len(b.Content) {
		return false
	}
	if a.Kind == yaml.ScalarNode {
		return a.Value == b.Value
	}
	for i := range a.Content {
		if !sameNode(a.Content[i], b.Content[i]) {
			return false
		}
	}

	return true
}
