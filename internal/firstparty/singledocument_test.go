package firstparty_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
)

func TestSingleDocumentReportsContentAfterTheFirstDocument(t *testing.T) {
	const doc = "on: workflow_dispatch\n" + oneJob // six lines

	cases := map[string]struct {
		text string
		line int // of the finding, or 0 for none
	}{
		"one document":              {doc, 0},
		"a leading marker":          {"---\n" + doc, 0},
		"a trailing marker":         {doc + "---\n", 0},
		"a trailing comment":        {doc + "---\n# nothing more\n", 0},
		"an end marker":             {doc + "...\n", 0},
		"a trailing null":           {doc + "---\n~\n", 0},
		"a marker in a script":      {doc + "      - run: |\n          ---\n          on: push\n", 0},
		"an empty file":             {"", 0},
		"a first document unparsed": {"on: [\n", 0},
		"a second workflow":         {doc + "---\n" + doc, 8},
		"after an empty second":     {doc + "---\n---\non: push\n", 9},
		"after an empty first":      {"---\n---\n" + doc, 3},
		"a second scalar":           {doc + "--- text\n", 7},
		"a second unparsed":         {doc + "---\non: [\n", 1},
		"a tagged mapping":          {doc + "--- !!null\non: push\n", 7},
	}

	for name, c := range cases {
		got := runRule(t, firstparty.CheckSingleDocument, map[string]string{workflow: c.text})
		want := 0
		if c.line > 0 {
			want = 1
		}
		if len(got) != want {
			t.Errorf("%s: findings %v, want %d", name, got, want)

			continue
		}
		if want == 1 && (got[0].ID != firstparty.SingleDocument || got[0].Line != c.line || !strings.Contains(got[0].Message, "document")) {
			t.Errorf("%s: finding %+v, want %s at line %d", name, got[0], firstparty.SingleDocument, c.line)
		}
	}
}

// Nothing else reads an action file that does not parse, wherever in it the parser gives up.
func TestSingleDocumentReportsAnActionFileThatDoesNotParse(t *testing.T) {
	const action = "name: x\nruns:\n  using: composite\n  steps: []\n"

	cases := map[string]struct {
		text     string
		findings int
	}{
		"one document":                         {action, 0},
		"a marker then a reserved character":   {action + "---\n@x\n", 1},
		"an end marker then the same":          {action + "...\n@x\n", 1},
		"a marker then an unterminated quote":  {action + "---\n\"x\n", 1},
		"a first document that does not parse": {"name: [\n", 1},
	}

	for name, c := range cases {
		inTree(t, map[string]string{"action.yml": c.text})
		got, err := firstparty.CheckSingleDocument("action.yml")
		if err != nil {
			t.Errorf("%s: %v", name, err)

			continue
		}
		if len(got) != c.findings {
			t.Errorf("%s: findings %v, want %d", name, got, c.findings)
		}
	}
}
