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

// A required check of main that only a workflow filtered to another branch produces is never
// reported on a pull request to main.
func TestSweepArmProtectionOfAWorkflowFilteredToAnotherBranch(t *testing.T) {
	got := armProtection(t, "on:\n  pull_request:\n    branches: [develop]\njobs:\n  test:\n    runs-on: ubuntu-24.04-arm\n    steps:\n      - run: make\n", "test")
	if len(got) != 1 {
		t.Errorf("findings %v, want one", got)
	}
}

// A repository whose default branch is master has its pushes to it judged as main's are.
func TestSweepPushConcurrencyOfAMasterDefault(t *testing.T) {
	sweepOne(t, "on:\n  push:\n    branches: [master]\n"+sweepJobs, firstparty.CheckPushConcurrency)
}

// A status check function replaces the success() a needs implies, so the job runs when the job
// it needs was skipped.
func TestSweepFanoutOfANeedsOverriddenByNotFailure(t *testing.T) {
	sweepOne(t, sweepWatcher("github.event.workflow_run.conclusion == 'failure'")+
		"  after:\n    needs: test\n    if: ${{ !failure() }}\n    runs-on: ubuntu-24.04\n    steps:\n      - run: make\n",
		firstparty.CheckWorkflowRunFanout)
}
