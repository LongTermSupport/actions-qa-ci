package firstparty

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/LongTermSupport/actions-qa-ci/internal/finding"
	"github.com/LongTermSupport/actions-qa-ci/internal/ghfilter"
	"github.com/LongTermSupport/actions-qa-ci/internal/gitindex"
	"github.com/LongTermSupport/actions-qa-ci/internal/glob"
	"github.com/LongTermSupport/actions-qa-ci/internal/record"
	"github.com/LongTermSupport/actions-qa-ci/internal/registry"
)

// The identifiers of the trigger-hygiene checks: what starts a workflow, and how often.
const (
	DocsOnlyPush      = finding.ToolPrefix + ".docsOnlyPush"
	PushConcurrency   = finding.ToolPrefix + ".pushConcurrency"
	WorkflowRunFanout = finding.ToolPrefix + ".workflowRunFanout"
	ScheduleBudget    = finding.ToolPrefix + ".scheduleBudget"
)

// dstar is the double star of a filter pattern, kept out of the literals below so that a
// pattern next to a slash never reads as a comment marker.
const dstar = "**"

// docsFilterExample is a paths filter that leaves documentation out and keeps the Markdown
// agents read as instructions in.
var docsFilterExample = fmt.Sprintf("paths: ['%[1]s', '!%[1]s.md', '!docs/%[1]s', '%[1]s/CLAUDE.md', '%[1]s/AGENTS.md']", dstar)

// TriggerRules returns the trigger-hygiene checks. known says whether an identifier belongs to
// a defence of this build, which the project record they read has to name.
func TriggerRules(known func(id string) bool) []registry.Rule {
	return []registry.Rule{{
		ID:      DocsOnlyPush,
		Summary: "A push that changes only documentation runs nothing: every push-triggered workflow has a paths or paths-ignore filter that leaves docs out, or a first job running actions-qa scope that every other job skips on",
		Check:   CheckDocsOnlyPush(known),
	}, {
		ID:      ScopedRun,
		Summary: "A QA workflow has an actions-qa scope gate, runs in the scope of the change, and runs its full suite only on a named trigger the project declares",
		Check:   CheckScopedRun(known),
	}, {
		ID:      PushConcurrency,
		Summary: "A workflow triggered by a push to the default branch has a concurrency group keyed so that runs on it collapse",
		Check:   CheckPushConcurrency,
	}, {
		ID:      EventConcurrencyKey,
		Summary: "A workflow that a branch push and a pull request both start, and that can cancel a run in progress, gives the two one concurrency group for a branch, and none where a job skips pushes off the default branch",
		Check:   CheckEventConcurrencyKey,
	}, {
		ID:      WorkflowRunFanout,
		Summary: "A job started by workflow_run gates on an allowlist of the watched run's conclusions, so a cancelled run starts nothing",
		Check:   CheckWorkflowRunFanout,
	}, {
		ID:      ScheduleBudget,
		Summary: "A workflow's cron schedules start no more runs a day than the budget, hourly unless the project record states less",
		Check:   CheckScheduleBudget(known),
	}}
}

// trigger is one event a workflow is triggered on: where it is written, and its configuration
// (nil when the event is named with none).
type trigger struct {
	line   int
	config *yaml.Node
}

// readWorkflow reads the top mapping of a workflow. A file that is not YAML, or whose top is not
// a mapping, gives nil and no error: actionsqaci.actionlint.syntax-check reports it, and these
// checks have nothing in it to judge. A file that cannot be read is an error.
func readWorkflow(file string) (*yaml.Node, error) {
	data, err := os.ReadFile(filepath.FromSlash(file))
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", file, err)
	}

	var document yaml.Node
	if yaml.Unmarshal(data, &document) != nil || len(document.Content) == 0 {
		return nil, nil
	}
	if top := resolve(document.Content[0]); top.Kind == yaml.MappingNode {
		return top, nil
	}

	return nil, nil
}

// entry is the key and the value of a key of a mapping, or two nils.
func entry(mapping *yaml.Node, key string) (*yaml.Node, *yaml.Node) {
	mapping = resolve(mapping)
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return nil, nil
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return mapping.Content[i], resolve(mapping.Content[i+1])
		}
	}

	return nil, nil
}

// triggers reads the events of a workflow's `on`, in any of its three forms.
func triggers(top *yaml.Node) map[string]trigger {
	found := map[string]trigger{}
	_, on := entry(top, "on")
	if on == nil {
		return found
	}

	switch on.Kind {
	case yaml.ScalarNode:
		found[on.Value] = trigger{line: on.Line}
	case yaml.SequenceNode:
		for _, item := range on.Content {
			item = resolve(item)
			found[item.Value] = trigger{line: item.Line}
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(on.Content); i += 2 {
			config := resolve(on.Content[i+1])
			if config != nil && config.Kind == yaml.ScalarNode && config.ShortTag() == "!!null" {
				config = nil
			}
			found[on.Content[i].Value] = trigger{line: on.Content[i].Line, config: config}
		}
	}

	return found
}

// list is the strings of a key of a mapping, and whether the key is there.
func list(mapping *yaml.Node, key string) ([]string, bool) {
	k, v := entry(mapping, key)
	if k == nil {
		return nil, false
	}

	var values []string
	switch v.Kind {
	case yaml.ScalarNode:
		if v.ShortTag() != "!!null" {
			values = append(values, v.Value)
		}
	case yaml.SequenceNode:
		for _, item := range v.Content {
			if item = resolve(item); item.Kind == yaml.ScalarNode {
				values = append(values, item.Value)
			}
		}
	}

	return values, true
}

// written says whether a key is in a mapping.
func written(mapping *yaml.Node, key string) bool {
	k, v := entry(mapping, key)

	return k != nil || v != nil
}

// tagsOnly says whether a push trigger is filtered to tags and not to branches, so a push of a
// branch never starts it and its paths filter does not apply.
func tagsOnly(config *yaml.Node) bool {
	tags := written(config, "tags") || written(config, "tags-ignore")
	branches := written(config, "branches") || written(config, "branches-ignore")

	return tags && !branches
}

// loadRecord reads the project record, or gives the defaults when the project has none. An
// invalid record is an error: a check never guesses what a broken record meant.
func loadRecord(known func(id string) bool) (*record.Record, error) {
	rec, err := record.Load(record.Path, known)
	if errors.Is(err, fs.ErrNotExist) {
		return &record.Record{}, nil
	}

	return rec, err
}

// CheckDocsOnlyPush is the check on one workflow: a finding for each event of the record's
// docsOnly.events (push unless stated) on which a change touching only one of the record's
// docsOnly.paths, less its inputs, would start the workflow, judged through its paths or
// paths-ignore filter as GitHub reads it. A workflow the record exempts has none. Given the
// project record itself, it is the check on the record's inputs and exempt entries
// (checkDocsOnlyRecord).
func CheckDocsOnlyPush(known func(id string) bool) func(file string) ([]finding.Finding, error) {
	return func(file string) ([]finding.Finding, error) {
		if file == record.Path {
			return checkDocsOnlyRecord(known, file)
		}

		rec, err := loadRecord(known)
		if err != nil {
			return nil, err
		}
		if rec.DocsOnly.Exempts(file) {
			return nil, nil
		}

		return docsOnlyFindings(rec, file)
	}
}

// docsOnlyFindings are the findings of the check on one workflow, exempt or not.
func docsOnlyFindings(rec *record.Record, file string) ([]finding.Finding, error) {
	top, err := readWorkflow(file)
	if err != nil || top == nil {
		return nil, err
	}

	on := triggers(top)
	var found []finding.Finding
	events := rec.DocsOnly.EffectiveEvents()
	// pull_request is the event branch protection measures required checks on, so a scope gate
	// is judged on it whatever docsOnly.events says; that event adds no "runs in full" finding
	// of its own unless the record asks for it (issue 71).
	judgedForGate := !slices.Contains(events, "pull_request")
	if judgedForGate {
		events = append(slices.Clone(events), "pull_request")
	}
	gateOnly := false
	for _, event := range events {
		t, ok := on[event]
		if !ok || (event == "push" && tagsOnly(t.config)) {
			continue
		}

		paths, filtered := list(t.config, "paths")
		ignore, ignoring := list(t.config, "paths-ignore")
		var runs []string
		for _, p := range rec.DocsOnly.EffectivePaths() {
			switch {
			case filtered && !ghfilter.Included(paths, p):
			case !filtered && ignoring && ghfilter.Ignored(ignore, p):
			default:
				runs = append(runs, p)
			}
		}
		if len(runs) == 0 {
			continue
		}
		if judgedForGate && event == "pull_request" {
			gateOnly = true

			continue
		}

		why := "its " + event + " trigger has no paths or paths-ignore filter. Add one that leaves documentation out and keeps instruction Markdown in"
		if filtered || ignoring {
			why = "its " + event + " filter lets it through. Make the filter leave documentation out"
		}
		message := fmt.Sprintf("a %s that changes only documentation (%s) runs this workflow in full: %s, for example %s. A workflow that must start for every push, because its jobs are required checks, instead has a first job that runs actions-qa scope and every other job skip on its answer, as `actions-qa rule-doc %s` shows. In %s, docsOnly.paths adds what a docs-only change touches, docsOnly.inputs names a documentation file the build or the tests read, and docsOnly.exempt names a workflow that must run for documentation, each input and exemption with its reason",
			event, strings.Join(runs, ", "), why, docsFilterExample, DocsOnlyPush, record.Path)
		f, err := newFinding(DocsOnlyPush, file, t.line, 1, message)
		if err != nil {
			return nil, err
		}
		found = append(found, f)
	}
	if len(found) == 0 && !gateOnly {
		return nil, nil
	}
	if gated, faults, err := docsGateFindings(top, file); gated || err != nil {
		return faults, err
	}
	if len(found) == 0 {
		return nil, nil
	}
	finding.Sort(found)

	return found, nil
}

// docsGateRun matches a run: script that asks `actions-qa scope` for its answer.
var docsGateRun = regexp.MustCompile(`(^|[\s/|;&(\x60"'])actions-qa["']?\s+scope(\s|$)`)

// runsGate says whether a script runs actions-qa scope: a line that echoes or prints its name
// alone, or is a comment, is not the command.
func runsGate(script string) bool {
	for _, line := range strings.Split(script, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		if (strings.HasPrefix(trimmed, "echo ") || strings.HasPrefix(trimmed, "printf ")) && !strings.ContainsAny(trimmed, "&;|") {
			continue
		}
		if docsGateRun.MatchString(trimmed) {
			return true
		}
	}

	return false
}

// skipsDocs says whether a job's if: skips a docs-only change by its gate's answer: every branch
// of an || compares the answer with 'docs' for inequality, or with 'changed' or 'full' for
// equality (or negates an equality with 'docs'), so no branch runs the job for documentation.
func skipsDocs(condition, consult string) bool {
	text := plainNegations(compact(condition), consult)
	if altersGroup(text, consult) {
		return false
	}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "(", ""), ")", "")
	for _, branch := range strings.Split(text, "||") {
		if !skipsOnBranch(branch, consult) {
			return false
		}
	}

	return true
}

// plainNegations rewrites each negated comparison of the answer, grouped on its own, that
// documentation fails into the comparison it stands for. Only one that stands alone as an operand
// is rewritten: behind another ! or beside a comparison it means something else.
func plainNegations(text, consult string) string {
	for _, quote := range []string{"'", `"`} {
		for negated, plain := range map[string]string{"=='docs'": "!='docs'", "!='full'": "=='full'", "!='changed'": "=='changed'"} {
			negated = strings.ReplaceAll(negated, "'", quote)
			plain = strings.ReplaceAll(plain, "'", quote)
			text = replaceOperand(text, "!("+consult+negated+")", consult+plain)
		}
	}

	return text
}

// replaceOperand replaces each occurrence of old that is a whole operand: bounded by the start or
// end of the condition, the braces of an expression, && , || or a parenthesis.
func replaceOperand(text, old, replacement string) string {
	var out strings.Builder
	for {
		before, after, found := strings.Cut(text, old)
		out.WriteString(before)
		if !found {
			return out.String()
		}
		written := out.String()
		opens := written == "" || hasAnySuffix(written, "${{", "&&", "||", "(")
		closes := after == "" || strings.HasPrefix(after, "&&") || strings.HasPrefix(after, "||") ||
			strings.HasPrefix(after, ")") || strings.HasPrefix(after, "}}")
		if opens && closes {
			out.WriteString(replacement)
		} else {
			out.WriteString(old)
		}
		text = after
	}
}

func hasAnySuffix(text string, suffixes ...string) bool {
	return slices.ContainsFunc(suffixes, func(suffix string) bool { return strings.HasSuffix(text, suffix) })
}

// altersGroup says whether a group holding the answer is negated or compared: what that skips is not
// evaluated, so it is not taken to skip documentation. A function's parentheses are not a group.
func altersGroup(text, consult string) bool {
	for open, c := range text {
		if c != '(' || functionName.MatchString(text[:open]) {
			continue
		}
		end, depth := len(text), 0
		for i, d := range text[open:] {
			switch d {
			case '(':
				depth++
			case ')':
				depth--
			}
			if depth == 0 {
				end = open + i

				break
			}
		}
		if !strings.Contains(text[open:end], consult) {
			continue
		}
		if hasAnySuffix(text[:open], "!", "=", "<", ">") {
			return true
		}
		if end < len(text) && comparesAfter.MatchString(text[end+1:]) {
			return true
		}
	}

	return false
}

var (
	functionName  = regexp.MustCompile(`[A-Za-z0-9_]$`)
	comparesAfter = regexp.MustCompile(`^(==|!=|<|>)`)
)

// skipsOnBranch says whether one operand of an || compares the answer so that documentation fails it.
func skipsOnBranch(branch, consult string) bool {
	for _, form := range []string{"!='docs'", `!="docs"`, "=='changed'", `=="changed"`, "=='full'", `=="full"`} {
		if strings.Contains(branch, consult+form) {
			return true
		}
	}

	return strings.Contains(branch, "!"+consult+"=='docs'") || strings.Contains(branch, "!"+consult+`=="docs"`)
}

// failedGateRuns says whether an if: lets the job run when the gate fails (its needs failed): it
// reads !cancelled() or always(), not a bare cancelled().
var failedGateRuns = regexp.MustCompile(`!\s*cancelled\(\)|\balways\(\)`)

// docsGate is a job whose step runs actions-qa scope, the scope gate: its key, and the expression another
// job's if: reads its answer with (needs.<job>.outputs.<output>), empty when no output of the job
// carries the step's answer.
type docsGate struct {
	key     *yaml.Node
	consult string
}

// compact is an expression with its whitespace removed, so it is compared as text.
func compact(text string) string { return strings.Join(strings.Fields(text), "") }

// docsGates finds the gate jobs of a workflow.
func docsGates(jobs *yaml.Node) map[string]docsGate {
	gates := map[string]docsGate{}
	for i := 0; i+1 < len(jobs.Content); i += 2 {
		id, body := jobs.Content[i], resolve(jobs.Content[i+1])
		_, steps := entry(body, "steps")
		if steps == nil || steps.Kind != yaml.SequenceNode {
			continue
		}
		for _, step := range steps.Content {
			_, run := entry(step, "run")
			if run == nil || run.Kind != yaml.ScalarNode || !runsGate(run.Value) {
				continue
			}
			gate := docsGate{key: id, consult: gateOutput(body, step, id.Value)}
			if _, seen := gates[id.Value]; !seen || gate.consult != "" {
				gates[id.Value] = gate
			}
		}
	}

	return gates
}

// gateOutput is the expression that reads the answer of a scope step from the job's outputs, or
// empty when the step has no id or no output of the job carries its answer.
func gateOutput(job, step *yaml.Node, jobID string) string {
	_, stepID := entry(step, "id")
	_, outputs := entry(job, "outputs")
	if stepID == nil || stepID.Kind != yaml.ScalarNode || stepID.Value == "" || outputs == nil || outputs.Kind != yaml.MappingNode {
		return ""
	}
	answer := "steps." + stepID.Value + ".outputs.scope"
	for j := 0; j+1 < len(outputs.Content); j += 2 {
		if value := resolve(outputs.Content[j+1]); value.Kind == yaml.ScalarNode && strings.Contains(compact(value.Value), answer) {
			return "needs." + jobID + ".outputs." + outputs.Content[j].Value
		}
	}

	return ""
}

// skipsOnGate is the set of jobs a docs-only change skips: each that needs a gate and whose if:
// reads its answer, and each that needs a job that skips and does not override the skip
// (overridesSkip). The second result is the set of gates whose answer some job reads.
func skipsOnGate(jobs *yaml.Node, gates map[string]docsGate) (map[string]bool, map[string]bool, map[string]bool) {
	skips, consulted, handled := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for changed := true; changed; {
		changed = false
		for i := 0; i+1 < len(jobs.Content); i += 2 {
			id, body := jobs.Content[i].Value, resolve(jobs.Content[i+1])
			if _, isGate := gates[id]; isGate || skips[id] {
				continue
			}
			condition := ""
			if _, ifNode := entry(body, "if"); ifNode != nil && ifNode.Kind == yaml.ScalarNode {
				condition = ifNode.Value
			}
			needs, needing := list(body, "needs")
			for _, need := range needs {
				gate, isGate := gates[need]
				if isGate && needing && !strings.Contains(compact(condition), gate.consult) && readsAnswer(body, gate.consult) {
					consulted[need], handled[id] = true, true

					continue
				}
				reads := needing && isGate && skipsDocs(condition, gate.consult)
				if reads {
					consulted[need] = true
				}
				if reads || (skips[need] && !overridesSkip(condition)) {
					skips[id], changed = true, true

					break
				}
			}
		}
	}

	return skips, consulted, handled
}

// readsGateDirectly says whether a job needs a gate and skips documentation by that gate's answer
// in its own if:, and returns the if:.
func readsGateDirectly(job *yaml.Node, gates map[string]docsGate) (bool, string, string) {
	_, ifNode := entry(job, "if")
	if ifNode == nil || ifNode.Kind != yaml.ScalarNode {
		return false, "", ""
	}
	needs, needing := list(job, "needs")
	if !needing {
		return false, "", ""
	}
	for _, need := range needs {
		if gate, isGate := gates[need]; isGate && skipsDocs(ifNode.Value, gate.consult) {
			return true, ifNode.Value, gate.consult
		}
	}

	return false, "", ""
}

// readsAnswer reports whether a job reads the gate's answer anywhere but its own if: and needs:
// (an input of a called workflow, env, a script, a step condition). Such a job decides for itself
// what a docs-only change runs, as the repository-wide defences do, so it need not skip.
func readsAnswer(node *yaml.Node, consult string) bool {
	node = resolve(node)
	switch node.Kind {
	case yaml.ScalarNode:
		return strings.Contains(compact(node.Value), consult)
	case yaml.SequenceNode:
		for _, item := range node.Content {
			if readsAnswer(item, consult) {
				return true
			}
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			if key := node.Content[i].Value; key == "name" || key == "id" {
				continue
			}
			if readsAnswer(node.Content[i+1], consult) {
				return true
			}
		}
	}

	return false
}

// matrixChecks reports whether a job's check names depend on its matrix: it has strategy.matrix and
// no name (GitHub appends the entry), or a name that reads the matrix. Skipped, it leaves one
// check per entry Expected.
func matrixChecks(job *yaml.Node) bool {
	_, strategy := entry(resolve(job), "strategy")
	if strategy == nil {
		return false
	}
	if _, matrix := entry(resolve(strategy), "matrix"); matrix == nil {
		return false
	}
	_, name := entry(job, "name")
	if name == nil {
		return true
	}
	name = resolve(name)

	return name.Kind == yaml.ScalarNode && strings.Contains(compact(name.Value), "matrix")
}

// docsGateFindings judges a workflow a docs-only change starts by its gate; the first result says
// whether it has one. A gate is a job that runs actions-qa scope and carries the answer in a
// job output, and every other job skips on it (skipsOnGate). A skipped job reports success, so
// the run meets a required check without running anything.
func docsGateFindings(top *yaml.Node, file string) (bool, []finding.Finding, error) {
	gated, found, err := docsGateJudgement(top, file)
	if !gated || err != nil {
		return gated, found, err
	}
	blind, err := renameFindings(top, file)
	if err != nil {
		return true, nil, err
	}
	found = append(found, blind...)
	finding.Sort(found)

	return true, found, nil
}

// The patterns blindListing reads a script with: a git diff command, the flags that make it list
// names, a line continuation, and the separators between commands.
var (
	gitDiff     = regexp.MustCompile(`\bgit\b.*(^|\s)diff(\s|$)`)
	listsNames  = regexp.MustCompile(`--name-(only|status)\b`)
	commandJoin = regexp.MustCompile(`\\\n`)
	commandSep  = regexp.MustCompile(`\|\||&&|[|;&]`)
)

// blindListing says whether a script lists the changed files with a git diff that has no
// --no-renames: a line continuation is joined first, a comment or an echo is no command, and each
// command of a pipeline or list is judged alone.
func blindListing(script string) bool {
	for _, line := range strings.Split(commandJoin.ReplaceAllString(script, " "), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "echo ") || strings.HasPrefix(trimmed, "printf ") {
			continue
		}
		for _, command := range commandSep.Split(trimmed, -1) {
			if gitDiff.MatchString(command) && listsNames.MatchString(command) && !strings.Contains(command, "--no-renames") {
				return true
			}
		}
	}

	return false
}

// renameFindings reports what a gate's own script gets wrong in measuring the change:
//   - it lists the changed files without --no-renames: git then lists a renamed file by its new
//     name alone, so moving main.go to docs/main.go shows only docs/main.go, which counts as
//     documentation, and the removal of code is judged docs-only;
//   - it measures from github.event.before without a merge-base: a push to a feature branch is
//     then measured from the last push, so a documentation-only commit carries an earlier red
//     code commit of the same branch through.
//
// One finding of each kind for each gate job.
func renameFindings(top *yaml.Node, file string) ([]finding.Finding, error) {
	_, jobs := entry(top, "jobs")
	if jobs == nil || jobs.Kind != yaml.MappingNode {
		return nil, nil
	}
	var found []finding.Finding
	for id, gate := range docsGates(jobs) {
		body := resolve(jobsBody(jobs, id))
		_, steps := entry(body, "steps")
		if steps == nil || steps.Kind != yaml.SequenceNode {
			continue
		}
		_, jobEnv := entry(body, "env")
		blind, lastPush := false, false
		for _, step := range steps.Content {
			_, run := entry(step, "run")
			if run == nil || run.Kind != yaml.ScalarNode || !runsGate(run.Value) {
				continue
			}
			blind = blind || blindListing(run.Value)
			_, stepEnv := entry(step, "env")
			reads := mentions(run, "github.event.before") || (stepEnv != nil && mentions(stepEnv, "github.event.before")) || (jobEnv != nil && mentions(jobEnv, "github.event.before"))
			lastPush = lastPush || (reads && !takesMergeBase(run.Value))
		}
		if blind {
			f, err := newFinding(DocsOnlyPush, file, gate.key.Line, gate.key.Column, fmt.Sprintf("job %s lists the changed files without --no-renames: git then lists a renamed file by its new name alone, so moving main.go to docs/main.go shows only docs/main.go (documentation) and the removal of code is judged docs-only. Write git diff --name-only --no-renames, which lists both sides of a rename", id))
			if err != nil {
				return nil, err
			}
			found = append(found, f)
		}
		if lastPush {
			f, err := newFinding(DocsOnlyPush, file, gate.key.Line, gate.key.Column, fmt.Sprintf("job %s measures from github.event.before, the last push, without a git merge-base: a push to a feature branch is then judged by its last commit alone, so a documentation-only commit carries an earlier code commit of the branch through unjudged. Measure a push to a branch other than the default from `git merge-base origin/<default> $GITHUB_SHA`, and a push to the default branch from github.event.before", id))
			if err != nil {
				return nil, err
			}
			found = append(found, f)
		}
	}

	return found, nil
}

// takesMergeBase says whether a script runs git merge-base: a comment that names it does not.
func takesMergeBase(script string) bool {
	for _, line := range strings.Split(script, "\n") {
		if trimmed := strings.TrimSpace(line); !strings.HasPrefix(trimmed, "#") && strings.Contains(trimmed, "merge-base") {
			return true
		}
	}

	return false
}

// jobsBody is the body of the job with the id.
func jobsBody(jobs *yaml.Node, id string) *yaml.Node {
	for i := 0; i+1 < len(jobs.Content); i += 2 {
		if jobs.Content[i].Value == id {
			return jobs.Content[i+1]
		}
	}

	return nil
}

// docsGateJudgement judges the jobs of a gated workflow against the gate: its answer is a job
// output, some job reads it, and every other job skips on it or handles it itself.
func docsGateJudgement(top *yaml.Node, file string) (bool, []finding.Finding, error) {
	_, jobs := entry(top, "jobs")
	if jobs == nil || jobs.Kind != yaml.MappingNode {
		return false, nil, nil
	}
	gates := docsGates(jobs)
	if len(gates) == 0 {
		return false, nil, nil
	}

	var found []finding.Finding
	report := func(at *yaml.Node, message string) error {
		f, err := newFinding(DocsOnlyPush, file, at.Line, at.Column, message)
		if err == nil {
			found = append(found, f)
		}

		return err
	}

	// A gate whose answer no job can read is fixed first: until it is, no job can skip on it.
	for id, gate := range gates {
		if gate.consult != "" {
			continue
		}
		if err := report(gate.key, fmt.Sprintf("job %s runs actions-qa scope, but no output of the job carries its answer, so no other job can skip on it; give the step an id and add to the job outputs: {scope: ${{ steps.<id>.outputs.scope }}}", id)); err != nil {
			return true, nil, err
		}
	}
	if len(found) > 0 {
		finding.Sort(found)

		return true, found, nil
	}

	skips, consulted, handled := skipsOnGate(jobs, gates)
	first := ""
	for id, gate := range gates {
		if first == "" || id < first {
			first = id
		}
		if !consulted[id] {
			if err := report(gate.key, fmt.Sprintf("job %s runs actions-qa scope, but its answer %s is never consulted: no job needs %s with an if: that reads it, so a docs-only change still runs every job", id, gate.consult, id)); err != nil {
				return true, nil, err
			}
		}
	}
	for i := 0; i+1 < len(jobs.Content); i += 2 {
		key := jobs.Content[i]
		body := resolve(jobs.Content[i+1])
		if _, caller := entry(body, "uses"); skips[key.Value] && (caller != nil || matrixChecks(body)) {
			message := fmt.Sprintf("job %s skips on the gate, but a skipped job reports no check of its own: a matrix job leaves one check per entry Expected. Run the job and skip its steps instead (step-level if: on %s), or give it a name that does not depend on the matrix", key.Value, gates[first].consult)
			if caller != nil {
				message = fmt.Sprintf("job %s skips on the gate, but a skipped job reports no check of its own: a call of a reusable workflow leaves its nested checks (%s / <inner job>) Expected. Run the call, pass the answer as an input (with: scope: ${{ %s }}) and let the called workflow skip its steps", key.Value, key.Value, gates[first].consult)
			}
			if err := report(key, message); err != nil {
				return true, nil, err
			}

			continue
		}
		if direct, condition, consult := readsGateDirectly(body, gates); direct && !failedGateRuns.MatchString(condition) {
			if err := report(key, fmt.Sprintf("job %s skips on the gate, but when the gate fails it is skipped too and reports success, so a failed gate runs nothing. Write its if: as ${{ !cancelled() && %s != 'docs' }}: an empty answer is not 'docs', so the job runs", key.Value, consult)); err != nil {
				return true, nil, err
			}

			continue
		}
		if _, isGate := gates[key.Value]; isGate || skips[key.Value] || handled[key.Value] {
			continue
		}
		if err := report(key, fmt.Sprintf("job %s runs for a docs-only change: it does not skip on the gate. Give it needs: %s and if: %s != 'docs', or make it need a job that does and leave the skip alone (no status function in its if: that replaces the implied success(), as always(), cancelled(), !failure() or !success() do)", key.Value, first, gates[first].consult)); err != nil {
			return true, nil, err
		}
	}
	if len(handled) == 0 && len(found) == 0 {
		pages, err := trackedDefencePages()
		if err != nil {
			return true, nil, err
		}
		if !pages {
			finding.Sort(found)

			return true, found, nil
		}

		if err := report(gates[first].key, fmt.Sprintf("a docs-only change runs the gate %s alone, but the repository tracks defence pages (docs/defences/*.md) and a generated agent summary that the repository-wide defences judge, and docs/** hides them from a Go-only run: orphaned or dangling pages merge green. Give a job needs: %s and read %s in a step's if: or script, so it runs `go tool go-qa run -t record -t suppression -t summary -t docs -t ci` when the scope is docs", first, first, gates[first].consult)); err != nil {
			return true, nil, err
		}
	}
	finding.Sort(found)

	return true, found, nil
}

// trackedDefencePages reports whether the repository tracks a defence page (docs/defences/*.md,
// the default documentation directory of go-qa projects). A directory that is not a repository
// tracks none; an index that cannot be read is an error, not a clean answer.
func trackedDefencePages() (bool, error) {
	root, err := workingRoot()
	if err != nil {
		return false, err
	}
	index, err := gitindex.Read(root)
	if err != nil {
		return false, err
	}

	return slices.ContainsFunc(index, func(e gitindex.Entry) bool {
		return e.IsRegular() && glob.Match("docs/defences/*.md", e.Path)
	}), nil
}

// checkDocsOnlyRecord is the check on the record's docsOnly inputs and exempt entries: a finding
// at each input that matches no tracked file, and at each exempt entry that names no tracked
// workflow or one the check would not report anyway. An entry that names nothing would narrow
// the check for a file added later without anyone deciding.
func checkDocsOnlyRecord(known func(id string) bool, recordFile string) ([]finding.Finding, error) {
	rec, err := record.Load(recordFile, known)
	if err != nil {
		return nil, err
	}
	d := rec.DocsOnly
	if len(d.Inputs) == 0 && len(d.Exempt) == 0 {
		return nil, nil
	}

	root, err := workingRoot()
	if err != nil {
		return nil, err
	}
	index, err := gitindex.Read(root)
	if err != nil {
		return nil, err
	}
	var tracked []string
	for _, entry := range index {
		if entry.IsRegular() {
			tracked = append(tracked, entry.Path)
		}
	}

	var found []finding.Finding
	report := func(line int, message string) error {
		f, err := newFinding(DocsOnlyPush, recordFile, max(line, 1), 1, message)
		if err == nil {
			found = append(found, f)
		}

		return err
	}

	for i, input := range d.Inputs {
		if slices.ContainsFunc(tracked, func(p string) bool { return glob.Match(input.Path, p) }) {
			continue
		}
		if err := report(input.Line, fmt.Sprintf("docsOnly input %d (%s) matches no tracked file; remove it, or name the documentation file the build or the tests read", i+1, input.Path)); err != nil {
			return nil, err
		}
	}

	for i, e := range d.Exempt {
		if !slices.Contains(tracked, e.Workflow) {
			if err := report(e.Line, fmt.Sprintf("docsOnly exempt entry %d names %s, and there is no tracked workflow there; remove it, or name the workflow that must run for documentation", i+1, e.Workflow)); err != nil {
				return nil, err
			}

			continue
		}
		would, err := docsOnlyFindings(rec, e.Workflow)
		if err != nil {
			return nil, err
		}
		top, err := readWorkflow(e.Workflow)
		if err != nil {
			return nil, err
		}
		ungated := false
		if top != nil {
			_, ungated = missingGate(top)
		}
		if len(would) == 0 && !ungated {
			if err := report(e.Line, fmt.Sprintf("docsOnly exempt entry %d (%s) excuses nothing: a docs-only change does not start that workflow, and it is no pull-request workflow without a scope gate; remove it", i+1, e.Workflow)); err != nil {
				return nil, err
			}
		}
	}
	finding.Sort(found)

	return found, nil
}

// defaultBranches are the branches taken for the default branch. The repository's own is not
// read, so master stands for it only where a filter names it (dbf.json,
// push-concurrency-default-branch-is-main).
var defaultBranches = []string{"main"}

// perRunContexts are the expression contexts that differ in every run, so a concurrency group
// built from one never holds two runs and collapses nothing.
var perRunContexts = []string{"github.sha", "github.run_id", "github.run_number", "github.run_attempt", "github.event.after", "github.event.head_commit.id"}

// admitsDefaultBranch says whether a push trigger starts the workflow for a push to the default
// branch: main, or master where the branches filter names it.
func admitsDefaultBranch(config *yaml.Node) bool {
	branches, filtered := list(config, "branches")
	namesMaster := filtered && slices.Contains(branches, "master") && ghfilter.Included(branches, "master")

	return admitsMain(config) || (namesMaster && !tagsOnly(config))
}

// admitsMain says whether a push trigger starts the workflow for a push to main.
func admitsMain(config *yaml.Node) bool {
	if tagsOnly(config) {
		return false
	}
	branches, filtered := list(config, "branches")
	ignore, ignoring := list(config, "branches-ignore")
	for _, name := range defaultBranches {
		switch {
		case filtered && ghfilter.Included(branches, name):
			return true
		case !filtered && ignoring && !ghfilter.Ignored(ignore, name):
			return true
		case !filtered && !ignoring:
			return true
		}
	}

	return false
}

// groupOf is the group of a concurrency value: the value itself when it is a string, else its
// group key. The second result says whether a group is written.
func groupOf(concurrency *yaml.Node) (string, bool) {
	switch {
	case concurrency == nil:
		return "", false
	case concurrency.Kind == yaml.ScalarNode:
		return concurrency.Value, strings.TrimSpace(concurrency.Value) != ""
	}
	_, group := entry(concurrency, "group")
	if group == nil || group.Kind != yaml.ScalarNode || strings.TrimSpace(group.Value) == "" {
		return "", false
	}

	return group.Value, true
}

// perRunOnPushOnly matches, in a group with its whitespace removed, the expression that keys a
// pull request's runs on the first arm and every other event's run on the second:
// github.event_name == 'pull_request' && <shared> || <per run>. The first arm holds no ||
// and does not leave the expression.
var perRunOnPushOnly = regexp.MustCompile(`\$\{\{github\.event_name=='pull_request'&&((?:[^|}]|\}[^|}])+?)\|\|[^|}]+\}\}`)

// cancelOnPullRequestOnly is the cancel-in-progress, whitespace removed, that cancels a
// superseded run of a pull request and never a run of any other event.
const cancelOnPullRequestOnly = "${{github.event_name=='pull_request'}}"

// perRunOf names the per-run context a concurrency value's group is built from, or is empty.
// A per-run value in the fallback arm of perRunOnPushOnly is not counted when the value also
// cancels on pull_request alone: then a pull request's runs collapse and every push's run is
// built to the end, which is that workflow's stated choice.
func perRunOf(concurrency *yaml.Node, group string) string {
	compact := asRead(strings.Join(strings.Fields(group), ""))
	_, cancel := entry(concurrency, "cancel-in-progress")
	if concurrency != nil && concurrency.Kind == yaml.MappingNode && cancel != nil && cancel.Kind == yaml.ScalarNode &&
		asRead(strings.Join(strings.Fields(cancel.Value), "")) == cancelOnPullRequestOnly {
		compact = perRunOnPushOnly.ReplaceAllString(compact, "$1")
	}

	return perRun(compact)
}

// perRun names the per-run context a group is built from, or is empty.
func perRun(group string) string {
	compact := asRead(strings.Join(strings.Fields(group), ""))
	for _, context := range perRunContexts {
		if strings.Contains(compact, context) {
			return context
		}
	}

	return ""
}

const perRunOnPushFix = "a run per push is kept only in the shape group: \"...${{ github.event_name == 'pull_request' && <shared value> || github.run_id }}\" with cancel-in-progress: \"${{ github.event_name == 'pull_request' }}\""

const concurrencyFix = "add at the top of the workflow concurrency: {group: \"${{ github.workflow }}-${{ github.ref }}\"}; cancel-in-progress stays this repository's choice (true cancels a superseded run, false lets the running one finish and keeps only the newest pending run); where a branch push and a pull request both start it, key on github.head_ref || github.ref_name instead, unless a job skips pushes off the default branch, when push lists only that branch (actionsqaci.eventConcurrencyKey)"

// CheckPushConcurrency is the check on one workflow triggered by a push to the default branch:
// a finding when it has no concurrency group, or one built from a value that differs in every
// run, so each such push runs to the end however many follow it. Jobs that each carry a group
// are accepted in place of a workflow-level one.
func CheckPushConcurrency(file string) ([]finding.Finding, error) {
	top, err := readWorkflow(file)
	if err != nil || top == nil {
		return nil, err
	}
	push, ok := triggers(top)["push"]
	if !ok || !admitsDefaultBranch(push.config) {
		return nil, nil
	}

	key, concurrency := entry(top, "concurrency")
	group, grouped := groupOf(concurrency)
	var message string
	line := push.line
	switch {
	case key == nil && everyJobHasAGroup(top):
		return nil, nil
	case key == nil:
		message = "pushes to the default branch start this workflow and it has no concurrency, so every push runs to the end however many follow it; " + concurrencyFix
	case !grouped:
		message, line = "pushes to the default branch start this workflow and its concurrency has no group, so nothing collapses; "+concurrencyFix, key.Line
	case perRunOf(concurrency, group) != "":
		message, line = fmt.Sprintf("pushes to the default branch start this workflow and its concurrency group is built from %s, which differs in every run, so no two runs share it and nothing collapses; %s; %s", perRunOf(concurrency, group), concurrencyFix, perRunOnPushFix), key.Line
	default:
		return nil, nil
	}

	f, err := newFinding(PushConcurrency, file, line, 1, message)
	if err != nil {
		return nil, err
	}

	return []finding.Finding{f}, nil
}

// everyJobHasAGroup says whether every job of the workflow has its own concurrency group that
// is not built per run.
func everyJobHasAGroup(top *yaml.Node) bool {
	_, jobs := entry(top, "jobs")
	if jobs == nil || jobs.Kind != yaml.MappingNode || len(jobs.Content) == 0 {
		return false
	}
	for i := 0; i+1 < len(jobs.Content); i += 2 {
		_, concurrency := entry(jobs.Content[i+1], "concurrency")
		group, grouped := groupOf(concurrency)
		if !grouped || perRunOf(concurrency, group) != "" {
			return false
		}
	}

	return true
}

var (
	conclusionAllowed = regexp.MustCompile(`workflow_run\.conclusion\s*==\s*'|'[a-z_]*'\s*==\s*github\.event\.workflow_run\.conclusion|contains\(.*workflow_run\.conclusion`)
	conclusionDenied  = regexp.MustCompile(`workflow_run\.conclusion\s*!=|!=\s*github\.event\.workflow_run\.conclusion|!\s*contains\(.*workflow_run\.conclusion|contains\(.*workflow_run\.conclusion[^()]*\)\s*(==\s*false|!=\s*true)`)
	// conclusionOperand is an operand of && that is the test and nothing more: a comparison of
	// the conclusion with a value, either way round, or a contains() of it.
	conclusionOperand = regexp.MustCompile(`^(github\.event\.workflow_run\.conclusion=='[a-z_]*'|'[a-z_]*'==github\.event\.workflow_run\.conclusion|contains\(.*workflow_run\.conclusion.*\)(==true)?)$`)
	statusOverride    = regexp.MustCompile(`(?i)\b(always|cancelled)\(\)`)
	statusOfNeeds     = regexp.MustCompile(`(?i)\b(success|failure)\(\)`)
	eventTest         = regexp.MustCompile(`^github\.event_name(==|!=)'([a-z_]*)'$`)
	eventTestReversed = regexp.MustCompile(`^'([a-z_]*)'(==|!=)github\.event_name$`)
)

// overridesSkip says whether a job's if: can run it although a job it needs was skipped. Any
// status check function replaces the implied success(): always() and cancelled() always may,
// and success() or failure() do unless every arm of the || requires one of them as it stands.
func overridesSkip(condition string) bool {
	if statusOverride.MatchString(condition) {
		return true
	}
	if !statusOfNeeds.MatchString(condition) {
		return false
	}

	return !requiresStatus(strings.TrimSuffix(strings.TrimPrefix(compact(condition), "${{"), "}}"))
}

// requiresStatus says whether each arm of the || in an expression, whitespace removed, has an
// operand of && that is success() or failure(), or a group that requires one the same way.
func requiresStatus(expression string) bool {
	for _, arm := range splitOutside(expression, "||") {
		required := slices.ContainsFunc(splitOutside(arm, "&&"), func(operand string) bool {
			if strings.HasPrefix(operand, "(") && strings.HasSuffix(operand, ")") {
				return requiresStatus(operand[1 : len(operand)-1])
			}

			return strings.EqualFold(operand, "success()") || strings.EqualFold(operand, "failure()")
		})
		if !required {
			return false
		}
	}

	return true
}

// allowlisted says whether a job condition admits the watched run's conclusions by naming them,
// and names none it refuses: a denylist (!= 'success') admits cancelled and skipped, and so may a
// negated or compared group that holds the test. Every arm of an || has to be gated.
func allowlisted(condition string) bool {
	// GitHub reads context names and compares strings without regard to case.
	condition = strings.ToLower(condition)
	expression := strings.TrimSuffix(strings.TrimPrefix(compact(condition), "${{"), "}}")

	return conclusionAllowed.MatchString(condition) && !conclusionDenied.MatchString(condition) &&
		!altersGroup(compact(condition), "workflow_run.conclusion") && gatesEveryArm(expression)
}

// gatesEveryArm says whether no arm of the || in an expression, whitespace removed, starts the
// job for a watched run whatever its conclusion: each needs an operand of its && that tests the
// conclusion, rules out the workflow_run event, or is a group gated the same way.
func gatesEveryArm(expression string) bool {
	for _, arm := range splitOutside(expression, "||") {
		gated := slices.ContainsFunc(splitOutside(arm, "&&"), func(operand string) bool {
			if strings.HasPrefix(operand, "(") && strings.HasSuffix(operand, ")") {
				return gatesEveryArm(operand[1 : len(operand)-1])
			}
			operator, name := "", ""
			if event := eventTest.FindStringSubmatch(operand); event != nil {
				operator, name = event[1], event[2]
			} else if event := eventTestReversed.FindStringSubmatch(operand); event != nil {
				operator, name = event[2], event[1]
			}
			if operator != "" {
				// == names another event, or != names this one.
				return (operator == "==") != strings.EqualFold(name, "workflow_run")
			}

			return isConclusionTest(operand)
		})
		if !gated {
			return false
		}
	}

	return true
}

// isConclusionTest says whether an operand of && is the conclusion test and nothing more.
func isConclusionTest(operand string) bool {
	if !conclusionOperand.MatchString(operand) {
		return false
	}
	call, found := strings.CutPrefix(strings.TrimSuffix(operand, "==true"), "contains(")

	return !found || closesAtEnd(call)
}

// closesAtEnd says whether the parenthesis already open before a text closes at its last
// character, so that the text is one call's arguments and not a call compared with another.
func closesAtEnd(text string) bool {
	depth, quoted := 1, false
	for i := 0; i < len(text); i++ {
		switch c := text[i]; {
		case c == '\'':
			quoted = !quoted
		case quoted:
		case c == '(':
			depth++
		case c == ')':
			depth--
			if depth == 0 {
				return i == len(text)-1
			}
		}
	}

	return false
}

// splitOutside cuts an expression at each separator that is outside every parenthesis and quoted
// string.
func splitOutside(expression, separator string) []string {
	var parts []string
	depth, quoted, start := 0, false, 0
	for i := 0; i < len(expression); i++ {
		switch c := expression[i]; {
		case c == '\'':
			quoted = !quoted
		case quoted:
		case c == '(':
			depth++
		case c == ')':
			depth--
		case depth == 0 && strings.HasPrefix(expression[i:], separator):
			parts = append(parts, expression[start:i])
			i += len(separator) - 1
			start = i + 1
		}
	}

	return append(parts, expression[start:])
}

// CheckWorkflowRunFanout is the check on one workflow started by workflow_run on a completed
// run: a finding at each job that runs whatever the watched run's conclusion was. A job is
// gated when its if: compares the conclusion with the values it wants, or when it needs a job
// and does not override the skip it inherits (overridesSkip).
func CheckWorkflowRunFanout(file string) ([]finding.Finding, error) {
	top, err := readWorkflow(file)
	if err != nil || top == nil {
		return nil, err
	}
	run, ok := triggers(top)["workflow_run"]
	if !ok {
		return nil, nil
	}
	if types, typed := list(run.config, "types"); typed && !slices.Contains(types, "completed") {
		return nil, nil
	}

	_, jobs := entry(top, "jobs")
	if jobs == nil || jobs.Kind != yaml.MappingNode {
		return nil, nil
	}
	var found []finding.Finding
	for i := 0; i+1 < len(jobs.Content); i += 2 {
		id, body := jobs.Content[i], resolve(jobs.Content[i+1])
		condition := ""
		if _, ifNode := entry(body, "if"); ifNode != nil && ifNode.Kind == yaml.ScalarNode {
			condition = ifNode.Value
		}
		needs, needing := list(body, "needs")
		inherits := needing && len(needs) > 0 && !overridesSkip(condition)
		if allowlisted(condition) || inherits {
			continue
		}

		message := fmt.Sprintf("job %s runs on every conclusion of the run it watches, cancelled and skipped included, so each superseded or cancelled run starts a runner for it. Gate it on the conclusions it is for, for example if: github.event.workflow_run.conclusion == 'failure'; if it must see every conclusion, record an exception in %s stating why", id.Value, record.Path)
		f, err := newFinding(WorkflowRunFanout, file, id.Line, id.Column, message)
		if err != nil {
			return nil, err
		}
		found = append(found, f)
	}
	finding.Sort(found)

	return found, nil
}

// CheckScheduleBudget is the check on one scheduled workflow: a finding when its cron schedules
// together start more runs a day than the record's scheduleBudget (hourly unless stated), and
// one at each cron this check cannot read, whose cadence is then unknown.
func CheckScheduleBudget(known func(id string) bool) func(file string) ([]finding.Finding, error) {
	return func(file string) ([]finding.Finding, error) {
		rec, err := loadRecord(known)
		if err != nil {
			return nil, err
		}
		top, err := readWorkflow(file)
		if err != nil || top == nil {
			return nil, err
		}
		schedule, ok := triggers(top)["schedule"]
		if !ok || schedule.config == nil || schedule.config.Kind != yaml.SequenceNode {
			return nil, nil
		}

		var found []finding.Finding
		total, first := 0, 0
		for _, item := range schedule.config.Content {
			_, cron := entry(item, "cron")
			if cron == nil || cron.Kind != yaml.ScalarNode {
				continue
			}
			if first == 0 {
				first = cron.Line
			}
			runs, readable := runsPerDay(cron.Value)
			if !readable {
				message := fmt.Sprintf("the cron %q cannot be read as five numeric fields, so how often it runs is unknown; write it with numbers, ranges, steps and lists, or record an exception in %s", cron.Value, record.Path)
				f, err := newFinding(ScheduleBudget, file, cron.Line, cron.Column, message)
				if err != nil {
					return nil, err
				}
				found = append(found, f)

				continue
			}
			total += runs
		}

		budget := rec.ScheduleBudget.EffectiveMaxRunsPerDay()
		if total > budget {
			message := fmt.Sprintf("the schedule starts %d runs a day, over the budget of %d; run it less often (17 * * * * is 24 a day, 41 0-23/6 * * * is 4), or, if it must run this often, record an exception in %s stating why", total, budget, record.Path)
			f, err := newFinding(ScheduleBudget, file, first, 1, message)
			if err != nil {
				return nil, err
			}
			found = append(found, f)
		}
		finding.Sort(found)

		return found, nil
	}
}

// cronFields are the bounds of the five fields of a cron expression, and the names the month
// and the day of the week may be written with.
var cronFields = []struct {
	low, high int
	names     []string
}{
	{0, 59, nil},
	{0, 23, nil},
	{1, 31, nil},
	{1, 12, []string{"JAN", "FEB", "MAR", "APR", "MAY", "JUN", "JUL", "AUG", "SEP", "OCT", "NOV", "DEC"}},
	{0, 6, []string{"SUN", "MON", "TUE", "WED", "THU", "FRI", "SAT"}},
}

// runsPerDay is the most runs a cron expression starts in a day: its minutes times its hours,
// on a day it runs at all. The second result is false for an expression it cannot read.
func runsPerDay(cron string) (int, bool) {
	fields := strings.Fields(cron)
	if len(fields) != len(cronFields) {
		return 0, false
	}

	counts := make([]int, len(fields))
	for i, field := range fields {
		n, readable := cronValues(field, cronFields[i].low, cronFields[i].high, cronFields[i].names)
		if !readable {
			return 0, false
		}
		counts[i] = n
	}

	return counts[0] * counts[1], true
}

// cronValues counts the distinct values one cron field selects.
func cronValues(field string, low, high int, names []string) (int, bool) {
	selected := map[int]bool{}
	for _, part := range strings.Split(field, ",") {
		base, step, stepped := part, 1, false
		if slash := strings.IndexByte(part, '/'); slash >= 0 {
			n, err := strconv.Atoi(part[slash+1:])
			if err != nil || n < 1 {
				return 0, false
			}
			base, step, stepped = part[:slash], n, true
		}

		from, to, readable := cronRange(base, stepped, low, high, names)
		if !readable {
			return 0, false
		}
		for v := from; v <= to; v += step {
			selected[v] = true
		}
	}

	return len(selected), true
}

// cronRange is the first and last value of one part of a field before its step: all of them for
// `*`, a range as written, and for a single value with a step, that value to the end.
func cronRange(base string, stepped bool, low, high int, names []string) (int, int, bool) {
	if base == "*" {
		return low, high, true
	}
	if a, b, isRange := strings.Cut(base, "-"); isRange {
		from, okFrom := cronNumber(a, low, high, names)
		to, okTo := cronNumber(b, low, high, names)

		return from, to, okFrom && okTo && from <= to
	}
	n, ok := cronNumber(base, low, high, names)
	if stepped {
		return n, high, ok
	}

	return n, n, ok
}

// cronNumber reads one value of a field, a number or a name, within its bounds.
func cronNumber(text string, low, high int, names []string) (int, bool) {
	for i, name := range names {
		if strings.EqualFold(text, name) {
			return low + i, true
		}
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < low || n > high {
		return 0, false
	}

	return n, true
}
