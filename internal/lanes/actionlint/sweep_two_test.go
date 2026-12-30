package actionlint_test

import (
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
	"github.com/LongTermSupport/actions-qa-ci/internal/lanes/actionlint"
)

// A ShellCheck directive written with a YAML escape is obeyed by ShellCheck and is not in the
// file's text for actionsqaci.inlineSuppression to find.
func TestSweepAnEscapedShellcheckDirectiveIsNoticed(t *testing.T) {
	target := inProject(t, workflow(pushTrigger, "", "    steps:\n      - run: \"\\x23 shellcheck disable=SC2115\\nrm -rf $DIR/*\"\n"))

	linted, err := actionlint.Lint(target)
	if err != nil {
		t.Fatal(err)
	}
	inline, err := firstparty.CheckInlineSuppression(target)
	if err != nil {
		t.Fatal(err)
	}

	if len(linted)+len(inline) == 0 {
		t.Error("neither the finding nor the suppression is reported")
	}
}
