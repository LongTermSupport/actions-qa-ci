package firstparty_test

import (
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/finding"
	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
)

const sweepJobs = "jobs:\n  test:\n    runs-on: ubuntu-24.04\n    steps:\n      - run: make\n"

func sweepOne(t *testing.T, workflow string, run func(string) ([]finding.Finding, error)) {
	t.Helper()
	inTree(t, map[string]string{".github/workflows/ci.yml": workflow})
	got, err := run(".github/workflows/ci.yml")
	if err != nil || len(got) != 1 {
		t.Errorf("findings %v, error %v, want one", got, err)
	}
}

func sweepWatcher(condition string) string {
	return "on:\n  workflow_run:\n    workflows: [CI]\n    types: [completed]\njobs:\n  test:\n    if: " + condition +
		"\n    runs-on: ubuntu-24.04\n    steps:\n      - run: make\n"
}

// Negating a comparison admits every other conclusion, cancelled among them.
func TestSweepFanoutOfANegatedComparison(t *testing.T) {
	sweepOne(t, sweepWatcher(`"!(github.event.workflow_run.conclusion == 'success')"`), firstparty.CheckWorkflowRunFanout)
}

// A second way in that does not look at the conclusion admits every one.
func TestSweepFanoutOfAnOrWithoutTheConclusion(t *testing.T) {
	sweepOne(t, sweepWatcher(`github.event.workflow_run.conclusion == 'success' || github.ref == 'refs/heads/main'`), firstparty.CheckWorkflowRunFanout)
}

// GitHub runs a value with a step from that value to the end, so 0/1 is every minute.
func TestSweepScheduleOfAStepOfOne(t *testing.T) {
	sweepOne(t, "on:\n  schedule:\n    - cron: '0/1 * * * *'\n"+sweepJobs, firstparty.CheckScheduleBudget(everythingIsKnown))
}

// A push's sha is the branch's head and a pull request's is its merge commit.
func TestSweepEventKeyOfTheSha(t *testing.T) {
	sweepOne(t, "on:\n  push:\n    branches: ['feature/**']\n  pull_request:\nconcurrency:\n  group: ci-${{ github.sha }}\n  cancel-in-progress: true\n"+sweepJobs,
		firstparty.CheckEventConcurrencyKey)
}
