package actionlint_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/lanes/actionlint"
)

// GitHub resolves a uses: value that starts $/ to the workflow's own repository, and takes no
// ref with it. The compiled-in actionlint predates the form.
func TestTheSelfRepositoryFormIsNotReportedAsAMissingRef(t *testing.T) {
	const top = "name: x\non: push\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n"

	for name, c := range map[string]struct {
		uses     string
		reported bool
	}{
		"the root action":          {"$/", false},
		"an action in a directory": {"$/my-action", false},
		"no ref and no prefix":     {"actions/checkout", true},
	} {
		target := inProject(t, fixture{
			target: ".github/workflows/w.yml",
			files:  map[string]string{".github/workflows/w.yml": top + "      - uses: " + c.uses + "\n"},
		})

		found, err := actionlint.Lint(target)
		if err != nil {
			t.Errorf("%s: %v", name, err)

			continue
		}
		if reported := len(found) != 0; reported != c.reported {
			t.Errorf("%s: findings %+v, want reported = %v", name, found, c.reported)
		}
		for _, f := range found {
			if !strings.Contains(f.Message, c.uses) {
				t.Errorf("%s: the finding does not name %s: %s", name, c.uses, f.Message)
			}
		}
	}
}

// A job calls a workflow file, so the form that names anything else is still refused.
func TestAJobThatCallsSomethingOtherThanAWorkflowFileIsStillReported(t *testing.T) {
	for _, uses := range []string{"$/my-action", "$/.github/workflows/sub/r.yml", "$/.github/workflows/r.txt", "$/"} {
		target := inProject(t, fixture{
			target: ".github/workflows/w.yml",
			files:  map[string]string{".github/workflows/w.yml": "name: x\non: push\njobs:\n  a:\n    uses: " + uses + "\n"},
		})

		found, err := actionlint.Lint(target)
		if err != nil || len(found) == 0 {
			t.Errorf("%s: findings %+v, error %v; want one", uses, found, err)
		}
	}
}

func TestTheSelfRepositoryFormCallsAReusableWorkflow(t *testing.T) {
	target := inProject(t, fixture{
		target: ".github/workflows/w.yml",
		files: map[string]string{
			".github/workflows/w.yml": "name: x\non: push\njobs:\n  a:\n    uses: $/.github/workflows/r.yml\n",
			".github/workflows/r.yml": "on: workflow_call\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: echo hi\n",
		},
	})

	found, err := actionlint.Lint(target)
	if err != nil || len(found) != 0 {
		t.Errorf("findings %+v, error %v; want none", found, err)
	}
}
