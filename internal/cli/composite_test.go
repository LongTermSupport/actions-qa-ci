package cli_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/cli"
)

// compositeAction has a finding in the step on line 6, an expression and a script of another
// shell that draw none, and a step with no script.
const compositeAction = `name: a
description: d
runs:
  using: composite
  steps:
    - run: |
        echo start
        rm -rf "$BUILD_DIR/"*
      shell: bash
    - run: echo "${{ inputs.who }}"
      shell: bash
    - run: rm -rf "$BUILD_DIR/"*
      shell: pwsh
    - uses: actions/checkout@0000000000000000000000000000000000000000
`

// The shell of a composite action is held to what the shell of a workflow step is (issue 77).
func TestShellInACompositeActionIsCheckedByShellCheck(t *testing.T) {
	for _, path := range []string{"action.yml", ".github/actions/a/action.yml"} {
		t.Run(path, func(t *testing.T) {
			t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))
			repository(t, map[string]string{workflowPath: cleanWorkflow, path: compositeAction})

			code, stdout, stderr := runReal(realEnv(t, thisProgram(t, roomy)), "check", "--format", "agent")

			if code != cli.ExitFindings || !strings.Contains(stdout, path+":6") || !strings.Contains(stdout, "actionsqaci.shellcheck.SC2115") || !strings.HasSuffix(stdout, "1 finding\n") {
				t.Errorf("exit = %d, want %d and one SC2115 at line 6; stdout %q, stderr %q", code, cli.ExitFindings, stdout, stderr)
			}
			if !strings.Contains(stderr, "only the shell in run: steps is checked in "+path) {
				t.Errorf("stderr %q; an action of which only the shell is checked must be named", stderr)
			}
		})
	}
}
