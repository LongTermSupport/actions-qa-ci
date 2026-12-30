package actionlint_test

import (
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/lanes/actionlint"
)

// GitHub documents these properties of the job context; the compiled-in actionlint's schema
// predates them (issue 45).
func TestTheWorkflowPropertiesOfTheJobContextAreNotReported(t *testing.T) {
	for expression, reported := range map[string]bool{
		"job.workflow_ref":        false,
		"job.workflow_sha":        false,
		"job.workflow_repository": false,
		"job.workflow_file_path":  false,
		"job.workflow_shaa":       true,
		"github.job_workflow_sha": true,
		"runner.workflow_sha":     true,
	} {
		target := inProject(t, fixture{
			target: ".github/workflows/w.yml",
			files: map[string]string{".github/workflows/w.yml": "name: x\non: push\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n" +
				"      - env:\n          VALUE: ${{ " + expression + " }}\n        run: echo \"$VALUE\"\n"},
		})

		found, err := actionlint.Lint(target)
		if err != nil {
			t.Errorf("%s: %v", expression, err)

			continue
		}
		if got := len(found) != 0; got != reported {
			t.Errorf("%s: findings %+v, want reported = %v", expression, found, reported)
		}
	}
}
