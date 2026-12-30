package firstparty_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
	"github.com/LongTermSupport/actions-qa-ci/internal/record"
)

// A step that says 0 is still to be mended, so its entry is not to be removed.
func TestArtefactRetentionKeepsTheEntryOfAStepThatSaysZero(t *testing.T) {
	inTree(t, map[string]string{workflow: uploads(upload, days("0")), record.Path: keeps(workflow, "build", "14", goodReason)})
	got, err := firstparty.CheckArtefactRetention(everything)(record.Path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !strings.Contains(got[0].Message, "is not used") || strings.Contains(got[0].Message, "is not needed") {
		t.Errorf("findings %v, want one that says the entry is not used yet", got)
	}
}

// Declaring a file unanalysed leaves it unchecked, so having it judged is offered first.
func TestLintCoverageOffersToHaveAFileJudged(t *testing.T) {
	action := "tools/pack/action.yml"
	got, err := covered(t, map[string]string{action: "name: x\nruns:\n  using: composite\n  steps: []\n"}, action)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !strings.Contains(got[0].Message, "analyse.include") {
		t.Errorf("findings %v, want one that names analyse.include", got)
	}
}
