package firstparty_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
	"github.com/LongTermSupport/actions-qa-ci/internal/record"
)

const actionPath = ".github/actions/x/action.yml"

// uploads is a workflow of one job, build, with one step using the action with the given inputs.
func uploads(action, with string) string {
	text := "on: push\njobs:\n  build:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: " + action + "\n"
	if with != "" {
		text += "        with:\n" + with
	}

	return text
}

func days(value string) string { return "          retention-days: " + value + "\n" }

// keeps is a record that lets the job keep its artefact for the given days.
func keeps(path, job, allowed, reason string) string {
	entry := "version: 1\nartefactRetention:\n  - path: " + path + "\n"
	if job != "" {
		entry += "    job: " + job + "\n"
	}

	return entry + "    days: " + allowed + "\n    reason: \"" + reason + "\"\n"
}

const goodReason = "The publishing job waits for a manual approval that can take up to two weeks to arrive"

const upload = "actions/upload-artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9"

func TestArtefactRetentionWantsOneOrTwoDaysUnlessTheRecordSaysWhy(t *testing.T) {
	composite := "name: x\nruns:\n  using: composite\n  steps:\n    - uses: " + upload + "\n"
	recorded := keeps(workflow, "build", "14", goodReason)

	cases := map[string]struct {
		file     string
		text     string
		record   string
		findings int
	}{
		"not written":                {workflow, uploads(upload, ""), "", 1},
		"other inputs only":          {workflow, uploads(upload, "          path: out\n"), "", 1},
		"zero":                       {workflow, uploads(upload, days("0")), "", 1},
		"one":                        {workflow, uploads(upload, days("1")), "", 0},
		"two, quoted":                {workflow, uploads(upload, days("'2'")), "", 0},
		"three":                      {workflow, uploads(upload, days("3")), "", 1},
		"an expression":              {workflow, uploads(upload, days("${{ inputs.days }}")), "", 1},
		"not a number":               {workflow, uploads(upload, days("soon")), "", 1},
		"the input in another case":  {workflow, uploads(upload, "          Retention-Days: 1\n"), "", 0},
		"the action in another case": {workflow, uploads("Actions/Upload-Artifact@v4", ""), "", 1},
		"merge":                      {workflow, uploads("actions/upload-artifact/merge@v4", ""), "", 1},
		"pages unwritten":            {workflow, uploads("actions/upload-pages-artifact@v3", ""), "", 0},
		"pages kept long":            {workflow, uploads("actions/upload-pages-artifact@v3", days("30")), "", 1},
		"another action":             {workflow, uploads("actions/download-artifact@v4", ""), "", 0},
		"a composite action":         {actionPath, composite, "", 1},
		"recorded":                   {workflow, uploads(upload, days("14")), recorded, 0},
		"recorded, under it":         {workflow, uploads(upload, days("7")), recorded, 0},
		"raised above the record":    {workflow, uploads(upload, days("15")), recorded, 1},
		"recorded, unwritten":        {workflow, uploads(upload, ""), recorded, 1},
		"recorded for another job":   {workflow, uploads(upload, days("14")), keeps(workflow, "other", "14", goodReason), 1},
		"a composite recorded":       {actionPath, composite + "      with:\n        retention-days: 14\n", keeps(actionPath, "", "14", goodReason), 0},
	}

	for name, c := range cases {
		files := map[string]string{c.file: c.text}
		if c.record != "" {
			files[record.Path] = c.record
		}
		inTree(t, files)
		got, err := firstparty.CheckArtefactRetention(everything)(c.file)
		if err != nil {
			t.Errorf("%s: %v", name, err)

			continue
		}
		if len(got) != c.findings {
			t.Errorf("%s: findings %v, want %d", name, got, c.findings)

			continue
		}
		for _, f := range got {
			if f.ID != firstparty.ArtefactRetention || !strings.Contains(f.Message, "retention-days: 1") || !strings.Contains(f.Message, "artefactRetention") {
				t.Errorf("%s: finding %+v does not give the one-line fix and how to record a reason", name, f)
			}
		}
	}
}

func TestArtefactRetentionReportsARecordEntryNoStepNeeds(t *testing.T) {
	long := uploads(upload, days("14"))

	cases := map[string]struct {
		record   string
		text     string
		findings int
	}{
		"needed":               {keeps(workflow, "build", "14", goodReason), long, 0},
		"no such job":          {keeps(workflow, "other", "14", goodReason), long, 1},
		"no such file":         {keeps(".github/workflows/gone.yml", "build", "14", goodReason), long, 1},
		"the step is short":    {keeps(workflow, "build", "14", goodReason), uploads(upload, days("1")), 1},
		"the job uploads none": {keeps(workflow, "build", "14", goodReason), uploads("actions/checkout@v4", ""), 1},
	}

	for name, c := range cases {
		inTree(t, map[string]string{workflow: c.text, record.Path: c.record})
		got, err := firstparty.CheckArtefactRetention(everything)(record.Path)
		if err != nil {
			t.Errorf("%s: %v", name, err)

			continue
		}
		if len(got) != c.findings {
			t.Errorf("%s: findings %v, want %d", name, got, c.findings)
		}
	}
}

func TestArtefactRetentionEntriesAreHeldToShapeAndReason(t *testing.T) {
	refused := map[string]string{
		"two days need no entry": keeps(workflow, "build", "2", goodReason),
		"a workflow with no job": keeps(workflow, "", "14", goodReason),
		"neither kind of file":   keeps("src/x.yml", "build", "14", goodReason),
		"an empty entry":         "version: 1\nartefactRetention:\n  -\n",
		"listed twice":           keeps(workflow, "build", "14", goodReason) + "  - path: " + workflow + "\n    job: build\n    days: 30\n    reason: \"" + goodReason + "\"\n",
		"days left out":          "version: 1\nartefactRetention:\n  - path: " + workflow + "\n    job: build\n    reason: \"" + goodReason + "\"\n",
	}
	for name, text := range refused {
		inTree(t, map[string]string{record.Path: text})
		if _, err := firstparty.CheckRecord(everything)(record.Path); err == nil || !strings.Contains(err.Error(), "artefactRetention") {
			t.Errorf("%s: error %v, want the record refused at its artefactRetention entry", name, err)
		}
	}

	inTree(t, map[string]string{record.Path: keeps(workflow, "build", "14", "needed")})
	got, err := firstparty.CheckRecord(everything)(record.Path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != firstparty.UnjustifiedException {
		t.Errorf("a generic reason: findings %v, want one of %s", got, firstparty.UnjustifiedException)
	}
}
