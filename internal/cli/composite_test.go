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

func TestAShellcheckRuleRunAloneReadsACompositeAction(t *testing.T) {
	t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))
	repository(t, map[string]string{workflowPath: cleanWorkflow, "action.yml": compositeAction})

	got := runWith(t, realEnv(t, nil), "rule", "actionsqaci.shellcheck.SC2115", "action.yml", "--format", "agent")

	if got.code != cli.ExitFindings || !strings.Contains(got.stdout, "action.yml:6") {
		t.Errorf("exit = %d; stdout %q, stderr %q", got.code, got.stdout, got.stderr)
	}
}

// An action none of whose shell ShellCheck reads is not named as one whose shell is checked.
func TestAnActionWithNoShellToCheckIsNamedAsNotAnalysed(t *testing.T) {
	const head = "name: a\ndescription: d\nruns:\n"
	for name, text := range map[string]string{
		"a node action":         head + "  using: node24\n  main: index.js\n",
		"only another shell":    head + "  using: composite\n  steps:\n    - run: echo hi\n      shell: pwsh\n",
		"only uses:":            head + "  using: composite\n  steps:\n    - uses: actions/checkout@0000000000000000000000000000000000000000\n",
		"a shell from an input": head + "  using: composite\n  steps:\n    - run: echo hi\n      shell: ${{ inputs.shell }}\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))
			repository(t, map[string]string{workflowPath: cleanWorkflow, "action.yml": text})

			got := runWith(t, realEnv(t, nil), "check", "-t", "shellcheck,inlineSuppression", "--format", "agent")

			if got.code != cli.ExitOK || !strings.Contains(got.stderr, "no lane in this build analyses action.yml") || strings.Contains(got.stderr, "only the shell") {
				t.Errorf("exit = %d; stderr %q", got.code, got.stderr)
			}
		})
	}
}

// Steps that cannot be read are not steps with nothing in them.
func TestACompositeActionWhoseStepsCannotBeReadIsNoCleanRun(t *testing.T) {
	const head = "name: a\ndescription: d\nruns:\n  using: composite\n"
	for name, text := range map[string]string{
		"steps that are a mapping": head + "  steps:\n    run: echo hi\n",
		"a step that is a string":  head + "  steps:\n    - echo hi\n",
		"a script that is a list":  head + "  steps:\n    - run: [echo, hi]\n      shell: bash\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))
			repository(t, map[string]string{workflowPath: cleanWorkflow, "action.yml": text})

			got := runWith(t, realEnv(t, nil), "check", "-t", "shellcheck", "--format", "agent")

			if got.code != cli.ExitToolchainFault || !strings.Contains(got.stderr, "action.yml") {
				t.Errorf("exit = %d, want %d; stdout %q, stderr %q", got.code, cli.ExitToolchainFault, got.stdout, got.stderr)
			}
		})
	}
}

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
