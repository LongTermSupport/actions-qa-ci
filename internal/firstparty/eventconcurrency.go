package firstparty

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/LongTermSupport/actions-qa-ci/internal/finding"
)

// EventConcurrencyKey is the check that a push and a pull request of one branch share a group.
const EventConcurrencyKey = finding.ToolPrefix + ".eventConcurrencyKey"

var (
	// oneBranchValues are the ways, whitespace removed, to write the branch so that both events
	// give its bare name. A fallback after them is never reached, as ref_name is always set.
	oneBranchValues = regexp.MustCompile(`(github\.head_ref|github\.event\.pull_request\.head\.ref)\|\|github\.ref_name(\|\|github\.(sha|run_id|run_number|run_attempt|event\.after|event\.head_commit\.id)\b)*`)
	// oneEvent is a job condition that admits one of the two events, so the job's group is never
	// shared between them.
	oneEvent = regexp.MustCompile(`github\.event_name=='(push|pull_request)'`)
	// differsByEvent are the contexts that do not hold the same value in a push run and in a pull
	// request run of one branch.
	differsByEvent = regexp.MustCompile(`github\.(ref|ref_name|head_ref|base_ref|event_name|sha|run_id|run_number|event\.(pull_request|number|ref|after|head_commit))\b`)
	// differsAsWritten are more such contexts, counted only where an expression is nothing but
	// the context: one that compares it, or falls back from it, can give both runs one value.
	differsAsWritten = regexp.MustCompile(`\$\{\{(github\.(workflow_ref|workflow_sha|event\.(action|compare|pusher(\.[a-z_]+)?)))\}\}`)
	// oneRunOnly is a conjunct, matched as text with whitespace removed, that only one of the two
	// runs can meet, or neither.
	onTagOnly = regexp.MustCompile(`^startswith\(github\.ref,'refs/tags/[^']*'\)$`)
	eventIs   = regexp.MustCompile(`^github\.event_name(==|!=)'([a-z_]+)'$`)
	// replacesSuccess is a status function: a condition that holds one is not skipped just
	// because a job it needs was.
	replacesSuccess = regexp.MustCompile(`\b(always|cancelled|failure|success)\(\)`)
	// notAPush and onDefault are the two arms, matched as text with whitespace removed, of a
	// condition that lets a pull request through and a push only on the default branch.
	notAPush  = regexp.MustCompile(`^github\.event_name(!='push'|=='pull_request')$`)
	onDefault = regexp.MustCompile(`^github\.ref(_name)?==(github\.event\.repository\.default_branch|'(refs/heads/)?(main|master)'|format\('refs/heads/\{0\}',github\.event\.repository\.default_branch\))$`)
)

const skippedPushFix = "list only the default branch under push: branches, so that a branch with a pull request is checked by its pull_request run alone (only main and master are taken to be the default branch: with another, record an exception)"

const eventConcurrencyFix = "key the group on github.head_ref || github.ref_name, which is the branch's name in both, for example group: \"${{ github.workflow }}-${{ github.head_ref || github.ref_name }}\""

// CheckEventConcurrencyKey is the check on one workflow that a push to a branch and a pull
// request both start: a finding at each concurrency that can cancel a run in progress and whose
// group, matched as text, differs between the two for one branch. Where a push can start on the
// default branch, a group built per run that actionsqaci.pushConcurrency reads is its to judge
// and is left alone.
//
// Where a job skips a push off the default branch, a finding is also reported at a group the two
// events share, whatever it cancels: a run that queues in a group cancels the one pending there.
func CheckEventConcurrencyKey(file string) ([]finding.Finding, error) {
	top, err := readWorkflow(file)
	if err != nil || top == nil {
		return nil, err
	}
	events := triggers(top)
	push, pushes := events["push"]
	if _, pulls := events["pull_request"]; !pulls || !pushes || !admitsOtherBranch(push.config) {
		return nil, nil
	}

	owners := []*yaml.Node{top}
	if _, jobs := entry(top, "jobs"); jobs != nil && jobs.Kind == yaml.MappingNode {
		for i := 1; i < len(jobs.Content); i += 2 {
			if job := resolve(jobs.Content[i]); !runsOnOneEvent(job) {
				owners = append(owners, job)
			}
		}
	}

	skips := skipsPushOffDefault(top)
	_, jobs := entry(top, "jobs")
	var found []finding.Finding
	for _, owner := range owners {
		key, concurrency := entry(owner, "concurrency")
		group, grouped := groupOf(concurrency)
		// pushConcurrency reads the group at the top, or a job's where the top has no
		// concurrency, and only what it reads is left to it. The accepted per-run shape, which
		// holds a per-run value perRunOf does not count, is left alone wherever it is written.
		readByPush := owner == top || valueOf(top, "concurrency") == nil
		judgedForPush := perRun(group) != "" && admitsDefaultBranch(push.config) &&
			(readByPush || perRunOf(concurrency, group) == "")
		if !grouped || judgedForPush {
			continue
		}
		rest := oneBranchValues.ReplaceAllString(groupAsRead(group), "")
		differs := differsByEvent.FindString(rest)
		if written := differsAsWritten.FindStringSubmatch(rest); differs == "" && written != nil {
			differs = written[1]
		}
		var message string
		switch {
		case differs == "" && skips && (owner == top || runsBothWays(jobs, owner) || sharedAcrossRuns(jobs, owner, group)):
			message = "a job of this workflow skips a push off the default branch, and a push and a pull request of one branch share this concurrency group, so the run that skips can cancel or displace the run that does the check; " + skippedPushFix
		case differs != "" && canCancel(concurrency):
			fix := eventConcurrencyFix
			if skips {
				fix = "a job skips a push off the default branch, so " + skippedPushFix
			}
			message = fmt.Sprintf("a push and a pull request of one branch both start this and its concurrency group uses %s, which differs between them, so the two runs never cancel each other and both complete; %s", differs, fix)
		default:
			continue
		}
		f, err := newFinding(EventConcurrencyKey, file, key.Line, key.Column, message)
		if err != nil {
			return nil, err
		}
		found = append(found, f)
	}
	finding.Sort(found)

	return found, nil
}

// admitsOtherBranch says whether a push trigger can start for a branch a pull request could come
// from: any branch but the default one.
func admitsOtherBranch(push *yaml.Node) bool {
	branches, filtered := list(push, "branches")
	if filtered {
		for _, pattern := range branches {
			// master is left out too: it is a default branch name no pull request comes from.
			if !slices.Contains(defaultBranches, pattern) && pattern != "master" && !strings.HasPrefix(pattern, "!") {
				return true
			}
		}

		return false
	}
	if _, ignoring := list(push, "branches-ignore"); ignoring {
		return true
	}
	_, tags := list(push, "tags")
	_, tagsIgnored := list(push, "tags-ignore")

	return !tags && !tagsIgnored
}

// skipsPushOffDefault says whether some job's condition lets a pull request through and a push
// only on the default branch.
func skipsPushOffDefault(top *yaml.Node) bool {
	_, jobs := entry(top, "jobs")
	if jobs == nil || jobs.Kind != yaml.MappingNode {
		return false
	}
	for i := 1; i < len(jobs.Content); i += 2 {
		if skipsSuchAPush(resolve(jobs.Content[i])) {
			return true
		}
	}

	return false
}

// skipsSuchAPush says it of one job.
func skipsSuchAPush(job *yaml.Node) bool {
	arms := conditionArms(job)

	return slices.ContainsFunc(arms, notAPush.MatchString) && slices.ContainsFunc(arms, onDefault.MatchString)
}

// runsBothWays says whether a job can run both for a pull request and for a push off the default
// branch, as far as its condition and those of the jobs it needs show.
func runsBothWays(jobs, job *yaml.Node) bool {
	return runsFor(jobs, job, "pull_request", map[*yaml.Node]bool{}) && runsFor(jobs, job, "push", map[*yaml.Node]bool{})
}

// sharedAcrossRuns says whether a job that runs for one of the two events has its group shared
// with a job that runs for the other. A job that skips a push off the default branch, or whose if:
// requires the default branch, is not judged so.
func sharedAcrossRuns(jobs, job *yaml.Node, group string) bool {
	arms := conditionArms(job)
	defaultOnly := len(arms) == 1 && slices.ContainsFunc(splitOutside(arms[0], "&&"), onDefault.MatchString)
	if defaultOnly || skipsSuchAPush(job) || jobs == nil {
		return false
	}
	pulls := runsFor(jobs, job, "pull_request", map[*yaml.Node]bool{})
	pushes := runsFor(jobs, job, "push", map[*yaml.Node]bool{})
	for i := 1; i < len(jobs.Content); i += 2 {
		other := resolve(jobs.Content[i])
		_, concurrency := entry(other, "concurrency")
		theirs, grouped := groupOf(concurrency)
		if other == job || !grouped || oneGroup(theirs) != oneGroup(group) {
			continue
		}
		if (pulls && runsFor(jobs, other, "push", map[*yaml.Node]bool{})) || (pushes && runsFor(jobs, other, "pull_request", map[*yaml.Node]bool{})) {
			return true
		}
	}

	return false
}

// oneGroup is a group with the ways of writing the branch that give one value written alike.
func oneGroup(group string) string {
	return oneBranchValues.ReplaceAllString(groupAsRead(group), "branch")
}

// groupAsRead is a group as it is matched: as text, with its whitespace removed.
func groupAsRead(group string) string {
	return asRead(strings.Join(strings.Fields(group), ""))
}

// runsFor says it of one event, "push" meaning a push off the default branch. A job is skipped
// with a job it needs unless its condition holds a status function.
func runsFor(jobs, job *yaml.Node, event string, seen map[*yaml.Node]bool) bool {
	arms := conditionArms(job)
	if arms != nil && !slices.ContainsFunc(arms, func(arm string) bool { return admits(arm, event) }) {
		return false
	}
	if slices.ContainsFunc(arms, replacesSuccess.MatchString) {
		return true
	}
	seen[job] = true
	needs, needing := list(job, "needs")
	if !needing {
		return true
	}
	for _, name := range needs {
		_, needed := entry(jobs, name)
		if needed == nil {
			continue
		}
		if needed = resolve(needed); !seen[needed] && !runsFor(jobs, needed, event, seen) {
			return false
		}
	}

	return true
}

// admits says whether one arm of a condition can hold in a run for the event: no conjunct of it
// requires the default branch (which a pull request's ref never is), a tag, or another event.
func admits(arm, event string) bool {
	return !slices.ContainsFunc(splitOutside(arm, "&&"), func(conjunct string) bool {
		if onDefault.MatchString(conjunct) || onTagOnly.MatchString(conjunct) {
			return true
		}
		named := eventIs.FindStringSubmatch(conjunct)

		return named != nil && (named[1] == "==") != (named[2] == event)
	})
}

// conditionArms are the arms of the || of a job's if:, as text with whitespace removed.
func conditionArms(job *yaml.Node) []string {
	_, condition := entry(job, "if")
	if condition == nil {
		return nil
	}
	written := asRead(strings.Join(strings.Fields(condition.Value), ""))

	return splitOutside(strings.TrimSuffix(strings.TrimPrefix(written, "${{"), "}}"), "||")
}

// canCancel says whether a concurrency can cancel a run in progress: cancel-in-progress is there
// and is not written as false.
func canCancel(concurrency *yaml.Node) bool {
	_, cancel := entry(concurrency, "cancel-in-progress")
	if cancel == nil {
		return false
	}
	written := strings.ToLower(strings.Join(strings.Fields(cancel.Value), ""))

	return written != "false" && written != "${{false}}"
}

// runsOnOneEvent says whether a job's condition names one of the two events and offers no other
// way to run.
func runsOnOneEvent(job *yaml.Node) bool {
	_, condition := entry(job, "if")
	if condition == nil {
		return false
	}
	written := asRead(strings.Join(strings.Fields(condition.Value), ""))
	// Set != aside, so that any ! left negates something.
	negated := strings.Contains(strings.ReplaceAll(written, "!=", ""), "!")

	return oneEvent.MatchString(written) && !strings.Contains(written, "||") && !negated
}
