package firstparty_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/agentsummary"
)

// A required check of main produced only by a workflow that no pull request to main starts is
// never reported there.
func TestSweepRequiredChecksOfAWorkflowFilteredToAnotherBranch(t *testing.T) {
	got, err := checksIn(t, map[string]string{
		recordPath: requiredRecord("test"),
		".github/workflows/ci.yml": "on:\n  pull_request:\n    branches: [develop]\njobs:\n  test:\n" +
			"    runs-on: ubuntu-24.04\n    steps:\n      - run: make test\n",
	})
	if err != nil || len(got) != 1 {
		t.Errorf("findings %v, error %v, want one", got, err)
	}
}

// A generated region whose markers were indented is stale and unnoticed.
func TestSweepAgentSummaryOfIndentedMarkers(t *testing.T) {
	region := "  " + agentsummary.Begin + "\n  nothing that is current\n  " + agentsummary.End + "\n"
	if !strings.Contains(region, agentsummary.Begin) {
		t.Fatal("the fixture has no marker")
	}
	inTree(t, map[string]string{"CLAUDE.md": region})
	got, err := summaryCheck(summaryRegistry(t))(recordPath)
	if err != nil || len(got) != 1 {
		t.Errorf("findings %v, error %v, want one", got, err)
	}
}
