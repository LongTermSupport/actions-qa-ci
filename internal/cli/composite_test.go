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

	got := runWith(t, realEnv(t, nil), "rule", "--format", "agent", "actionsqaci.shellcheck.SC2115", "action.yml")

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

			if got.code != cli.ExitOK || !strings.Contains(got.stderr, "no lane in this build analyses action.yml") || strings.Contains(got.stderr, "only the scripts") {
				t.Errorf("exit = %d; stderr %q", got.code, got.stderr)
			}
		})
	}
}

// Steps that cannot be read are the project's mistake: a finding where it is, never a clean run
// and never a failure of the toolchain.
func TestACompositeActionWhoseStepsCannotBeReadIsAFinding(t *testing.T) {
	const head = "name: a\ndescription: d\nruns:\n  using: composite\n"
	for name, c := range map[string]struct{ text, at string }{
		"runs that is text":        {"name: a\ndescription: d\nruns: composite\n", "action.yml:3:"},
		"steps that are a mapping": {head + "  steps:\n    run: echo hi\n", "action.yml:6:"},
		"a step that is a string":  {head + "  steps:\n    - echo hi\n", "action.yml:6:"},
		"a step that is empty":     {head + "  steps:\n    -\n", "action.yml:6:"},
		"a step that is a list":    {head + "  steps:\n    - [echo]\n", "action.yml:6:"},
		"a script that is a list":  {head + "  steps:\n    - run: [echo, hi]\n      shell: bash\n", "action.yml:6:"},
		"a shell that is a list":   {head + "  steps:\n    - run: echo hi\n      shell: [bash]\n", "action.yml:7:"},
		"a using that is not text": {"name: a\ndescription: d\nruns:\n  using: !!binary Y29tcG9zaXRl\n  steps:\n    - run: echo $1\n      shell: bash\n", "action.yml:4:"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))
			repository(t, map[string]string{workflowPath: cleanWorkflow, "action.yml": c.text})

			for _, args := range [][]string{
				{"check", "-t", "shellcheck", "--format", "agent"},
				{"rule", "--format", "agent", "actionsqaci.actionlint.syntax-check", "action.yml"},
			} {
				got := runWith(t, realEnv(t, nil), args...)

				if got.code != cli.ExitFindings || !strings.Contains(got.stdout, c.at) || !strings.Contains(got.stdout, "actionsqaci.actionlint.syntax-check") {
					t.Errorf("%s: exit = %d, want %d with a finding at %s; stdout %q, stderr %q", args[0], got.code, cli.ExitFindings, c.at, got.stdout, got.stderr)
				}
			}
		})
	}
}

// A null tag on a collection does not make it nothing: what it holds is still read.
func TestANullTagOnACollectionHidesNothingInIt(t *testing.T) {
	const head = "name: a\ndescription: d\n"
	const steps = "\n    - run: rm -rf \"$DIR/\"*\n      shell: bash\n"
	const body = "\n  using: composite\n  steps:" + steps
	for name, c := range map[string]struct{ text, want string }{
		"runs":                     {head + "runs: !!null" + body, "actionsqaci.shellcheck.SC2115"},
		"runs through an alias":    {head + "x-runs: &r !!null" + body + "runs: *r\n", "actionsqaci.shellcheck.SC2115"},
		"steps that are a list":    {head + "runs:\n  using: composite\n  steps: !!null" + steps, "actionsqaci.shellcheck.SC2115"},
		"steps that are a mapping": {head + "runs:\n  using: composite\n  steps: !!null {}\n", "actionsqaci.actionlint.syntax-check"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))
			repository(t, map[string]string{workflowPath: cleanWorkflow, "action.yml": c.text})

			got := runWith(t, realEnv(t, nil), "check", "-t", "shellcheck", "--format", "agent")

			if got.code != cli.ExitFindings || !strings.Contains(got.stdout, c.want) {
				t.Errorf("exit = %d, want %d with %s; stdout %q, stderr %q", got.code, cli.ExitFindings, c.want, got.stdout, got.stderr)
			}
		})
	}
}

// One step that cannot be read does not leave the others unchecked.
func TestTheStepsBesideAnUnreadableOneAreStillChecked(t *testing.T) {
	t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))
	repository(t, map[string]string{workflowPath: cleanWorkflow, "action.yml": compositeAction + "    - echo hi\n"})

	got := runWith(t, realEnv(t, nil), "check", "-t", "shellcheck", "--format", "agent")

	if got.code != cli.ExitFindings || !strings.Contains(got.stdout, "actionsqaci.shellcheck.SC2115") || !strings.Contains(got.stdout, "actionsqaci.actionlint.syntax-check") {
		t.Errorf("exit = %d, want both findings; stdout %q, stderr %q", got.code, got.stdout, got.stderr)
	}
}

// What cannot be read is said in the words of the file, not in the program's types.
func TestAnUnreadableActionIsDescribedInTheFilesWords(t *testing.T) {
	for name, c := range map[string]struct{ text, want string }{
		"runs that is text":    {"name: a\ndescription: d\nruns: composite\n", "runs is not a mapping"},
		"runs that is a list":  {"name: a\ndescription: d\nruns: [composite]\n", "runs is not a mapping"},
		"an action of a list":  {"- name: a\n", "the action is not a mapping"},
		"an action of a value": {"composite\n", "the action is not a mapping"},
		"a using of a list":    {"name: a\ndescription: d\nruns:\n  using: [composite]\n  steps: []\n", "using is not a string"},
		"a using of a mapping": {"name: a\ndescription: d\nruns:\n  using: {a: b}\n", "using is not a string"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))
			repository(t, map[string]string{workflowPath: cleanWorkflow, "action.yml": c.text})

			got := runWith(t, realEnv(t, nil), "check", "-t", "shellcheck", "--format", "agent")

			if got.code != cli.ExitFindings || !strings.Contains(got.stdout, c.want) || strings.Contains(got.stdout, "struct {") {
				t.Errorf("exit = %d, want %d saying %q; stdout %q, stderr %q", got.code, cli.ExitFindings, c.want, got.stdout, got.stderr)
			}
		})
	}
}

// A part of a step that cannot be read does not leave the rest of that step unread.
func TestAStepWithAnUnreadableShellStillHasItsScriptChecked(t *testing.T) {
	const head = "name: a\ndescription: d\nruns:\n  using: composite\n  steps:\n"
	const script = "run: rm -rf \"$DIR/\"*\n"
	for name, c := range map[string]struct {
		text string
		want []string
	}{
		"the shell after the script":  {head + "    - " + script + "      shell: [bash]\n", []string{"actionsqaci.shellcheck.SC2115", "the shell of the step is not a string"}},
		"the shell before the script": {head + "    - shell: [bash]\n      " + script, []string{"actionsqaci.shellcheck.SC2115", "the shell of the step is not a string"}},
		"both unreadable":             {head + "    - shell: [bash]\n      run: [echo]\n", []string{"the shell of the step is not a string", "the run of the step is not a string"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))
			repository(t, map[string]string{workflowPath: cleanWorkflow, "action.yml": c.text})

			got := runWith(t, realEnv(t, nil), "check", "-t", "shellcheck", "--format", "agent")

			for _, want := range c.want {
				if got.code != cli.ExitFindings || !strings.Contains(got.stdout, want) {
					t.Errorf("exit = %d, want %d with %q; stdout %q, stderr %q", got.code, cli.ExitFindings, want, got.stdout, got.stderr)
				}
			}
		})
	}
}

// oneStepAction is a composite action with one step: its script, and what else the step states.
func oneStepAction(script, rest string) string {
	return "name: a\ndescription: d\ninputs:\n  title:\n    description: t\nruns:\n  using: composite\n  steps:\n    - run: " + script + "\n" + rest
}

// Untrusted input written into a composite action's script runs as code there, as it does in a
// workflow's step.
func TestUntrustedInputInACompositeActionsScriptIsAFinding(t *testing.T) {
	const bash = "      shell: bash\n"
	for name, text := range map[string]string{
		"an issue's title":        oneStepAction(`echo "${{ github.event.issue.title }}"`, bash),
		"the head ref":            oneStepAction(`echo "${{ github.head_ref }}"`, bash),
		"in another shell":        oneStepAction(`Write-Output "${{ github.event.issue.title }}"`, "      shell: pwsh\n"),
		"beside an unknown input": oneStepAction(`echo "${{ inputs.title || github.event.issue.title }}"`, bash),
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))
			repository(t, map[string]string{workflowPath: cleanWorkflow, "action.yml": text})

			for _, args := range [][]string{
				{"check", "-t", "shellcheck", "--format", "agent"},
				{"rule", "--format", "agent", "actionsqaci.actionlint.expression", "action.yml"},
			} {
				got := runWith(t, realEnv(t, nil), args...)

				if got.code != cli.ExitFindings || !strings.Contains(got.stdout, "action.yml:9:7 actionsqaci.actionlint.expression") {
					t.Errorf("%s: exit = %d, want %d with the finding at the run key; stdout %q, stderr %q", args[0], got.code, cli.ExitFindings, got.stdout, got.stderr)
				}
			}
		})
	}
}

// Every expression of every script is judged by itself, whatever another says, and each finding
// names where in its script it is.
func TestEachExpressionOfACompositeActionIsJudgedByItself(t *testing.T) {
	const bash = "      shell: bash\n"
	const title = "${{ github.event.pull_request.title }}"
	const block = "|\n        "
	for name, c := range map[string]struct {
		text   string
		places []string
	}{
		"after an input, same line":    {oneStepAction(block+`echo "${{ inputs.title }}" "`+title+`"`, bash), []string{"(script line 1, column 29)"}},
		"after an input, a later line": {oneStepAction(block+"echo \"${{ inputs.title }}\"\n        echo \""+title+`"`, bash), []string{"(script line 2, column 7)"}},
		"after another step's output":  {oneStepAction(block+`echo "${{ steps.a.outputs.v }}" "`+title+`"`, bash), []string{"(script line 1, column 34)"}},
		"after one that does not parse": {
			oneStepAction(block+`echo "${{ ( }}" "`+title+`"`, bash), []string{"(script line 1, column 18)"},
		},
		"twice on one line":                 {oneStepAction(block+`echo "`+title+title+`"`, bash), []string{"(script line 1, column 7)", "(script line 1, column 45)"}},
		"one input twice in one expression": {oneStepAction(block+`echo "${{ github.head_ref || github.head_ref }}"`, bash), []string{"(script line 1, column 7)"}},
		"in each of two steps":              {oneStepAction(block+`echo "`+title+`"`, bash+"    - run: "+block+"echo \""+title+"\"\n"+bash), []string{"action.yml:9:7", "action.yml:12:7"}},
		"on each of two lines":              {oneStepAction(block+`echo "`+title+"\"\n        echo \""+title+`"`, bash), []string{"(script line 1, column 7)", "(script line 2, column 7)"}},
		// A column counts characters, not bytes.
		"after a letter of two bytes": {oneStepAction(block+`echo é "`+title+`"`, bash), []string{"(script line 1, column 9)"}},
		// An opening inside a string literal is text of the expression that holds the literal.
		"beside a literal holding an opening": {oneStepAction(block+`echo "${{ format('${{', github.event.issue.title) }}"`, bash), []string{"(script line 1, column 7)"}},
		"after a literal holding an expression": {
			oneStepAction(block+`echo "${{ format('${{ github.head_ref }}') }}" "`+title+`"`, bash), []string{"(script line 1, column 49)"},
		},
		"through an object filter":           {oneStepAction(block+`echo "${{ join(github.event.commits.*.message) }}"`, bash), []string{"(script line 1, column 7)"}},
		"through brackets":                   {oneStepAction(block+`echo "${{ github.event['issue']['title'] }}"`, bash), []string{"(script line 1, column 7)"}},
		"beside a literal holding a closing": {oneStepAction(block+`echo "${{ format('}}{0}', github.event.issue.title) }}"`, bash), []string{"(script line 1, column 7)"}},
		"after one that never ends":          {oneStepAction(block+`echo "${{ github.head_ref" "`+title+`"`, bash), []string{"(script line 1, column 29)"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))
			repository(t, map[string]string{workflowPath: cleanWorkflow, "action.yml": c.text})

			got := runWith(t, realEnv(t, nil), "check", "-t", "shellcheck", "--format", "agent")

			if got.code != cli.ExitFindings || strings.Count(got.stdout, "(script line ") != len(c.places) {
				t.Errorf("exit = %d, want %d with %d findings; stdout %q, stderr %q", got.code, cli.ExitFindings, len(c.places), got.stdout, got.stderr)
			}
			for _, place := range c.places {
				if !strings.Contains(got.stdout, place) {
					t.Errorf("no finding at %s; stdout %q", place, got.stdout)
				}
			}
		})
	}
}

// An exception of the record covers the finding in an action file as it does elsewhere.
func TestAnExceptionCoversUntrustedInputInACompositeAction(t *testing.T) {
	t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))
	repository(t, map[string]string{
		workflowPath:                cleanWorkflow,
		"action.yml":                oneStepAction(`echo "${{ github.head_ref }}"`, "      shell: bash\n"),
		".github/actions-qa-ci.yml": jobsRecord("actionsqaci.actionlint.expression", "    path: action.yml\n"),
	})

	got := runWith(t, realEnv(t, nil), "check", "-t", "shellcheck", "--format", "agent")

	if got.code != cli.ExitOK {
		t.Errorf("exit = %d, want %d; stdout %q, stderr %q", got.code, cli.ExitOK, got.stdout, got.stderr)
	}
}

// scriptAction is a composite action with one step that uses an action, handed one input.
func scriptAction(uses, input, value string) string {
	return "name: a\ndescription: d\nruns:\n  using: composite\n  steps:\n    - uses: " + uses + "\n      with:\n        " + input + ": " + value + "\n"
}

const githubScript = "actions/github-script@60a0d83039c74a4aee543508d2ffcb1c3799cdea"

// The script handed to actions/github-script runs as code, as the script of a run: step does.
func TestUntrustedInputInACompositeActionsGithubScriptIsAFinding(t *testing.T) {
	const title = `core.info("${{ github.event.issue.title }}")`
	for name, text := range map[string]string{
		"the script":                scriptAction(githubScript, "script", title),
		"an input name in capitals": scriptAction(githubScript, "Script", title),
		"the action in capitals":    scriptAction("Actions/GitHub-Script@v7", "script", title),
		"after an input":            scriptAction(githubScript, "script", `core.info("${{ inputs.a }}${{ github.head_ref }}")`),
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))
			repository(t, map[string]string{workflowPath: cleanWorkflow, "action.yml": text})

			for _, args := range [][]string{
				{"check", "-t", "shellcheck", "--format", "agent"},
				{"rule", "--format", "agent", "actionsqaci.actionlint.expression", "action.yml"},
			} {
				got := runWith(t, realEnv(t, nil), args...)

				if got.code != cli.ExitFindings || !strings.Contains(got.stdout, "action.yml:8:9 actionsqaci.actionlint.expression") {
					t.Errorf("%s: exit = %d, want %d with the finding at the script key; stdout %q, stderr %q", args[0], got.code, cli.ExitFindings, got.stdout, got.stderr)
				}
			}
		})
	}
}

// Only what runs as a script is read for it, and a script that cannot be read is said to be.
func TestWhatElseACompositeActionHandsAnActionIsNotReadAsAScript(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		code int
	}{
		"ordinary input":          {scriptAction(githubScript, "script", `core.info("${{ inputs.title }}")`), cli.ExitOK},
		"another input":           {scriptAction(githubScript, "result-encoding", `"${{ github.head_ref }}"`), cli.ExitOK},
		"another action":          {scriptAction("actions/cache@v4", "script", `"${{ github.head_ref }}"`), cli.ExitOK},
		"a script that is a list": {scriptAction(githubScript, "script", "[a, b]"), cli.ExitFindings},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))
			repository(t, map[string]string{workflowPath: cleanWorkflow, "action.yml": c.text})

			got := runWith(t, realEnv(t, nil), "check", "-t", "shellcheck", "--format", "agent")

			if got.code != c.code {
				t.Errorf("exit = %d, want %d; stdout %q, stderr %q", got.code, c.code, got.stdout, got.stderr)
			}
		})
	}
}

// A script that holds no expression has still been looked at, so its action is not said to be
// unanalysed.
func TestAGithubScriptWithNoExpressionIsNotNamedAsUnanalysed(t *testing.T) {
	t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))
	repository(t, map[string]string{workflowPath: cleanWorkflow, "action.yml": scriptAction(githubScript, "script", `core.info("hello")`)})

	got := runWith(t, realEnv(t, nil), "check", "-t", "shellcheck", "--format", "agent")

	if got.code != cli.ExitOK || !strings.Contains(got.stderr, "only the scripts are checked in action.yml") || strings.Contains(got.stderr, "no lane") {
		t.Errorf("exit = %d, want %d; stderr %q", got.code, cli.ExitOK, got.stderr)
	}
}

// ShellCheck is needed only where there is shell for it to read.
func TestShellcheckIsNeededOnlyForAnActionWithARunStep(t *testing.T) {
	for name, c := range map[string]struct {
		text   string
		needed bool
	}{
		"a github-script step alone": {scriptAction(githubScript, "script", `core.info("hello")`), false},
		"a run step":                 {oneStepAction("echo hi", "      shell: bash\n"), true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", t.TempDir())
			repository(t, map[string]string{workflowPath: cleanWorkflow, "action.yml": c.text})

			got := runWith(t, realEnv(t, nil), "check", "-t", "shellcheck", "--format", "agent")

			asked := got.code != cli.ExitOK && strings.Contains(got.stderr, "cannot use the pinned ShellCheck")
			if asked != c.needed || (!c.needed && got.code != cli.ExitOK) {
				t.Errorf("exit = %d, ShellCheck needed = %v, want %v; stdout %q, stderr %q", got.code, asked, c.needed, got.stdout, got.stderr)
			}
		})
	}
}

// A key written as an alias of a key is the key it stands for.
func TestAKeyWrittenAsAnAliasIsRead(t *testing.T) {
	const head = "name: a\ndescription: d\nruns:\n  using: composite\n  steps:\n"
	const title = "${{ github.event.issue.title }}"
	for name, text := range map[string]string{
		"uses": head + "    - &k uses: actions/cache@v4\n    - *k : " + githubScript + "\n      with:\n        script: core.info(\"" + title + "\")\n",
		"script": head + "    - uses: " + githubScript + "\n      with:\n        &k script: core.info(1)\n    - uses: " + githubScript +
			"\n      with:\n        *k : core.info(\"" + title + "\")\n",
		"run": head + "    - &k run: echo hi\n      shell: bash\n    - *k : echo \"" + title + "\"\n      shell: bash\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))
			repository(t, map[string]string{workflowPath: cleanWorkflow, "action.yml": text})

			got := runWith(t, realEnv(t, nil), "check", "-t", "shellcheck", "--format", "agent")

			if got.code != cli.ExitFindings || !strings.Contains(got.stdout, " actionsqaci.actionlint.expression ") || !strings.HasSuffix(got.stdout, "1 finding\n") {
				t.Errorf("exit = %d, want %d with one expression finding; stdout %q, stderr %q", got.code, cli.ExitFindings, got.stdout, got.stderr)
			}
		})
	}
}

// A script that is not a string is one fault, however the action's name is written.
func TestAWorkflowsScriptThatIsNotAStringIsReportedOnce(t *testing.T) {
	const sha = "@60a0d83039c74a4aee543508d2ffcb1c3799cdea"
	for name, script := range map[string]string{
		"a list on the key's line":     " [a, b]\n",
		"a list on the lines after":    "\n            - a\n            - b\n",
		"a mapping on the lines after": "\n            a: b\n",
	} {
		for _, action := range []string{"actions/github-script", "Actions/GitHub-Script"} {
			t.Run(action+", "+name, func(t *testing.T) {
				t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))
				text := "on: pull_request\npermissions: {}\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: " + action + sha +
					"\n        with:\n          script:" + script
				repository(t, map[string]string{workflowPath: text})

				got := runWith(t, realEnv(t, nil), "check", "-t", "actionlint", "--format", "agent")

				if got.code != cli.ExitFindings || !strings.Contains(got.stdout, "actionsqaci.actionlint.syntax-check") || !strings.HasSuffix(got.stdout, "1 finding\n") {
					t.Errorf("exit = %d, want %d with one syntax-check finding; stdout %q, stderr %q", got.code, cli.ExitFindings, got.stdout, got.stderr)
				}
			})
		}
	}
}

// GitHub reads an action's name in any case, so a workflow's github-script script is judged however
// the action is written, and once.
func TestAWorkflowsGithubScriptIsJudgedInAnyCaseOfTheActionsName(t *testing.T) {
	const sha = "@60a0d83039c74a4aee543508d2ffcb1c3799cdea"
	for name, action := range map[string]string{
		"as written":  "actions/github-script" + sha,
		"in capitals": "Actions/GitHub-Script" + sha,
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))
			text := "on: pull_request\npermissions: {}\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: " + action +
				"\n        with:\n          script: core.info(\"${{ github.event.pull_request.title }}\")\n"
			repository(t, map[string]string{workflowPath: text})

			for _, args := range [][]string{
				{"check", "-t", "actionlint", "--format", "agent"},
				{"rule", "--format", "agent", "actionsqaci.actionlint.expression", workflowPath},
			} {
				got := runWith(t, realEnv(t, nil), args...)

				if got.code != cli.ExitFindings || !strings.Contains(got.stdout, workflowPath+":9:") || !strings.HasSuffix(got.stdout, "1 finding\n") {
					t.Errorf("%s: exit = %d, want %d with one finding at line 9; stdout %q, stderr %q", args[0], got.code, cli.ExitFindings, got.stdout, got.stderr)
				}
			}
		})
	}
}

// What an action is given, or reads of its own run, is no untrusted input: only that is reported.
func TestOrdinaryExpressionsInACompositeActionsScriptAreClean(t *testing.T) {
	const bash = "      shell: bash\n"
	for name, text := range map[string]string{
		"an input":                  oneStepAction(`echo "${{ inputs.title }}"`, bash),
		"the action's path":         oneStepAction(`"${{ github.action_path }}/run.sh"`, bash),
		"another step's output":     oneStepAction(`echo "${{ steps.earlier.outputs.value }}"`, bash),
		"a variable":                oneStepAction(`echo "${{ env.NAME }}"`, bash),
		"the commit":                oneStepAction(`echo "${{ github.sha }}"`, bash),
		"untrusted input in an env": oneStepAction(`echo "$TITLE"`, bash+"      env:\n        TITLE: ${{ github.event.issue.title }}\n"),
		"untrusted input only named in a string literal": oneStepAction("|\n        "+`echo "${{ format('${{ github.head_ref }}') }}"`, bash),
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))
			repository(t, map[string]string{workflowPath: cleanWorkflow, "action.yml": text})

			got := runWith(t, realEnv(t, nil), "check", "-t", "shellcheck", "--format", "agent")

			if got.code != cli.ExitOK {
				t.Errorf("exit = %d, want %d; stdout %q, stderr %q", got.code, cli.ExitOK, got.stdout, got.stderr)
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
			if !strings.Contains(stderr, "only the scripts are checked in "+path) {
				t.Errorf("stderr %q; an action of which only the scripts are checked must be named", stderr)
			}
		})
	}
}
