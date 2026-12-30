package firstparty_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
	"github.com/LongTermSupport/actions-qa-ci/internal/gitindex/gitindextest"
	"github.com/LongTermSupport/actions-qa-ci/internal/record"
)

func TestArtefactRetentionJudgesAnEntryAsTheLanesReadFiles(t *testing.T) {
	const elsewhere, local = "tools/pack/action.yml", ".github/actions/x/action.yml"
	composite := "name: x\nruns:\n  using: composite\n  steps:\n    - uses: " + upload + "\n      with:\n        retention-days: 14\n"
	include := "analyse:\n  include:\n    - tools/*/action.yml\n"

	cases := map[string]struct {
		file, record string
		findings     int
		says         string
	}{
		"included but not tracked":     {elsewhere, keeps(elsewhere, "", "14", goodReason) + include, 1, "no lane reads"},
		"an action of the default set": {local, keeps(local, "", "14", goodReason), 0, ""},
		"a file that is not there":     {local, keeps("tools/gone/action.yml", "", "14", goodReason), 1, "no such file"},
	}
	for name, c := range cases {
		inTree(t, map[string]string{c.file: composite, record.Path: c.record})
		gitindextest.Write(t, ".", gitindextest.Files(record.Path)...)
		got, err := firstparty.CheckArtefactRetention(everything)(record.Path)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(got) != c.findings {
			t.Errorf("%s: findings %v, want %d", name, got, c.findings)

			continue
		}
		for _, f := range got {
			if !strings.Contains(f.Message, c.says) {
				t.Errorf("%s: finding %+v does not say %q", name, f, c.says)
			}
		}
	}
}

// These pass as the code stands; they are here so that narrowing either check fails.
func TestArtefactRetentionEntryShapes(t *testing.T) {
	inTree(t, map[string]string{record.Path: keeps(workflow, "_Build-2_x", "14", goodReason)})
	if _, err := firstparty.CheckRecord(everything)(record.Path); err != nil {
		t.Errorf("a job id of every kind of character: %v", err)
	}

	inTree(t, map[string]string{record.Path: keeps(workflow, "Build", "14", goodReason)})
	if _, err := firstparty.CheckRecord(everything)(record.Path); err != nil {
		t.Errorf("a job id starting with a capital: %v", err)
	}

	// include does not widen the lanes to another file of the default set.
	const dependabot = ".github/dependabot.yml"
	inTree(t, map[string]string{
		dependabot:  uploads(upload, days("14")),
		record.Path: keeps(dependabot, "build", "14", goodReason) + "analyse:\n  include:\n    - .github/*.yml\n",
	})
	gitindextest.Write(t, ".", gitindextest.Files(dependabot)...)
	got, err := firstparty.CheckArtefactRetention(everything)(record.Path)
	if err != nil || len(got) != 1 {
		t.Errorf("an included file of the default set: findings %v, error %v, want one", got, err)
	}

	inTree(t, map[string]string{record.Path: keeps("\"tools/-->/action.yml\"", "", "14", goodReason)})
	if _, err := firstparty.CheckRecord(everything)(record.Path); err == nil || !strings.Contains(err.Error(), "comment marker") {
		t.Errorf("a path closing a comment: %v, want the record refused", err)
	}
}
