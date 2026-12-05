package firstparty

import (
	"fmt"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/LongTermSupport/actions-qa-ci/internal/finding"
	"github.com/LongTermSupport/actions-qa-ci/internal/record"
)

// ScopedRun is the identifier of the check that a QA workflow runs in the scope of the change,
// and its full suite only when a named trigger fires.
const ScopedRun = finding.ToolPrefix + ".scopedRun"

// eventCondition matches an expression that reads what started the run. In a QA workflow such a
// condition decides, by hand, when more runs: a full-run trigger outside the named set.
var eventCondition = regexp.MustCompile(`github\.(event_name|ref|ref_name|ref_type|head_ref|base_ref|event\.)`)

// eventGuard matches the expressions that read the event but name no full-run trigger: the draft
// state of a pull request and where its branch lives. They are removed before eventCondition is
// matched, so every other read of github.event stays a finding.
var eventGuard = regexp.MustCompile(`github\.event\.pull_request\.(draft|head\.repo\.(fork|full_name))\b`)

// decidesByEvent says whether a condition reads what started the run beyond the allowed guards.
func decidesByEvent(condition string) bool {
	return eventCondition.MatchString(eventGuard.ReplaceAllString(condition, ""))
}

// triggerEvents names, for each trigger, the event of on: it needs to fire at all.
var triggerEvents = map[string]string{
	record.TriggerManual:        "workflow_dispatch",
	record.TriggerScheduled:     "schedule",
	record.TriggerReleasePR:     "pull_request",
	record.TriggerReleaseBranch: "push",
	record.TriggerReleaseTag:    "push",
}

// CheckScopedRun is the check on one workflow against the standard of actionsqaci.scopedRun. A
// workflow that checks pull requests, or has a scope gate, is a QA workflow: it has a gate
// (a job running actions-qa scope whose answer a job output carries), some job's work reads the
// scope beyond skipping documentation, no job or step decides by itself on what started the run,
// and every full-run trigger the record declares can fire.
func CheckScopedRun(known func(id string) bool) func(file string) ([]finding.Finding, error) {
	return func(file string) ([]finding.Finding, error) {
		rec, err := loadRecord(known)
		if err != nil {
			return nil, err
		}
		top, err := readWorkflow(file)
		if err != nil || top == nil {
			return nil, err
		}

		on := triggers(top)
		_, jobs := entry(top, "jobs")
		if jobs == nil || jobs.Kind != yaml.MappingNode {
			return nil, nil
		}
		gates := docsGates(jobs)
		pr, checksPullRequests := on["pull_request"]
		if len(gates) == 0 {
			if !checksPullRequests || onlyCallsReusableWorkflows(jobs) {
				return nil, nil
			}
			message := fmt.Sprintf("this workflow checks pull requests and has no scope gate, so it runs the same work for every change. Give it a first job that runs actions-qa scope and exports its answer, every other job skipping on scope docs and reading it to choose its work, as `actions-qa rule-doc %s` shows", ScopedRun)
			f, err := newFinding(ScopedRun, file, pr.line, 1, message)
			if err != nil {
				return nil, err
			}

			return []finding.Finding{f}, nil
		}

		var found []finding.Finding
		report := func(line, column int, message string) error {
			f, err := newFinding(ScopedRun, file, line, column, message)
			if err == nil {
				found = append(found, f)
			}

			return err
		}

		if err := scopeReadFindings(jobs, gates, report); err != nil {
			return nil, err
		}
		if err := conditionFindings(jobs, gates, report); err != nil {
			return nil, err
		}
		if err := reachFindings(top, on, rec.FullRun, report); err != nil {
			return nil, err
		}
		finding.Sort(found)

		return found, nil
	}
}

// scopeReadFindings reports a gate whose answer no job's work reads: every change then runs the
// same work, which is the full suite on an ordinary change. A job reads it when the answer reaches
// its steps (env, with, run) or an if: that compares it with 'full'.
func scopeReadFindings(jobs *yaml.Node, gates map[string]docsGate, report func(int, int, string) error) error {
	for id, gate := range gates {
		if gate.consult == "" {
			continue // docsOnlyPush reports a gate whose answer is no job output
		}
		if readsScope(jobs, gates, gate.consult) {
			continue
		}
		message := fmt.Sprintf("job %s decides the scope of the change, but no job's work reads %s beyond skipping documentation, so every change runs the full suite. Pass it to the QA command (env: {SCOPE: ${{ %s }}}), or run the comprehensive job only when it is 'full'", id, gate.consult, gate.consult)
		if err := report(gate.key.Line, gate.key.Column, message); err != nil {
			return err
		}
	}

	return nil
}

func readsScope(jobs *yaml.Node, gates map[string]docsGate, consult string) bool {
	for i := 0; i+1 < len(jobs.Content); i += 2 {
		if _, isGate := gates[jobs.Content[i].Value]; isGate {
			continue
		}
		if jobReadsScope(resolve(jobs.Content[i+1]), consult) {
			return true
		}
	}

	return false
}

// choosesWork says whether a condition compares the scope with a value that picks what runs: a
// comparison with 'docs' alone only skips documentation.
func choosesWork(condition, consult string) bool {
	text := compact(condition)

	return strings.Contains(text, consult) && (strings.Contains(text, "'full'") || strings.Contains(text, "'changed'") || strings.Contains(text, `"full"`) || strings.Contains(text, `"changed"`))
}

// jobReadsScope says whether a job's work uses the scope: its if: or a step's chooses by 'full' or
// 'changed', the answer is passed to a called workflow or an action (with), is written in a script,
// or reaches an env variable that a step then uses.
func jobReadsScope(body *yaml.Node, consult string) bool {
	if body == nil || body.Kind != yaml.MappingNode {
		return false
	}
	if _, condition := entry(body, "if"); condition != nil && choosesWork(resolve(condition).Value, consult) {
		return true
	}
	if _, with := entry(body, "with"); with != nil && mentions(with, consult) {
		return true
	}
	jobVars := envNames(body, consult)
	_, steps := entry(body, "steps")
	if steps == nil || steps.Kind != yaml.SequenceNode {
		return false
	}
	for _, step := range steps.Content {
		step = resolve(step)
		if _, condition := entry(step, "if"); condition != nil && choosesWork(resolve(condition).Value, consult) {
			return true
		}
		if _, with := entry(step, "with"); with != nil && mentions(with, consult) {
			return true
		}
		_, run := entry(step, "run")
		script := ""
		if run != nil && run.Kind == yaml.ScalarNode {
			script = run.Value
		}
		if strings.Contains(compact(script), consult) {
			return true
		}
		if names := append(envNames(step, consult), jobVars...); len(names) > 0 && usesAny(script, names) {
			return true
		}
	}

	return false
}

// usesAny says whether a script names one of the variables as a word.
func usesAny(script string, names []string) bool {
	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = regexp.QuoteMeta(name)
	}

	return regexp.MustCompile(`\b(` + strings.Join(quoted, "|") + `)\b`).MatchString(script)
}

// envNames are the env variables of a job or step whose value holds the scope.
func envNames(owner *yaml.Node, consult string) []string {
	_, env := entry(owner, "env")
	if env == nil || env.Kind != yaml.MappingNode {
		return nil
	}
	var names []string
	for i := 0; i+1 < len(env.Content); i += 2 {
		if mentions(env.Content[i+1], consult) {
			names = append(names, env.Content[i].Value)
		}
	}

	return names
}

// mentions says whether a scalar under the node holds the text, whitespace removed.
func mentions(node *yaml.Node, text string) bool {
	node = resolve(node)
	if node == nil {
		return false
	}
	if node.Kind == yaml.ScalarNode {
		return strings.Contains(compact(node.Value), text)
	}
	for _, child := range node.Content {
		if mentions(child, text) {
			return true
		}
	}

	return false
}

// conditionFindings reports each if: that reads what started the run, of a QA job (one that needs
// a scope gate) or of its steps. A job that does not need a gate, such as a publish job after the
// QA, is not judged (dbf.json, scoped-run-publish-jobs-not-judged).
func conditionFindings(jobs *yaml.Node, gates map[string]docsGate, report func(int, int, string) error) error {
	check := func(owner *yaml.Node, what string) error {
		key, condition := entry(owner, "if")
		if key == nil || condition == nil || condition.Kind != yaml.ScalarNode || !decidesByEvent(condition.Value) {
			return nil
		}

		return report(key.Line, key.Column, fmt.Sprintf("%s decides by itself on what started the run (%s), a full-run condition outside the named triggers. Let actions-qa scope decide: declare the trigger in %s (fullRun.triggers: release-tag, release-pr, manual, judge-change, scheduled) and read the scope", what, strings.TrimSpace(condition.Value), record.Path))
	}

	for i := 0; i+1 < len(jobs.Content); i += 2 {
		id := jobs.Content[i].Value
		body := resolve(jobs.Content[i+1])
		if _, isGate := gates[id]; isGate || !needsAGate(body, gates) {
			continue
		}
		if err := check(body, "job "+id); err != nil {
			return err
		}
		_, steps := entry(body, "steps")
		if steps == nil || steps.Kind != yaml.SequenceNode {
			continue
		}
		for n, step := range steps.Content {
			if err := check(step, fmt.Sprintf("step %d of job %s", n+1, id)); err != nil {
				return err
			}
		}
	}

	return nil
}

// needsAGate says whether the job names a scope gate in its needs.
func needsAGate(body *yaml.Node, gates map[string]docsGate) bool {
	needs, needing := list(body, "needs")
	if !needing {
		return false
	}
	for _, need := range needs {
		if _, isGate := gates[need]; isGate {
			return true
		}
	}

	return false
}

// reachFindings reports, at on:, each declared trigger the workflow's events can never fire.
func reachFindings(top *yaml.Node, on map[string]trigger, f record.FullRun, report func(int, int, string) error) error {
	key, value := entry(top, "on")
	if key == nil || value == nil {
		return nil
	}
	var missing []string
	stated, ok := f.StatedTriggers()
	if !ok {
		return nil
	}
	for _, name := range stated {
		event, needs := triggerEvents[name]
		if !needs {
			continue
		}
		t, ok := on[event]
		if !ok || (name == record.TriggerReleaseTag && !admitsTags(t.config)) {
			missing = append(missing, fmt.Sprintf("%s (needs %s)", name, event))
		}
	}
	if len(missing) == 0 {
		return nil
	}

	return report(key.Line, key.Column, fmt.Sprintf("the project declares full-run triggers this workflow cannot fire: %s. Add the event (push with tags for release-tag), or, if the project does not use the trigger, leave it out of fullRun.triggers in %s", strings.Join(missing, ", "), record.Path))
}

// onlyCallsReusableWorkflows says whether every job calls a reusable workflow (job-level uses:),
// which carries its own scope job, so the workflow needs no gate of its own.
func onlyCallsReusableWorkflows(jobs *yaml.Node) bool {
	if len(jobs.Content) == 0 {
		return false
	}
	for i := 0; i+1 < len(jobs.Content); i += 2 {
		if _, uses := entry(resolve(jobs.Content[i+1]), "uses"); uses == nil {
			return false
		}
	}

	return true
}

// admitsTags says whether a push trigger starts the workflow for a tag.
func admitsTags(config *yaml.Node) bool {
	if written(config, "tags") || written(config, "tags-ignore") {
		return true
	}

	return !written(config, "branches") && !written(config, "branches-ignore")
}
