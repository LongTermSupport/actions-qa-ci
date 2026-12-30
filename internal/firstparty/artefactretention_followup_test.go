package firstparty_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
	"github.com/LongTermSupport/actions-qa-ci/internal/record"
)

func TestArtefactRetentionRecordsAnyFileTheProjectCanHaveJudged(t *testing.T) {
	accepted := map[string]string{
		"an action elsewhere": keeps("tools/pack/action.yml", "", "14", goodReason),
		"a workflow template": keeps("templates/ci.yaml", "build", "14", goodReason),
	}
	for name, text := range accepted {
		inTree(t, map[string]string{record.Path: text})
		got, err := firstparty.CheckRecord(everything)(record.Path)
		if err != nil || len(got) != 0 {
			t.Errorf("%s: findings %v, error %v, want the entry accepted", name, got, err)
		}
	}

	refused := map[string]string{
		"not YAML":                     keeps("src/x.txt", "build", "14", goodReason),
		"an action elsewhere, by job":  keeps("tools/pack/action.yml", "build", "14", goodReason),
		"a workflow elsewhere, no job": keeps("templates/ci.yml", "", "14", goodReason),
	}
	for name, text := range refused {
		inTree(t, map[string]string{record.Path: text})
		if _, err := firstparty.CheckRecord(everything)(record.Path); err == nil || !strings.Contains(err.Error(), "artefactRetention") {
			t.Errorf("%s: error %v, want the record refused", name, err)
		}
	}
}

func TestArtefactRetentionSaysWhatTheStepCanDo(t *testing.T) {
	cases := map[string]struct {
		text          string
		says, saysNot string
	}{
		"unset":    {uploads(upload, ""), "add retention-days: 1", "set retention-days"},
		"too long": {uploads(upload, days("30")), "set retention-days: 1", "add retention-days"},
		"over 400": {uploads(upload, days("500")), "at most 400", "record why"},
	}
	for name, c := range cases {
		inTree(t, map[string]string{workflow: c.text})
		got, err := firstparty.CheckArtefactRetention(everything)(workflow)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(got) != 1 || !strings.Contains(got[0].Message, c.says) || strings.Contains(got[0].Message, c.saysNot) {
			t.Errorf("%s: findings %v, want one that says %q and not %q", name, got, c.says, c.saysNot)
		}
	}
}

func TestArtefactRetentionSaysWhyAnEntryIsNotUsed(t *testing.T) {
	cases := map[string]struct{ text, says string }{
		"unset":         {uploads(upload, ""), "does not write its days as a number"},
		"an expression": {uploads(upload, days("${{ inputs.days }}")), "does not write its days as a number"},
		"short":         {uploads(upload, days("1")), "is not needed"},
		"no upload":     {uploads("actions/checkout@v4", ""), "is not needed"},
	}
	for name, c := range cases {
		inTree(t, map[string]string{workflow: c.text, record.Path: keeps(workflow, "build", "14", goodReason)})
		got, err := firstparty.CheckArtefactRetention(everything)(record.Path)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(got) != 1 || !strings.Contains(got[0].Message, c.says) {
			t.Errorf("%s: findings %v, want one that says %q", name, got, c.says)
		}
	}
}

// What an alias stands for is judged in every job that uses it.
func TestArtefactRetentionFollowsAliases(t *testing.T) {
	steps := func(with string) string {
		return "on: push\njobs:\n  build:\n    runs-on: x\n    steps: &s\n      - uses: " + upload + "\n        with: &w\n" + with +
			"  again:\n    runs-on: x\n    steps: *s\n  other:\n    runs-on: x\n    steps:\n      - uses: " + upload + "\n        with: *w\n"
	}
	for value, want := range map[string]int{"1": 0, "30": 3} {
		inTree(t, map[string]string{workflow: steps(days(value))})
		got, err := firstparty.CheckArtefactRetention(everything)(workflow)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != want {
			t.Errorf("%s days: findings %v, want %d", value, got, want)
		}
	}
}
