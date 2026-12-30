package firstparty_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
	"github.com/LongTermSupport/actions-qa-ci/internal/gitindex/gitindextest"
	"github.com/LongTermSupport/actions-qa-ci/internal/record"
)

// An entry for a file no lane reads allows nothing, and is listed as if it did.
func TestArtefactRetentionReportsAnEntryForAFileThatIsNotJudged(t *testing.T) {
	const action = "tools/pack/action.yml"
	composite := "name: x\nruns:\n  using: composite\n  steps:\n    - uses: " + upload + "\n      with:\n        retention-days: 14\n"
	entry := keeps(action, "", "14", goodReason)

	for name, c := range map[string]struct {
		record   string
		findings int
	}{
		"not included": {entry, 1},
		"included":     {entry + "analyse:\n  include:\n    - tools/*/action.yml\n", 0},
	} {
		inTree(t, map[string]string{action: composite, record.Path: c.record})
		gitindextest.Write(t, ".", gitindextest.Files(action)...)
		got, err := firstparty.CheckArtefactRetention(everything)(record.Path)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(got) != c.findings {
			t.Errorf("%s: findings %v, want %d", name, got, c.findings)

			continue
		}
		for _, f := range got {
			if !strings.Contains(f.Message, "analyse.include") {
				t.Errorf("%s: finding %+v does not say how to have the file judged", name, f)
			}
		}
	}
}

// The job and path of an entry are written into the agent summary, so what cannot be a line of it
// is refused as a fault of the record.
func TestArtefactRetentionRefusesAJobOrPathThatIsNotOne(t *testing.T) {
	for name, text := range map[string]string{
		"a job with a line break":      keeps(workflow, "\"a\\nb\"", "14", goodReason),
		"a job with a comment marker":  keeps(workflow, "\"<!-- x\"", "14", goodReason),
		"a job with a space":           keeps(workflow, "\"a b\"", "14", goodReason),
		"a path with a comment marker": keeps("\"tools/<!--/action.yml\"", "", "14", goodReason),
		"a path with a line separator": keeps("\"tools/a\\u2028b/action.yml\"", "", "14", goodReason),
	} {
		inTree(t, map[string]string{record.Path: text})
		if _, err := firstparty.CheckRecord(everything)(record.Path); err == nil || !strings.Contains(err.Error(), "artefactRetention") {
			t.Errorf("%s: error %v, want the record refused", name, err)
		}
	}
}
