package firstparty_test

import (
	"fmt"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"

	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
	"github.com/LongTermSupport/actions-qa-ci/internal/record"
)

// greenScoped is the standard: a scope gate every job skips on for documentation, a job whose
// work reads the scope, and the events every default full-run trigger needs.
const greenScoped = `on:
  push:
    branches: [main]
    tags: ['v*']
  pull_request:
  workflow_dispatch:
  schedule:
    - cron: "17 3 * * 1"
concurrency:
  group: ci-${{ github.ref }}
  cancel-in-progress: true
jobs:
  scope:
    runs-on: ubuntu-latest
    outputs:
      scope: ${{ steps.gate.outputs.scope }}
    steps:
      - id: gate
        env:
          EVENT: ${{ github.event_name }}
        run: git diff --name-only --no-renames "$BASE" "$GITHUB_SHA" | actions-qa scope --event "$EVENT" >> "$GITHUB_OUTPUT"
  test:
    needs: scope
    if: needs.scope.outputs.scope != 'docs' && !cancelled()
    runs-on: ubuntu-latest
    steps:
      - env:
          SCOPE: ${{ needs.scope.outputs.scope }}
        run: make test SCOPE="$SCOPE"
`

// unscheduled is a record whose project has no scheduled full run, and says why.
const unscheduled = "version: 1\nfullRun:\n  triggers: [release-tag, manual, judge-change]\n  unscheduledReason: The suite is rebuilt nightly by the owning platform team from the same commit\n"

func TestTheStandardScopedWorkflowIsAccepted(t *testing.T) {
	for id, check := range triggerRules() {
		if got := runRule(t, check, map[string]string{workflow: greenScoped}); len(got) != 0 {
			t.Errorf("rule %s on the scoped fixture: %v, want none", id, got)
		}
	}
	if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: greenScoped}); len(got) != 0 {
		t.Errorf("scopedRun: %v, want none", got)
	}
}

func TestAPullRequestWorkflowWithNoScopeGateIsAFinding(t *testing.T) {
	got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: "on:\n  pull_request:\n" + oneJob})
	if len(got) != 1 || got[0].Line != 2 || got[0].ID != firstparty.ScopedRun || !strings.Contains(got[0].Message, "actions-qa scope") {
		t.Errorf("findings %v, want one at the pull_request trigger (line 2) naming the scope gate", got)
	}

	if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: "on:\n  push:\n    branches: [main]\n    paths: [CHANGELOG.md]\n" + oneJob}); len(got) != 0 {
		t.Errorf("a push workflow that is no QA check: %v, want none", got)
	}
}

func TestAGatedWorkflowWhoseWorkNeverReadsTheScopeIsAFinding(t *testing.T) {
	sameEveryTime := strings.Replace(greenScoped, "      - env:\n          SCOPE: ${{ needs.scope.outputs.scope }}\n        run: make test SCOPE=\"$SCOPE\"\n", "      - run: make test\n", 1)
	got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: sameEveryTime})
	if len(got) != 1 || got[0].Line != 13 || !strings.Contains(got[0].Message, "full") {
		t.Errorf("findings %v, want one at the gate (line 13): every change runs the same work", got)
	}

	fullOnly := strings.Replace(sameEveryTime, "      - run: make test\n", "      - run: make test\n  release:\n    needs: scope\n    if: needs.scope.outputs.scope == 'full'\n    runs-on: ubuntu-latest\n    steps:\n      - run: make release\n", 1)
	if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: fullOnly}); len(got) != 0 {
		t.Errorf("a job that runs only on a full run: %v, want none", got)
	}
}

// The scope is read when the work uses it: an env entry nothing reads, and a step condition that
// only skips documentation, are not a read.
func TestAScopeThatIsNotUsedIsNotRead(t *testing.T) {
	const used = "      - env:\n          SCOPE: ${{ needs.scope.outputs.scope }}\n        run: make test SCOPE=\"$SCOPE\"\n"
	cases := map[string]string{
		"an env nothing uses":         "      - env:\n          SCOPE: ${{ needs.scope.outputs.scope }}\n        run: make test\n",
		"a step that only skips docs": "      - if: needs.scope.outputs.scope != 'docs'\n        run: make test\n",
	}
	for name, step := range cases {
		text := strings.Replace(greenScoped, used, step, 1)
		got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: text})
		if len(got) != 1 || got[0].Line != 13 {
			t.Errorf("%s: findings %v, want one at the gate (line 13)", name, got)
		}
	}

	byIf := strings.Replace(greenScoped, used, "      - if: needs.scope.outputs.scope == 'full'\n        run: make test-all\n", 1)
	if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: byIf}); len(got) != 0 {
		t.Errorf("a step that runs on a full scope: %v, want none", got)
	}
}

func TestAFullRunConditionOutsideTheNamedTriggersIsAFinding(t *testing.T) {
	cases := map[string]struct {
		text string
		line int
	}{
		"a step on the event": {strings.Replace(greenScoped, "        run: make test SCOPE=\"$SCOPE\"\n", "        run: make test SCOPE=\"$SCOPE\"\n      - if: github.event_name == 'push'\n        run: make everything\n", 1), 30},
		"a job on the branch": {strings.Replace(greenScoped, "    if: needs.scope.outputs.scope != 'docs' && !cancelled()\n", "    if: needs.scope.outputs.scope != 'docs' && !cancelled() && github.ref == 'refs/heads/main'\n", 1), 24},
	}

	for name, c := range cases {
		got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: c.text})
		if len(got) != 1 || got[0].Line != c.line || !strings.Contains(got[0].Message, "named") {
			t.Errorf("%s: findings %v, want one at line %d naming the named triggers", name, got, c.line)
		}
	}
}

// A job that does not need the scope gate is no QA job: publishing after the QA passed decides on
// the tag or branch by itself, and the check does not judge it (dbf.json,
// scoped-run-publish-jobs-not-judged). A job that needs the gate among others is a QA job.
func TestOnlyAJobThatNeedsTheScopeGateIsHeldToTheNamedTriggers(t *testing.T) {
	publish := greenScoped + "  publish:\n    needs: test\n    if: startsWith(github.ref, 'refs/tags/')\n    runs-on: ubuntu-latest\n    steps:\n      - if: github.event_name == 'push'\n        run: make publish\n"
	if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: publish}); len(got) != 0 {
		t.Errorf("a publish job that needs the QA job, not the gate: %v, want none", got)
	}

	qa := greenScoped + "  lint:\n    needs: [test, scope]\n    if: github.ref == 'refs/heads/main'\n    runs-on: ubuntu-latest\n    steps:\n      - run: make lint\n"
	got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: qa})
	if len(got) != 1 || got[0].Line != 32 || !strings.Contains(got[0].Message, "named") {
		t.Errorf("a job that needs the gate among others: %v, want one at its if: (line 32)", got)
	}
}

const statedTriggers = "version: 1\nfullRun:\n  triggers: [release-tag, manual, judge-change, scheduled]\n"

func TestAStatedTriggerTheWorkflowCannotFireIsAFinding(t *testing.T) {
	noSchedule := strings.Replace(greenScoped, "  schedule:\n    - cron: \"17 3 * * 1\"\n", "", 1)
	got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: noSchedule, record.Path: statedTriggers})
	if len(got) != 1 || got[0].Line != 1 || !strings.Contains(got[0].Message, "scheduled") || !strings.Contains(got[0].Message, "schedule") {
		t.Errorf("findings %v, want one at on: (line 1) naming the scheduled trigger", got)
	}

	if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: noSchedule, record.Path: unscheduled}); len(got) != 0 {
		t.Errorf("with scheduled left out of the record: %v, want none", got)
	}

	noTags := strings.Replace(greenScoped, "    tags: ['v*']\n", "", 1)
	got = runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: noTags, record.Path: statedTriggers})
	if len(got) != 1 || !strings.Contains(got[0].Message, "release-tag") {
		t.Errorf("a push to main alone with release-tag stated: %v, want one naming release-tag", got)
	}
}

// The default triggers are the project's, not every workflow's: a plain push and pull_request
// workflow need not fire a tag, a manual run or a schedule that another workflow fires.
func TestTheDefaultTriggersAreNotDemandedOfEveryWorkflow(t *testing.T) {
	plain := strings.Replace(strings.Replace(greenScoped, "    tags: ['v*']\n", "", 1), "  workflow_dispatch:\n  schedule:\n    - cron: \"17 3 * * 1\"\n", "", 1)
	if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: plain}); len(got) != 0 {
		t.Errorf("a plain push and pull_request workflow with the default record: %v, want none", got)
	}
}

// A caller of reusable workflows has its scope job inside them.
func TestAWorkflowThatOnlyCallsReusableWorkflowsNeedsNoGate(t *testing.T) {
	caller := "on:\n  pull_request:\njobs:\n  go-qa:\n    uses: example/repo/.github/workflows/reusable-go-qa.yml@0123456789abcdef0123456789abcdef01234567\n  safety:\n    uses: example/repo/.github/workflows/reusable-public-safety.yml@0123456789abcdef0123456789abcdef01234567\n"
	if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: caller}); len(got) != 0 {
		t.Errorf("a workflow of reusable calls: %v, want none", got)
	}

	mixed := caller + "  lint:\n    runs-on: ubuntu-latest\n    steps:\n      - run: make lint\n"
	if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: mixed}); len(got) != 1 {
		t.Errorf("calls beside a job of its own: %v, want the missing-gate finding", got)
	}
}

// Only a condition that names a full-run trigger is outside the named set: a guard on the pull
// request's origin or draft state is not.
func TestAnEventConditionThatIsNoFullRunTriggerIsNotAFinding(t *testing.T) {
	guarded := strings.Replace(greenScoped, "    if: needs.scope.outputs.scope != 'docs' && !cancelled()\n", "    if: needs.scope.outputs.scope != 'docs' && !cancelled() && github.event.pull_request.draft == false && github.event.pull_request.head.repo.fork == false\n", 1)
	if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: guarded}); len(got) != 0 {
		t.Errorf("draft and fork guards: %v, want none", got)
	}

	for _, condition := range []string{"github.event.schedule == '17 3 * * 1'", "github.event.inputs.full == 'true'", "github.event.pull_request.head.ref == 'release'", "github.event.release.prerelease == false", "github.event.workflow_run.conclusion == 'success'", "github.event.before != ''", "github.event.pull_request.draft == false && github.event.action == 'labeled'"} {
		text := strings.Replace(greenScoped, "    if: needs.scope.outputs.scope != 'docs' && !cancelled()\n", "    if: needs.scope.outputs.scope != 'docs' && !cancelled() && "+condition+"\n", 1)
		if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: text}); len(got) != 1 {
			t.Errorf("%s: %v, want one finding: it names a full-run trigger", condition, got)
		}
	}
}

// ownScope is a pull request workflow whose filter leaves documentation out, so that
// docsOnlyPush never looks at its gate.
const ownScope = "on:\n  pull_request:\n    paths-ignore: ['**.md', 'docs/**']\njobs:\n"

// ownGate is a job that measures the change itself, for its own steps to read.
func ownGate(id string) string {
	return "  " + id + ":\n    runs-on: ubuntu-latest\n    steps:\n      - id: gate\n        run: actions-qa scope --event pull_request >> \"$GITHUB_OUTPUT\"\n"
}

// A scope step whose answer nothing reads is no gate: every change runs the full suite.
func TestAScopeStepWhoseAnswerNothingReadsIsAFinding(t *testing.T) {
	cases := map[string]string{
		"an output nothing reads": ownGate("test") + "      - run: make test\n",
		"a step with no id":       "  test:\n    runs-on: ubuntu-latest\n    steps:\n      - run: actions-qa scope --event pull_request\n      - run: make test\n",
	}
	for name, job := range cases {
		got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: ownScope + job})
		if len(got) != 1 || got[0].Line != 5 || !strings.Contains(got[0].Message, "nothing reads") {
			t.Errorf("%s: findings %v, want one at the job (line 5)", name, got)
		}
	}
}

// A job that measures the change itself and chooses its work by the answer reads the scope.
func TestAScopeStepInEachJobWhoseAnswerTheJobReadsIsAccepted(t *testing.T) {
	byEnv := ownGate("test") + "      - env:\n          SCOPE: ${{ steps.gate.outputs.scope }}\n        run: make test SCOPE=\"$SCOPE\"\n"
	byIf := ownGate("build") + "      - if: steps.gate.outputs.scope == 'full'\n        run: make all\n"

	got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: ownScope + byEnv + byIf})

	if len(got) != 0 {
		t.Errorf("findings %v, want none", got)
	}
}

// carried is the job output that holds the answer of a job's scope step, written after its steps.
const carried = "    outputs:\n      scope: ${{ steps.gate.outputs.scope }}\n"

// gate is a job that carries its scope step's answer in a job output.
func gate(id string) string {
	return ownGate(id) + carried
}

// work is a job that needs a gate and runs the script, given the gate's answer.
func work(id, needed, script string) string {
	return "  " + id + ":\n    needs: " + needed + "\n    runs-on: ubuntu-latest\n    steps:\n      - env:\n          SCOPE: ${{ needs." + needed + ".outputs.scope }}\n        run: " + script + "\n"
}

const (
	readsOwn  = "      - if: steps.gate.outputs.scope == 'full'\n        run: make all\n"
	readsNone = "      - run: make test\n"
)

// Each call of actions-qa scope is judged by itself: one whose answer is read excuses no other.
func TestOneReadScopeAnswerExcusesNoOtherCall(t *testing.T) {
	cases := map[string]struct{ jobs, unread string }{
		"one job reads its own, another does not": {ownGate("a") + readsOwn + ownGate("b") + readsNone, "job b "},
		"a read job output beside an unread call": {gate("scope") + work("test", "scope", "make test \"$SCOPE\"") + ownGate("b") + readsNone, "job b "},
		"an unread job output beside an own read": {ownGate("a") + readsOwn + gate("scope"), "job scope "},
		"two job outputs, one of them never read": {gate("one") + gate("two") + work("test", "one", "make test \"$SCOPE\""), "job two "},
	}
	for name, c := range cases {
		got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: ownScope + c.jobs})
		if len(got) != 1 || !strings.Contains(got[0].Message, c.unread) {
			t.Errorf("%s: findings %v, want one, for %s", name, got, c.unread)
		}
	}
}

func TestAScopeAnswerIsFollowedHoweverItIsPassedOn(t *testing.T) {
	const again = "      - id: again\n        env:\n          SCOPE: ${{ steps.gate.outputs.scope }}\n        run: echo \"scope=$SCOPE\" >> \"$GITHUB_OUTPUT\"\n"
	cases := map[string]string{
		"an own read beside an unread job output": ownGate("a") + readsOwn + carried,
		"written again by a later step":           ownGate("scope") + again + "    outputs:\n      scope: ${{ steps.again.outputs.scope }}\n" + work("test", "scope", "make test \"$SCOPE\""),
		"an own output written as an index":       ownGate("a") + "      - if: steps.gate.outputs['scope'] == 'full'\n        run: make all\n",
		"a job output written from an index":      ownGate("scope") + "    outputs:\n      scope: ${{ steps.gate.outputs['scope'] }}\n" + work("test", "scope", "make test \"$SCOPE\""),
	}
	for name, jobs := range cases {
		parses(t, name, ownScope+jobs)
		if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: ownScope + jobs}); len(got) != 0 {
			t.Errorf("%s: findings %v, want none", name, got)
		}
	}
}

// A reading that can never have the answer is none: a step before the scope step, or one that
// never runs.
func TestAReadingThatCannotHaveTheAnswerIsNone(t *testing.T) {
	const scope = "      - id: gate\n        run: actions-qa scope --event pull_request >> \"$GITHUB_OUTPUT\"\n"
	const job = "  a:\n    runs-on: ubuntu-latest\n    steps:\n"
	const never = "      - if: false\n        env:\n          SCOPE: ${{ steps.gate.outputs.scope }}\n        run: make test SCOPE=\"$SCOPE\"\n"
	cases := map[string]struct {
		text     string
		findings int
	}{
		"before the scope step":   {job + readsOwn + scope + readsNone, 1},
		"after the scope step":    {job + scope + readsOwn, 0},
		"in a step never run":     {job + scope + never, 1},
		"in a step never run ${{": {job + scope + strings.Replace(never, "if: false", "if: ${{ false }}", 1), 1},
		"beside a step never run": {job + scope + never + readsOwn, 0},
	}
	for name, c := range cases {
		parses(t, name, ownScope+c.text)
		if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: ownScope + c.text}); len(got) != c.findings {
			t.Errorf("%s: findings %v, want %d", name, got, c.findings)
		}
	}
}

// Each scope step of a job is judged by itself.
func TestEachScopeStepOfAJobIsJudged(t *testing.T) {
	const second = "      - id: other\n        run: actions-qa scope --event push >> \"$GITHUB_OUTPUT\"\n"
	const reads = "      - if: steps.other.outputs.scope == 'full'\n        run: make more\n"
	const both = "    outputs:\n      scope: ${{ steps.gate.outputs.scope || steps.other.outputs.scope }}\n"
	cases := map[string]struct {
		text     string
		findings int
	}{
		"the second is read by nothing": {ownGate("a") + second + readsOwn, 1},
		"the first is read by nothing":  {ownGate("a") + second + reads, 1},
		"both are read":                 {ownGate("a") + second + readsOwn + reads, 0},
		"one output carries either":     {ownGate("a") + second + both + work("test", "a", "make test \"$SCOPE\""), 0},
	}
	for name, c := range cases {
		parses(t, name, ownScope+c.text)
		if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: ownScope + c.text}); len(got) != c.findings {
			t.Errorf("%s: findings %v, want %d", name, got, c.findings)
		}
	}
}

// The answer is followed into a job output through $GITHUB_ENV or a variable that captured it, so
// that the jobs that need the gate are the ones that must choose by it; and only the output the
// answer is written to carries it.
func TestTheAnswerIsFollowedToTheOutputThatCarriesIt(t *testing.T) {
	const byEnv = "      - env:\n          SCOPE: ${{ steps.gate.outputs.scope }}\n        run: echo \"ANSWER=$SCOPE\" >> \"$GITHUB_ENV\"\n" + readsOwn + "    outputs:\n      scope: ${{ env.ANSWER }}\n"
	const captured = "  scope:\n    runs-on: ubuntu-latest\n    steps:\n      - id: gate\n        run: |\n          answer=$(actions-qa scope --event pull_request)\n          echo \"kind=$answer\" >> \"$GITHUB_OUTPUT\"\n          if [ \"$answer\" = full ]; then make all; fi\n    outputs:\n      scope: ${{ steps.gate.outputs.kind }}\n"
	const apart = "      - id: again\n        env:\n          SCOPE: ${{ steps.gate.outputs.scope }}\n        run: echo \"run=yes\" \"seen=$SCOPE\" >> \"$GITHUB_OUTPUT\"\n"
	const skips = "  test:\n    needs: scope\n    if: needs.scope.outputs.scope != 'docs' && !cancelled()\n    runs-on: ubuntu-latest\n    steps:\n      - run: make test\n"
	output := func(key string) string {
		return "    outputs:\n      scope: ${{ steps.again.outputs." + key + " }}\n"
	}
	cases := map[string]struct {
		text     string
		findings int
	}{
		"by the environment, unread by the rest": {ownGate("scope") + byEnv + skips, 1},
		"by the environment, read":               {ownGate("scope") + byEnv + work("test", "scope", "make test \"$SCOPE\""), 0},
		"captured, unread by the rest":           {captured + skips, 1},
		"captured, read":                         {captured + work("test", "scope", "make test \"$SCOPE\""), 0},
		"an output beside the answer":            {ownGate("scope") + apart + output("run") + work("test", "scope", "make test \"$SCOPE\""), 1},
		"the output with the answer":             {ownGate("scope") + apart + output("seen") + work("test", "scope", "make test \"$SCOPE\""), 0},
	}
	for name, c := range cases {
		parses(t, name, ownScope+c.text)
		if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: ownScope + c.text}); len(got) != c.findings {
			t.Errorf("%s: findings %v, want %d", name, got, c.findings)
		}
	}
}

// One word can write several outputs, one variable's name can begin another's, and a line can
// capture more than the answer.
func TestTheAnswerIsFollowedByWholeNamesAndLines(t *testing.T) {
	const apart = "      - id: again\n        env:\n          SCOPE: ${{ steps.gate.outputs.scope }}\n        run: echo -e \"run=yes\\nseen=$SCOPE\" >> \"$GITHUB_OUTPUT\"\n"
	const byEnv = "      - env:\n          SCOPE: ${{ steps.gate.outputs.scope }}\n        run: echo \"ANSWER=$SCOPE\" >> \"$GITHUB_ENV\"\n" + readsOwn + "    outputs:\n      scope: ${{ env.ANSWERED }}\n"
	const captured = "  scope:\n    runs-on: ubuntu-latest\n    steps:\n      - id: gate\n        run: |\n          now=$(date) answer=$(actions-qa scope --event pull_request)\n          echo \"kind=$answer\" >> \"$GITHUB_OUTPUT\"\n    outputs:\n      scope: ${{ steps.gate.outputs.kind }}\n"
	const skips = "  test:\n    needs: scope\n    if: needs.scope.outputs.scope != 'docs' && !cancelled()\n    runs-on: ubuntu-latest\n    steps:\n      - run: make test\n"
	output := func(key string) string {
		return "    outputs:\n      scope: ${{ steps.again.outputs." + key + " }}\n"
	}
	reader := work("test", "scope", "make test \"$SCOPE\"")
	// piped is a gate whose script runs the line, then writes the variable to the job's output.
	piped := func(line, variable string) string {
		return "  scope:\n    runs-on: ubuntu-latest\n    steps:\n      - id: gate\n        run: |\n          " + line + "\n          echo \"kind=$" + variable + "\" >> \"$GITHUB_OUTPUT\"\n    outputs:\n      scope: ${{ steps.gate.outputs.kind }}\n"
	}
	cases := map[string]struct {
		text     string
		findings int
	}{
		"the later line of one word":          {ownGate("scope") + apart + output("seen") + reader, 0},
		"the line of one word without it":     {ownGate("scope") + apart + output("run") + reader, 1},
		"a variable whose name only begins":   {ownGate("scope") + byEnv + skips, 0},
		"captured after another substitution": {captured + reader, 0},
		// What was captured before the answer was asked for is not the answer.
		"captured before the call":     {piped("count=$(git diff --name-only | tee changed.txt | wc -l); actions-qa scope --event pull_request < changed.txt >> \"$GITHUB_OUTPUT\"", "count") + reader, 1},
		"captured from a pipe into it": {piped("kind=$(printf '%s' \"$(git diff --name-only)\" | actions-qa scope --event pull_request)", "kind") + reader, 0},
	}
	for name, c := range cases {
		parses(t, name, ownScope+c.text)
		if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: ownScope + c.text}); len(got) != c.findings {
			t.Errorf("%s: findings %v, want %d", name, got, c.findings)
		}
	}
}

// A script that chooses work by the answer and then writes it out still writes it out.
func TestTheAnswerIsFollowedPastTheWorkItChooses(t *testing.T) {
	const captured = "  scope:\n    runs-on: ubuntu-latest\n    steps:\n      - id: gate\n        run: |\n          answer=$(actions-qa scope --event pull_request)\n          if [ \"$answer\" = full ]; then make all; fi\n          echo \"kind=$answer\" >> \"$GITHUB_OUTPUT\"\n    outputs:\n      scope: ${{ steps.gate.outputs.kind }}\n"
	const again = "      - id: again\n        env:\n          SCOPE: ${{ steps.gate.outputs.scope }}\n        run: |\n          [ \"$SCOPE\" = full ] && make all\n          echo \"kind=$SCOPE\" >> \"$GITHUB_OUTPUT\"\n    outputs:\n      scope: ${{ steps.again.outputs.kind }}\n"
	const skips = "  test:\n    needs: scope\n    if: needs.scope.outputs.scope != 'docs' && !cancelled()\n    runs-on: ubuntu-latest\n    steps:\n      - run: make test\n"
	reader := work("test", "scope", "make test \"$SCOPE\"")
	cases := map[string]struct {
		text     string
		findings int
	}{
		"captured, read by the next job":        {captured + reader, 0},
		"written again, read by the next job":   {ownGate("scope") + again + reader, 0},
		"written again, unread by the next job": {ownGate("scope") + again + skips, 1},
	}
	for name, c := range cases {
		parses(t, name, ownScope+c.text)
		if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: ownScope + c.text}); len(got) != c.findings {
			t.Errorf("%s: findings %v, want %d", name, got, c.findings)
		}
	}
}

// A ")" of a case pattern or of quoted text does not end the substitution that holds the call.
func TestABracketThatClosesNothingKeepsTheSubstitutionOpen(t *testing.T) {
	const job = "  scope:\n    runs-on: ubuntu-latest\n    steps:\n      - id: gate\n        run: |\n          %s\n          echo \"kind=$answer\" >> \"$GITHUB_OUTPUT\"\n    outputs:\n      scope: ${{ steps.gate.outputs.kind }}\n"
	const call = "actions-qa scope --event pull_request"
	reader := work("test", "scope", "make test \"$SCOPE\"")
	cases := map[string]struct {
		line     string
		findings int
	}{
		"a case pattern":                         {`answer=$(case "$EVENT" in push) ` + call + ` ;; *) ` + call + ` ;; esac)`, 0},
		"a quoted bracket":                       {`answer=$(echo ")" >&2; ` + call + `)`, 0},
		"a case closed before the call":          {`answer=$(case "$EVENT" in a) echo 1 ;; esac); ` + call, 1},
		"the word case handed to a command":      {`answer=$(echo case x in); ` + call, 1},
		"a substitution closed before the call":  {`answer=$(echo "(" ); ` + call, 1},
		"an esac whose case is not seen":         {`answer=$(if case "$E" in (push) true ;; (*) false ;; esac; then echo 1; fi); ` + call, 1},
		"a case closed straight after a pattern": {`answer=$(case "$E" in a) esac); ` + call, 1},
		// A case inside a subshell: its patterns close neither the subshell nor the substitution.
		"a case in a subshell":                   {`answer=$( (case "$E" in a) :;; b) :;; esac); ` + call + `)`, 0},
		"a case in a subshell closed before it":  {`answer=$( (case "$E" in a) :;; b) :;; esac) ); ` + call, 1},
		"a pattern in brackets closed before it": {`answer=$(case "$E" in (a) :;; (b) :;; esac); ` + call, 1},
		// An esac closes its case wherever the shell takes it for one.
		"an esac straight after in":         {`answer=$(case "$E" in esac); ` + call, 1},
		"an esac after a closing brace":     {`answer=$(case "$E" in *) { :; } esac); ` + call, 1},
		"an esac after fi":                  {`answer=$(case "$E" in *) if true; then :; fi esac); ` + call, 1},
		"an esac after done":                {`answer=$(case "$E" in *) while false; do :; done esac); ` + call, 1},
		"an esac after an inner esac":       {`answer=$(case "$E" in *) case "$F" in *) :;; esac esac); ` + call, 1},
		"the word esac handed to a command": {`answer=$(case "$E" in a) echo esac >&2 ;; b) ` + call + ` ;; esac)`, 0},
		"a variable before the word esac":   {`answer=$(case "$E" in a) echo ${E} esac >&2 ;; b) ` + call + ` ;; esac)`, 0},
	}
	for name, c := range cases {
		text := ownScope + fmt.Sprintf(job, c.line) + reader
		parses(t, name, text)
		if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: text}); len(got) != c.findings {
			t.Errorf("%s: findings %v, want %d", name, got, c.findings)
		}
	}
}

// A job that needs a gate and measures the change itself as well still reads the gate's answer, and
// one that reads it as an index reads it too.
func TestAReaderOfAnAnswerIsCountedWhoeverAndHoweverItReads(t *testing.T) {
	reader := func(expression string) string {
		return "  test:\n    needs: scope\n    runs-on: ubuntu-latest\n    steps:\n      - id: gate\n        run: actions-qa scope --event pull_request >> \"$GITHUB_OUTPUT\"\n" + readsOwn +
			"      - env:\n          SCOPE: ${{ " + expression + " }}\n        run: make test \"$SCOPE\"\n"
	}
	cases := map[string]struct {
		text     string
		findings int
	}{
		"a reader with its own scope step": {gate("scope") + reader("needs.scope.outputs.scope"), 0},
		"one that reads something else":    {gate("scope") + reader("needs.scope.outputs.other"), 1},
		"a plain reader":                   {gate("scope") + work("test", "scope", "make test \"$SCOPE\""), 0},
		"an index of the answer":           {gate("scope") + strings.Replace(work("test", "scope", "make test \"$SCOPE\""), "needs.scope.outputs.scope", "needs.scope.outputs['scope']", 1), 0},
		"an index of something else":       {gate("scope") + strings.Replace(work("test", "scope", "make test \"$SCOPE\""), "needs.scope.outputs.scope", "needs.scope.outputs['other']", 1), 1},
	}
	for name, c := range cases {
		parses(t, name, ownScope+c.text)
		if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: ownScope + c.text}); len(got) != c.findings {
			t.Errorf("%s: findings %v, want %d", name, got, c.findings)
		}
	}
}

// parses fails the test on a fixture that is not YAML: the rule reads nothing from one, so a row
// that expects no finding would prove nothing.
func parses(t *testing.T, name, text string) {
	t.Helper()
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(text), &document); err != nil {
		t.Fatalf("%s: the fixture is not YAML: %v", name, err)
	}
}

// Where other jobs need a gate that carries its answer, its own step reading the answer does not
// speak for them: one of them has to choose its work by it.
func TestAGateReadOnlyByItselfDoesNotExcuseTheJobsThatNeedIt(t *testing.T) {
	const head = "  test:\n    needs: scope\n"
	const runs = "    runs-on: ubuntu-latest\n    steps:\n      - run: make test\n"
	const skips = "    if: needs.scope.outputs.scope != 'docs' && !cancelled()\n"
	const script = "      - env:\n          SCOPE: ${{ steps.gate.outputs.scope }}\n        run: make report SCOPE=\"$SCOPE\"\n"
	cases := map[string]struct{ own, other string }{
		"a job that skips documentation":       {readsOwn, head + skips + runs},
		"beside a script that uses the scope":  {script, head + skips + runs},
		"steps that skip documentation":        {readsOwn, head + runs + "        if: needs.scope.outputs.scope != 'docs'\n"},
		"a job that only needs it":             {readsOwn, head + runs},
		"a job that skips by an index reading": {readsOwn, head + "    if: needs.scope.outputs['scope'] != 'docs'\n" + runs},
	}
	for name, c := range cases {
		text := ownScope + ownGate("scope") + c.own + carried + c.other
		parses(t, name, text)
		got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: text})
		if len(got) != 1 || !strings.Contains(got[0].Message, "job scope ") {
			t.Errorf("%s: findings %v, want one, for job scope", name, got)
		}
	}
}

// Skipping documentation alone chooses nothing, and the finding says which is missing.
func TestAnOwnStepThatOnlySkipsDocumentationIsAFinding(t *testing.T) {
	job := ownGate("a") + "      - if: steps.gate.outputs.scope != 'docs'\n        run: make test\n"
	got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: ownScope + job})
	if len(got) != 1 || !strings.Contains(got[0].Message, "skipping documentation") {
		t.Errorf("findings %v, want one naming the skip of documentation as no choice", got)
	}
}

// GitHub reads a context name without regard to case, and takes a property written as an index.
func TestAnEventConditionIsReadInAnySpelling(t *testing.T) {
	cases := map[string]int{
		"GitHub.Event_Name == 'push'":                          1,
		"github.REF == 'refs/heads/main'":                      1,
		"github['event_name'] == 'push'":                       1,
		"github [ 'ref' ] == 'refs/heads/main'":                1,
		"github['event']['schedule'] == '17 3 * * 1'":          1,
		"GitHub.Event.Pull_Request.Draft == false":             0,
		"github.event['pull_request'].head.repo.fork == false": 0,
	}
	for condition, want := range cases {
		text := strings.Replace(greenScoped, "    if: needs.scope.outputs.scope != 'docs' && !cancelled()\n", "    if: needs.scope.outputs.scope != 'docs' && !cancelled() && "+condition+"\n", 1)
		if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: text}); len(got) != want {
			t.Errorf("%s: %v, want %d findings", condition, got, want)
		}
	}
}
