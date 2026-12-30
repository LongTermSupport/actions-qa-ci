package actionlint_test

import (
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
	"github.com/LongTermSupport/actions-qa-ci/internal/lanes/actionlint"
)

// actionsqaci.singleDocument leaves a workflow the parser gives up on to this lane, so this lane
// has to say something about each of these, or the singleDocument rule has to.
func TestAWorkflowBrokenJustAfterItsFirstDocumentIsReportedByOneOfTheTwo(t *testing.T) {
	const workflow = "name: x\non: push\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n"

	for name, after := range map[string]string{
		"a marker then a reserved character":  "---\n@x\n",
		"an end marker then the same":         "...\n@x\n",
		"a marker then an unterminated quote": "---\n\"x\n",
	} {
		target := inProject(t, fixture{
			target: ".github/workflows/w.yml",
			files:  map[string]string{".github/workflows/w.yml": workflow + after},
		})

		linted, err := actionlint.Lint(target)
		if err != nil {
			t.Errorf("%s: %v", name, err)

			continue
		}
		own, err := firstparty.CheckSingleDocument(target)
		if err != nil {
			t.Errorf("%s: %v", name, err)

			continue
		}
		if len(linted)+len(own) == 0 {
			t.Errorf("%s: neither lane reports it", name)
		}
	}
}
