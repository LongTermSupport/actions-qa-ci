package firstparty_test

import (
	"strings"
	"testing"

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
        run: git diff --name-only "$BASE" "$GITHUB_SHA" | actions-qa scope --event "$EVENT" >> "$GITHUB_OUTPUT"
  test:
    needs: scope
    if: needs.scope.outputs.scope != 'docs'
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

func TestAFullRunConditionOutsideTheNamedTriggersIsAFinding(t *testing.T) {
	cases := map[string]struct {
		text string
		line int
	}{
		"a step on the event": {strings.Replace(greenScoped, "        run: make test SCOPE=\"$SCOPE\"\n", "        run: make test SCOPE=\"$SCOPE\"\n      - if: github.event_name == 'push'\n        run: make everything\n", 1), 30},
		"a job on the branch": {strings.Replace(greenScoped, "    if: needs.scope.outputs.scope != 'docs'\n", "    if: needs.scope.outputs.scope != 'docs' && github.ref == 'refs/heads/main'\n", 1), 24},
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

func TestADeclaredTriggerTheWorkflowCannotFireIsAFinding(t *testing.T) {
	noSchedule := strings.Replace(greenScoped, "  schedule:\n    - cron: \"17 3 * * 1\"\n", "", 1)
	got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: noSchedule})
	if len(got) != 1 || got[0].Line != 1 || !strings.Contains(got[0].Message, "scheduled") || !strings.Contains(got[0].Message, "schedule") {
		t.Errorf("findings %v, want one at on: (line 1) naming the scheduled trigger", got)
	}

	if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: noSchedule, record.Path: unscheduled}); len(got) != 0 {
		t.Errorf("with scheduled left out of the record, and why: %v, want none", got)
	}

	noTags := strings.Replace(greenScoped, "    tags: ['v*']\n", "", 1)
	got = runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: noTags})
	if len(got) != 1 || !strings.Contains(got[0].Message, "release-tag") {
		t.Errorf("a push to main alone with release-tag declared: %v, want one naming release-tag", got)
	}
}
