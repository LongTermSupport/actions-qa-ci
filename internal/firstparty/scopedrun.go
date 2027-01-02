package firstparty

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/LongTermSupport/actions-qa-ci/internal/finding"
	"github.com/LongTermSupport/actions-qa-ci/internal/gitindex"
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

var (
	// indexedProperty is a property written as an index, such as ['ref'], with the space before it.
	indexedProperty = regexp.MustCompile(`\s*\[\s*'([a-z0-9_-]+)'\s*\]`)
	spacedDot       = regexp.MustCompile(`\s*\.\s*`)
	// wholeContext is the github context or its event read whole, as toJSON takes it, or through
	// an index that asRead could not write as a property: what is read from it is not known.
	// A name that only ends in github, such as matrix.github or inputs.skip-github, is another.
	wholeContext = regexp.MustCompile(`(^|[^a-z0-9_.-])github(\.event)?\s*[\[),]`)
)

// asRead is a text in the one spelling its context names are matched in: GitHub reads them
// without regard to case, takes space around a dot, and reads an index as the property it names.
func asRead(text string) string {
	return indexedProperty.ReplaceAllString(spacedDot.ReplaceAllString(strings.ToLower(text), "."), ".$1")
}

// decidesByEvent says whether a condition reads what started the run beyond the allowed guards.
func decidesByEvent(condition string) bool {
	read := eventGuard.ReplaceAllString(asRead(condition), "")

	return eventCondition.MatchString(read) || wholeContext.MatchString(read)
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
// (a job running actions-qa scope whose answer a job output carries) unless the record's
// docsOnly.exempt declares that it runs in full on every change, some job's work reads the scope
// beyond skipping documentation or every QA job is declared indivisible (fullRun.indivisible), no
// job or step decides by itself on what started the run, and every full-run trigger the record
// declares can fire. Given the project record itself, it is the check on the record's indivisible
// entries (checkIndivisibleRecord).
func CheckScopedRun(known func(id string) bool) func(file string) ([]finding.Finding, error) {
	return func(file string) ([]finding.Finding, error) {
		if file == record.Path {
			return checkIndivisibleRecord(known, file)
		}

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
		if len(gates) == 0 {
			line, missing := missingGate(top)
			if !missing || rec.DocsOnly.Exempts(file) {
				return nil, nil
			}
			message := fmt.Sprintf("this workflow checks pull requests and has no scope gate, so it runs the same work for every change. Give it a first job that runs actions-qa scope and exports its answer, every other job skipping on scope docs and reading it to choose its work, as `actions-qa rule-doc %s` shows. A workflow whose work no change scope can narrow (a pull-request title check, a leak scan that must also see documentation) runs in full on every change by design: list it under docsOnly.exempt in %s with its reason. A workflow that already narrows its own work (its tool has its own diff mode or its own gate job) is not exempt: `actions-qa rule-doc %s`, the section \"A repository with a scope gate of its own\", shows how to feed it the gate's answer and keep its required check", ScopedRun, record.Path, ScopedRun)
			f, err := newFinding(ScopedRun, file, line, 1, message)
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

		if err := scopeReadFindings(jobs, gates, file, rec.FullRun, report); err != nil {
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

// missingGate says whether a workflow with no scope gate is a QA workflow that lacks one: it checks
// pull requests and has a job of its own, not only calls of reusable workflows, which carry their
// own gate. The line is that of its pull_request trigger.
func missingGate(top *yaml.Node) (int, bool) {
	pr, checksPullRequests := triggers(top)["pull_request"]
	_, jobs := entry(top, "jobs")
	if !checksPullRequests || jobs == nil || jobs.Kind != yaml.MappingNode || len(docsGates(jobs)) > 0 || onlyCallsReusableWorkflows(jobs) {
		return 0, false
	}

	return pr.line, true
}

// scopeReadFindings judges each job that runs actions-qa scope by itself, and reports one whose
// answer no work reads: what that call was asked to narrow then runs in full. The answer is read
// when it chooses work (jobReadsScope) in the job itself, through the scope step's output, or in
// a job that needs it, through a job output. A gate none of whose QA jobs reads it also passes
// when the record declares every one of them indivisible.
func scopeReadFindings(jobs *yaml.Node, gates map[string]docsGate, file string, fullRun record.FullRun, report func(int, int, string) error) error {
	for i := 0; i+1 < len(jobs.Content); i += 2 {
		id := jobs.Content[i].Value
		gate, isGate := gates[id]
		if !isGate {
			continue
		}
		body := dotted(jobs.Content[i+1])
		// Each scope step is judged by itself.
		unread := func(own string) bool {
			outputs := answerOutputs(id, body, own)
			// Where the answer is carried and other jobs need this one, the gate's own reading does
			// not speak for them, however they skip on it or whether they do at all.
			forOthers := len(outputs) > 0 && neededByAny(jobs, id)

			return !(!forOthers && jobReadsScope(body, own) ||
				slices.ContainsFunc(outputs, func(c string) bool { return readsScope(jobs, c) }))
		}
		own := scopeSteps(body)
		if len(own) > 0 && !slices.ContainsFunc(own, unread) ||
			(gate.consult != "" && allIndivisible(jobs, id, gate.consult, file, fullRun)) {
			continue
		}
		message := fmt.Sprintf("job %s runs actions-qa scope, but nothing reads its answer to choose work (skipping documentation alone is no choice), so every change but documentation runs the full suite. Give the step an id and let its output choose the work, in this job (if: steps.<id>.outputs.scope == 'full', or env: {SCOPE: ${{ steps.<id>.outputs.scope }}}) or, through a job output {scope: ${{ steps.<id>.outputs.scope }}}, in the jobs that need this one", id)
		if gate.consult != "" {
			message = fmt.Sprintf("job %s decides the scope of the change, but no job's work reads %s beyond skipping documentation, so every change runs the full suite. Let the answer choose the work: pass it to the QA command (env: {SCOPE: ${{ %s }}}, then ./qa --scope \"$SCOPE\"), or run the comprehensive job only when it is 'full'. Printing it, or testing it to print, chooses nothing. A job with no partial form (an install that proves nothing done in part) is declared in fullRun.indivisible in %s with its reason", id, gate.consult, gate.consult, record.Path)
		}
		if err := report(gate.key.Line, gate.key.Column, message); err != nil {
			return err
		}
	}

	return nil
}

// neededByAny says whether a job of the workflow names this one in its needs.
func neededByAny(jobs *yaml.Node, id string) bool {
	for i := 0; i+1 < len(jobs.Content); i += 2 {
		if needsJob(resolve(jobs.Content[i+1]), id) {
			return true
		}
	}

	return false
}

// scopeSteps are the expressions that read, in their own job, the output of each of its scope
// steps that has an id.
func scopeSteps(body *yaml.Node) []string {
	var consults []string
	for _, step := range jobSteps(body) {
		_, run := entry(step, "run")
		_, id := entry(step, "id")
		if run != nil && run.Kind == yaml.ScalarNode && runsGate(run.Value) && id != nil && id.Kind == yaml.ScalarNode && id.Value != "" {
			consults = append(consults, "steps."+id.Value+".outputs.scope")
		}
	}

	return consults
}

// captured matches a variable that takes what a command substitution prints.
var captured = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_]*)=["']?\$\(`)

// capturedAnswer is the variable that captures what actions-qa scope prints on the line, or
// empty: of several substitutions, the one still open where the command stands.
func capturedAnswer(line string) string {
	call := docsGateRun.FindStringIndex(line)
	if call == nil || !runsGate(line) {
		return ""
	}
	name := ""
	for _, m := range captured.FindAllStringSubmatchIndex(line, -1) {
		// The match of the call may begin at the substitution's own bracket, before m[1].
		if m[0] <= call[0] && open(line[m[1]:max(m[1], call[0])]) {
			name = line[m[2]:m[3]]
		}
	}

	return name
}

var (
	// quotedText matches an escaped character or a quoted string, whose brackets open and close
	// nothing.
	quotedText = regexp.MustCompile(`\\.|'[^']*'|"(?:\\.|[^"\\])*"`)
	// caseWord matches the word that opens a case, where a command can start.
	caseWord = regexp.MustCompile(`(?:^|[;&|(){]|\b(?:then|do|else)\s)\s*(case)\s+[^\s;]+\s+in\b`)
	esacWord = regexp.MustCompile(`\besac\b`)
	// beforeEsac matches what stands before an esac that closes a case: where a command can
	// start, after the in of a case with no arm, or after the word that closes a compound
	// command.
	beforeEsac = regexp.MustCompile(`(?:^|[;&|()]|\{\s|(?:^|[\s;&])\}|\b(?:then|do|else|in)\s|(?:^|[;&|])\s*(?:fi|done|esac))\s*$`)
)

// open says whether a substitution is still open after the text that follows its bracket. A
// bracket in quoted text counts for nothing, and neither does the ")" that ends the pattern of a
// case.
func open(text string) bool {
	text = quotedText.ReplaceAllString(text, "x")
	opens, closes := map[int]bool{}, map[int]bool{}
	for _, m := range caseWord.FindAllStringSubmatchIndex(text, -1) {
		opens[m[2]] = true
	}
	for _, m := range esacWord.FindAllStringIndex(text, -1) {
		closes[m[0]] = beforeEsac.MatchString(text[:m[0]])
	}
	depth := 1
	var cases []int // the depth each case still open was opened at
	for i, r := range text {
		switch {
		case opens[i]:
			cases = append(cases, depth)
		case closes[i] && len(cases) > 0: // an esac whose case was not seen closes none
			cases = cases[:len(cases)-1]
		case r == '(':
			depth++
		// At the depth its case was opened at, a ")" ends a pattern.
		case r == ')' && (len(cases) == 0 || depth > cases[len(cases)-1]):
			depth--
		}
		if depth == 0 {
			return false
		}
	}

	return true
}

// answerOutputs are the expressions that read, from a job that needs this one, each of its job
// outputs that holds the answer of one scope step, named by the expression own: the step's output,
// one a later step wrote it into again, or the variable of $GITHUB_ENV that holds it.
func answerOutputs(id string, body *yaml.Node, own string) []string {
	consults := []string{own}
	var carried []string // variables a step wrote to $GITHUB_ENV from the answer
	for _, step := range jobSteps(body) {
		_, run := entry(step, "run")
		if run == nil || run.Kind != yaml.ScalarNode {
			continue
		}
		_, stepID := entry(step, "id")
		identified := stepID != nil && stepID.Kind == yaml.ScalarNode && stepID.Value != ""
		names := append(append(envNames(body, consults), envNames(step, consults)...), carried...)
		if identified && own == "steps."+stepID.Value+".outputs.scope" {
			for _, line := range scriptLines(run.Value) {
				if name := capturedAnswer(line); name != "" {
					names = append(names, name)
				}
			}
		}
		read := scriptReadsScope(run.Value, consults, names)
		carried = append(carried, read.env...)
		if identified {
			for _, key := range read.outputs {
				consults = append(consults, "steps."+stepID.Value+".outputs."+key)
			}
		}
	}
	// A variable is read by its whole name: env.S is not what env.SHA reads.
	var variables []*regexp.Regexp
	for _, name := range append(envNames(body, consults), carried...) {
		variables = append(variables, regexp.MustCompile(`env\.`+regexp.QuoteMeta(name)+`($|[^A-Za-z0-9_-])`))
	}

	var outputs []string
	if _, written := entry(body, "outputs"); written != nil && written.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(written.Content); i += 2 {
			value := resolve(written.Content[i+1])
			if mentionsAny(value, consults) || slices.ContainsFunc(variables, func(v *regexp.Regexp) bool { return v.MatchString(compact(value.Value)) }) {
				outputs = append(outputs, "needs."+id+".outputs."+written.Content[i].Value)
			}
		}
	}

	return outputs
}

// jobSteps are the steps of a job.
func jobSteps(body *yaml.Node) []*yaml.Node {
	_, steps := entry(body, "steps")
	if steps == nil || steps.Kind != yaml.SequenceNode {
		return nil
	}
	out := make([]*yaml.Node, 0, len(steps.Content))
	for _, step := range steps.Content {
		out = append(out, resolve(step))
	}

	return out
}

// indexedOutput is an output read as an index, outputs['scope'].
var indexedOutput = regexp.MustCompile(`\boutputs\s*\[\s*'([A-Za-z0-9_-]+)'\s*\]`)

// dotted is a copy of the node with each output read as an index written as a property, as GitHub
// reads the two alike.
func dotted(node *yaml.Node) *yaml.Node {
	node = resolve(node)
	if node == nil {
		return nil
	}
	copied := *node
	if copied.Kind == yaml.ScalarNode {
		copied.Value = indexedOutput.ReplaceAllString(copied.Value, "outputs.$1")
	}
	copied.Content = make([]*yaml.Node, len(node.Content))
	for i, child := range node.Content {
		copied.Content[i] = dotted(child)
	}

	return &copied
}

// readsScope says whether the work of some job chooses by the expression, whether or not that job
// measures the change itself as well.
func readsScope(jobs *yaml.Node, consult string) bool {
	for i := 0; i+1 < len(jobs.Content); i += 2 {
		if jobReadsScope(dotted(jobs.Content[i+1]), consult) {
			return true
		}
	}

	return false
}

// qaJobs are the ids of the jobs that need the gate and skip documentation by its answer: the jobs
// the gate scopes.
func qaJobs(jobs *yaml.Node, gate, consult string) []string {
	var ids []string
	for i := 0; i+1 < len(jobs.Content); i += 2 {
		id, body := jobs.Content[i].Value, resolve(jobs.Content[i+1])
		if id == gate || !needsJob(body, gate) {
			continue
		}
		if _, condition := entry(body, "if"); condition != nil && condition.Kind == yaml.ScalarNode && skipsDocs(condition.Value, consult) {
			ids = append(ids, id)
		}
	}

	return ids
}

// allIndivisible says whether the gate scopes at least one job and the record declares every job
// it scopes indivisible: skipping documentation is then the only scope its jobs can honour.
func allIndivisible(jobs *yaml.Node, gate, consult, file string, fullRun record.FullRun) bool {
	ids := qaJobs(jobs, gate, consult)
	for _, id := range ids {
		if !fullRun.IsIndivisible(file, id) {
			return false
		}
	}

	return len(ids) > 0
}

// needsJob says whether the job names the other in its needs.
func needsJob(body *yaml.Node, other string) bool {
	needs, needing := list(body, "needs")

	return needing && slices.Contains(needs, other)
}

// choosesWork says whether a condition compares a reading of the scope, with == or !=, with a
// value that picks what runs, 'full' or 'changed', in every branch of an ||. A comparison with
// 'docs' alone only skips documentation, a 'full' that is not compared with the scope chooses
// nothing, and a branch of an || without the comparison (|| true) runs whatever the scope.
func choosesWork(condition string, consults []string) bool {
	text := strings.ReplaceAll(strings.ReplaceAll(compact(condition), "(", ""), ")", "")
	compares := func(branch string) bool {
		return slices.ContainsFunc(consults, func(c string) bool {
			reading := regexp.QuoteMeta(c)

			return regexp.MustCompile(reading + `[=!]=['"](full|changed)['"]|['"](full|changed)['"][=!]=` + reading).MatchString(branch)
		})
	}

	return !slices.ContainsFunc(strings.Split(text, "||"), func(branch string) bool { return !compares(branch) })
}

// jobDoesWork says whether a job does more than prepare and print: it calls a reusable workflow,
// or a step of it does work.
func jobDoesWork(body *yaml.Node, steps []*yaml.Node) bool {
	if _, uses := entry(body, "uses"); uses != nil {
		return true
	}

	return slices.ContainsFunc(steps, stepDoesWork)
}

// jobReadsScope says whether the scope chooses work the job does: its if: or a step's picks by
// 'full' or 'changed' and the job or step then does work (stepDoesWork); the answer is passed to
// a called workflow or an action (with); or a script uses it to choose a command (scriptReadsScope),
// directly, through an env variable, through $GITHUB_ENV to a later step, or through a step
// output ($GITHUB_OUTPUT) that a later step of the job reads.
func jobReadsScope(body *yaml.Node, consult string) bool {
	if body == nil || body.Kind != yaml.MappingNode {
		return false
	}
	consults := []string{consult}
	_, steps := entry(body, "steps")
	var stepList []*yaml.Node
	if steps != nil && steps.Kind == yaml.SequenceNode {
		for _, step := range steps.Content {
			stepList = append(stepList, resolve(step))
		}
	}
	// The output of a step of this job is there only for the steps after it.
	after, own := stepsAfter(stepList, consult)
	if own {
		stepList = after
	} else {
		if _, uses := entry(body, "uses"); uses != nil {
			if _, with := entry(body, "with"); with != nil && mentionsAny(with, consults) {
				return true
			}
		}
		if _, condition := entry(body, "if"); condition != nil && choosesWork(resolve(condition).Value, consults) && jobDoesWork(body, stepList) {
			return true
		}
	}

	var carried []string // variables a step wrote to $GITHUB_ENV from the scope
	for _, step := range stepList {
		if neverRuns(step) {
			continue
		}
		if _, condition := entry(step, "if"); condition != nil && choosesWork(resolve(condition).Value, consults) && stepDoesWork(step) {
			return true
		}
		if _, with := entry(step, "with"); with != nil && mentionsAny(with, consults) {
			return true
		}
		if _, uses := entry(step, "uses"); uses != nil && !preparation(step) && len(envNames(step, consults)) > 0 {
			return true // the scope given to this action alone, in its step's env, as with: gives it
		}
		_, run := entry(step, "run")
		if run == nil || run.Kind != yaml.ScalarNode {
			continue
		}
		names := append(append(envNames(body, consults), envNames(step, consults)...), carried...)
		read := scriptReadsScope(run.Value, consults, names)
		if read.chooses {
			return true
		}
		carried = append(carried, read.env...)
		if _, id := entry(step, "id"); id != nil && id.Kind == yaml.ScalarNode && id.Value != "" {
			for _, key := range read.outputs {
				consults = append(consults, "steps."+id.Value+".outputs."+key)
			}
		}
	}

	return false
}

// stepsAfter are the steps that follow the one whose scope output the expression reads, and
// whether it reads one of these steps at all.
func stepsAfter(steps []*yaml.Node, consult string) ([]*yaml.Node, bool) {
	for i, step := range steps {
		if _, id := entry(step, "id"); id != nil && id.Kind == yaml.ScalarNode && consult == "steps."+id.Value+".outputs.scope" {
			return steps[i+1:], true
		}
	}

	return nil, false
}

// neverRuns says whether a step's condition is written as false.
func neverRuns(step *yaml.Node) bool {
	_, condition := entry(step, "if")
	if condition == nil {
		return false
	}
	written := compact(resolve(condition).Value)

	return written == "false" || written == "${{false}}"
}

// stepDoesWork says whether a step does more than prepare and print: it runs an action that is not
// preparation (checkout, setup, cache, artifacts), or its script runs a command that is not a
// print or a no-op.
func stepDoesWork(step *yaml.Node) bool {
	if _, uses := entry(step, "uses"); uses != nil {
		return !preparation(step)
	}
	_, run := entry(step, "run")
	if run == nil || run.Kind != yaml.ScalarNode {
		return false
	}
	for _, line := range scriptLines(run.Value) {
		for _, c := range splitCommands(line) {
			if classify(c.text) == commandWork {
				return true
			}
		}
	}

	return false
}

// envNames are the env variables of a job or step whose value holds a reading of the scope.
func envNames(owner *yaml.Node, consults []string) []string {
	_, env := entry(owner, "env")
	if env == nil || env.Kind != yaml.MappingNode {
		return nil
	}
	var names []string
	for i := 0; i+1 < len(env.Content); i += 2 {
		if mentionsAny(env.Content[i+1], consults) {
			names = append(names, env.Content[i].Value)
		}
	}

	return names
}

// mentions says whether a scalar under the node holds the text, whitespace removed.
func mentions(node *yaml.Node, text string) bool { return mentionsAny(node, []string{text}) }

// mentionsAny says whether a scalar under the node holds one of the texts, whitespace removed.
func mentionsAny(node *yaml.Node, texts []string) bool {
	node = resolve(node)
	if node == nil {
		return false
	}
	if node.Kind == yaml.ScalarNode {
		text := compact(node.Value)

		return slices.ContainsFunc(texts, func(t string) bool { return strings.Contains(text, t) })
	}

	return slices.ContainsFunc(node.Content, func(child *yaml.Node) bool { return mentionsAny(child, texts) })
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

// checkIndivisibleRecord is the check on the record's fullRun.indivisible entries: a finding at
// each entry that names no tracked workflow, no job of it, a job of a workflow with no scope gate,
// a job that does not need the gate and skip documentation by it, or a job that reads the scope
// and so has a partial form. An entry that names nothing would excuse a job added later without
// anyone deciding.
func checkIndivisibleRecord(known func(id string) bool, recordFile string) ([]finding.Finding, error) {
	rec, err := record.Load(recordFile, known)
	if err != nil {
		return nil, err
	}
	if len(rec.FullRun.Indivisible) == 0 {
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
	tracked := map[string]bool{}
	for _, e := range index {
		if e.IsRegular() {
			tracked[e.Path] = true
		}
	}

	var found []finding.Finding
	for i, j := range rec.FullRun.Indivisible {
		if j.Workflow == "" || j.Job == "" {
			continue // an empty entry refuses the record, which Load reports
		}
		problem := ""
		if tracked[j.Workflow] {
			problem, err = indivisibleProblem(j)
			if err != nil {
				return nil, err
			}
		} else {
			problem = fmt.Sprintf("names %s, and there is no tracked workflow there; remove it, or name the workflow the job is in", j.Workflow)
		}
		if problem == "" {
			continue
		}
		f, err := newFinding(ScopedRun, recordFile, max(j.Line, 1), 1, fmt.Sprintf("fullRun indivisible entry %d (job %s of %s) %s", i+1, j.Job, j.Workflow, problem))
		if err != nil {
			return nil, err
		}
		found = append(found, f)
	}
	finding.Sort(found)

	return found, nil
}

// indivisibleProblem is what makes an indivisible entry name no indivisible job, or empty.
func indivisibleProblem(j record.IndivisibleJob) (string, error) {
	top, err := readWorkflow(j.Workflow)
	if err != nil {
		return "", err
	}
	var jobs *yaml.Node
	if top != nil {
		_, jobs = entry(top, "jobs")
	}
	if jobs == nil || jobs.Kind != yaml.MappingNode {
		return "names a workflow that has no jobs; remove it", nil
	}
	gates := docsGates(jobs)
	if len(gates) == 0 {
		return fmt.Sprintf("excuses nothing: %s has no scope gate, so there is no scope for the job to honour; give the workflow a gate, or, if it runs in full on every change by design, list it under docsOnly.exempt instead", j.Workflow), nil
	}
	_, body := entry(jobs, j.Job)
	if body == nil {
		return fmt.Sprintf("excuses nothing: %s has no job %s; name the job by its id, or remove the entry", j.Workflow, j.Job), nil
	}
	for id, gate := range gates {
		if gate.consult == "" || !slices.Contains(qaJobs(jobs, id, gate.consult), j.Job) {
			continue
		}
		if jobReadsScope(resolve(body), gate.consult) {
			return "excuses nothing: the job reads the scope beyond skipping documentation, so it has a partial form; remove the entry", nil
		}

		return "", nil
	}

	return "excuses nothing: the job does not need the scope gate and skip documentation by it; write its if: as ${{ !cancelled() && needs.<gate>.outputs.scope != 'docs' }}, or remove the entry", nil
}

// scopeRead is what a script does with the scope: whether it chooses a command by it, and the
// variables ($GITHUB_ENV) and step outputs ($GITHUB_OUTPUT) it hands the scope on in.
type scopeRead struct {
	chooses      bool
	env, outputs []string
}

// scopeExpression stands in a script for an expression that reads the scope.
const scopeExpression = "ACTIONS_QA_SCOPE_EXPRESSION"

// expression matches a ${{ }} expression written into a script.
var expression = regexp.MustCompile(`\$\{\{[^}]*\}\}`)

// assigned matches the variable a NAME=value text assigns.
var assigned = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_]*)=`)

// assignmentWord matches a word of a command that is an assignment, NAME=value.
var assignmentWord = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// scriptReadsScope reads a run: script line by line for what it does with the scope, given the
// expressions that read it and the variables that hold it. The scope chooses a command when it is
// in the words of a command that is not a print or a no-op; when a test of it ([, [[, test, case)
// is followed on its line, or in the if, case or loop it opens, by such a command; or when a print
// of it is piped into one. A pure assignment hands the scope to the variable assigned, for the
// lines after it. A print of it into $GITHUB_ENV or $GITHUB_OUTPUT hands it to later steps.
// Anything else (a print, a no-op, a comment, a test that only guards prints) chooses nothing.
func scriptReadsScope(script string, consults, names []string) scopeRead {
	script = expression.ReplaceAllStringFunc(script, func(e string) string {
		if slices.ContainsFunc(consults, func(c string) bool { return strings.Contains(compact(e), c) }) {
			return "$" + scopeExpression
		}

		return e
	})
	names = append(slices.Clone(names), scopeExpression)

	var read scopeRead
	lines := scriptLines(script)
	for i, line := range lines {
		commands := splitCommands(line)
		refers := func(c command) bool { return refersTo(c.text, names) }
		if !slices.ContainsFunc(commands, refers) {
			continue
		}
		for n, c := range commands {
			if !refers(c) {
				continue
			}
			switch kind := classify(c.text); kind {
			case commandWork:
				read.chooses = true
			case commandAssign:
				for _, m := range assigned.FindAllStringSubmatch(c.text, -1) {
					names = append(names, m[1])
				}
			case commandTest:
				read.chooses = read.chooses || testChoosesWork(c, commands[n+1:], n == 0, lines[i+1:])
			case commandPrint:
				if pipedIntoWork(commands[n+1:]) {
					read.chooses = true
				}
				handed := handedOn(c.text, names)
				if strings.Contains(line, "GITHUB_ENV") {
					read.env = append(read.env, handed...)
				}
				if strings.Contains(line, "GITHUB_OUTPUT") {
					read.outputs = append(read.outputs, handed...)
				}
			}
		}
	}

	return read
}

var (
	// shellWord matches one word of a command, quotes and all.
	shellWord = regexp.MustCompile(`(?:[^\s"']+|"[^"]*"|'[^']*')+`)
	// namedWord matches a word that is itself NAME=value.
	namedWord = regexp.MustCompile(`^["']?([A-Za-z_][A-Za-z0-9_]*)=`)
)

// handedOn are the names a print hands the scope on in: those of its NAME=value words that expand
// it, a word holding several lines (echo -e "a=1\nb=$X") being read line by line, or, where none
// does (a printf whose format names them), every name the text assigns.
func handedOn(text string, names []string) []string {
	var out []string
	for _, word := range shellWord.FindAllString(text, -1) {
		for _, written := range strings.Split(strings.ReplaceAll(word, `\n`, "\n"), "\n") {
			if m := namedWord.FindStringSubmatch(written); m != nil && refersTo(written, names) {
				out = append(out, m[1])
			}
		}
	}
	if len(out) > 0 {
		return out
	}
	for _, m := range assigned.FindAllStringSubmatch(text, -1) {
		out = append(out, m[1])
	}

	return out
}

// refersTo says whether a command expands one of the variables ($NAME or ${NAME...}).
func refersTo(text string, names []string) bool {
	return slices.ContainsFunc(names, func(name string) bool {
		return regexp.MustCompile(`\$\{?#?` + regexp.QuoteMeta(name) + `\b`).MatchString(text)
	})
}

// choice matches a value of the scope that picks what runs.
var choice = regexp.MustCompile(`\b(full|changed)\b`)

// testChoosesWork says whether a test of the scope chooses work: it compares the scope with
// 'full' or 'changed' (a test of presence, or of 'docs' alone, chooses nothing), and a command that
// does work runs on its answer: chained after it with && or ||, in the arm of a one-line case, or,
// for a test that opens an if, a loop or a case, anywhere in the block it opens. A test whose
// answer a ; discards chooses nothing.
func testChoosesWork(test command, rest []command, first bool, following []string) bool {
	if first && firstWord(test.text) == "case" {
		var texts []string
		if at := strings.Index(test.text, " in "); at >= 0 {
			texts = append(texts, test.text[at+len(" in "):])
		}
		for _, c := range rest {
			texts = append(texts, c.text)
		}
		if !slices.ContainsFunc(rest, closes) {
			for _, line := range blockLines(following) {
				for _, c := range splitCommands(line) {
					texts = append(texts, c.text)
				}
			}
		}

		return armChoosesWork(texts)
	}
	if !choice.MatchString(test.text) {
		return false
	}
	if first && opensBlock(test.text) {
		if end := slices.IndexFunc(rest, closes); end >= 0 {
			rest = rest[:end] // the block closes on its own line: what follows is not in it
		} else if slices.ContainsFunc(blockLines(following), lineDoesWork) {
			return true
		}

		return slices.ContainsFunc(rest, func(c command) bool { return classify(c.text) == commandWork })
	}
	for _, c := range rest {
		if c.sep == ";" {
			return false
		}
		if classify(c.text) == commandWork {
			return true
		}
	}

	return false
}

// closes says whether a command closes a block: fi, done or esac.
func closes(c command) bool {
	switch firstWord(c.text) {
	case "fi", "done", "esac":
		return true
	}

	return false
}

// armChoosesWork says whether, of the commands of a case's arms in order, one that does work sits
// in an arm whose pattern names full or changed. The arm a command is in is the last pattern seen.
func armChoosesWork(texts []string) bool {
	pattern := ""
	for _, text := range texts {
		text = strings.TrimSpace(text)
		if firstWord(text) == "esac" {
			return false
		}
		if p := casePattern.FindString(text); p != "" {
			pattern, text = p, text[len(p):]
		}
		if choice.MatchString(pattern) && classify(text) == commandWork {
			return true
		}
	}

	return false
}

// lineDoesWork says whether a line runs a command that is not a print or a no-op.
func lineDoesWork(line string) bool {
	return slices.ContainsFunc(splitCommands(line), func(c command) bool { return classify(c.text) == commandWork })
}

// pipedIntoWork says whether a print's output is piped into a command that does work.
func pipedIntoWork(rest []command) bool {
	for _, c := range rest {
		if !c.piped {
			return false
		}
		if classify(c.text) == commandWork {
			return true
		}
	}

	return false
}

// opensBlock says whether a command opens an if, a loop or a case whose body it controls.
func opensBlock(text string) bool {
	switch firstWord(text) {
	case "if", "elif", "while", "until", "case":
		return true
	}

	return false
}

// blockLines are the lines of the body of the block opened on the line before them, up to the
// fi, done or esac that closes it.
func blockLines(lines []string) []string {
	depth := 0
	for i, line := range lines {
		for _, c := range splitCommands(line) {
			switch firstWord(c.text) {
			case "if", "while", "until", "for", "case", "select":
				depth++
			case "fi", "done", "esac":
				depth--
				if depth < 0 {
					return lines[:i]
				}
			}
		}
	}

	return lines
}

func firstWord(text string) string {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return ""
	}

	return fields[0]
}

// scriptLines are the logical lines of a script: a line ending in a backslash is joined to the
// next, and a comment is removed.
func scriptLines(script string) []string {
	var lines []string
	pending := ""
	for _, line := range strings.Split(script, "\n") {
		if strings.HasSuffix(line, "\\") {
			pending += strings.TrimSuffix(line, "\\") + " "

			continue
		}
		lines = append(lines, withoutComment(pending+line))
		pending = ""
	}
	if pending != "" {
		lines = append(lines, withoutComment(pending))
	}

	return lines
}

// withoutComment is a line up to a # that starts a word outside quotes.
func withoutComment(line string) string {
	var quote rune
	for i, r := range line {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '\'' || r == '"':
			quote = r
		case r == '#' && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t'):
			return line[:i]
		}
	}

	return line
}

// command is one simple command of a line, and the separator before it: empty for the first, or
// ;, &&, || or |. A command after | is fed by a pipe.
type command struct {
	text, sep string
	piped     bool
}

// splitCommands splits a line at ;, &&, || and |, outside quotes.
func splitCommands(line string) []command {
	var out []command
	var quote byte
	start, sep := 0, ""
	flush := func(end int, next string) {
		out = append(out, command{text: strings.TrimSpace(line[start:end]), sep: sep, piped: sep == "|"})
		sep = next
	}
	for i := 0; i < len(line); i++ {
		b := line[i]
		switch {
		case quote != 0:
			if b == quote {
				quote = 0
			}
		case b == '\'' || b == '"':
			quote = b
		case b == ';':
			flush(i, ";")
			start = i + 1
		case (b == '&' || b == '|') && i+1 < len(line) && line[i+1] == b:
			flush(i, line[i:i+2])
			start = i + 2
			i++
		case b == '|':
			flush(i, "|")
			start = i + 1
		}
	}
	flush(len(line), "")

	return out
}

// The kinds of a simple command.
const (
	commandNone = iota
	commandAssign
	commandPrint
	commandTest
	commandWork
)

// prints are the commands, by base name, that only print or do nothing.
var prints = []string{"echo", "printf", ":", "true", "false", "sleep", "cat", "tee", "break", "continue", "return"}

// keywords lead a command without being it.
var keywords = []string{"if", "elif", "then", "else", "do", "while", "until", "!", "{", "(", "time"}

// closers end a block and run nothing.
var closers = []string{"fi", "done", "esac", "}", ")", ""}

// casePattern matches the pattern that starts an arm of a case.
var casePattern = regexp.MustCompile(`^\(?[^\s()$]*\)\s*`)

// classify says what kind of command a simple command is.
func classify(text string) int {
	words := strings.Fields(casePattern.ReplaceAllString(strings.TrimSpace(text), ""))
	for len(words) > 0 && slices.Contains(keywords, words[0]) {
		words = words[1:]
	}
	if len(words) == 0 || slices.Contains(closers, words[0]) {
		return commandNone
	}
	switch words[0] {
	case "[", "[[", "test", "case":
		return commandTest
	case "export", "local", "readonly", "declare", "typeset":
		words = words[1:]
		for len(words) > 0 && strings.HasPrefix(words[0], "-") {
			words = words[1:]
		}
		if len(words) == 0 {
			return commandNone
		}
	}
	for len(words) > 0 && assignmentWord.MatchString(words[0]) {
		words = words[1:]
	}
	switch {
	case len(words) == 0:
		return commandAssign
	}
	for len(words) > 1 && slices.Contains(wrappers, words[0]) {
		words = words[1:]
		for len(words) > 1 && strings.HasPrefix(words[0], "-") {
			words = words[1:]
		}
	}
	name := words[0][strings.LastIndex(words[0], "/")+1:]
	if slices.Contains(prints, name) && !strings.Contains(text, "$(") && !strings.Contains(text, "`") {
		return commandPrint // a command substitution inside a print runs a command of its own
	}

	return commandWork
}

// wrappers run the command that follows them.
var wrappers = []string{"command", "builtin", "env", "exec", "nohup"}
