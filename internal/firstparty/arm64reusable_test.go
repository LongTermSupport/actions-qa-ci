package firstparty_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
)

const calledPath = ".github/workflows/called.yml"

func TestArm64RunnerJudgesALocalCalledWorkflowFromItsCall(t *testing.T) {
	const amd, arm = "ubuntu-24.04", "ubuntu-24.04-arm"

	caller := func(extra string) string {
		return "on: push\njobs:\n  call:\n    uses: ./.github/workflows/called.yml\n" + extra
	}
	job := func(runsOn string) string {
		return "jobs:\n  test:\n    runs-on: " + runsOn + "\n    steps:\n      - run: make test\n"
	}
	called := func(runsOn string) string { return "on: workflow_call\n" + job(runsOn) }
	withInput := func(def string) string {
		return "on:\n  workflow_call:\n    inputs:\n      runner:\n        type: string\n" + def + job("${{ inputs.runner }}")
	}
	passes := func(value string) string { return caller("    with:\n      runner: " + value + "\n") }
	matrix := func(runners string) string {
		return "    strategy:\n      matrix:\n        runner: " + runners + "\n    with:\n      runner: ${{ matrix.runner }}\n"
	}
	const second = ".github/workflows/second.yml"
	nested := "on: workflow_call\njobs:\n  inner:\n    uses: ./.github/workflows/second.yml\n"

	cases := map[string]struct {
		files    map[string]string
		findings int
		mention  string
	}{
		"amd64 only":                   {map[string]string{workflow: caller(""), calledPath: called(amd)}, 1, "test"},
		"arm64":                        {map[string]string{workflow: caller(""), calledPath: called(arm)}, 0, ""},
		"the self-repository form":     {map[string]string{workflow: "on: push\njobs:\n  call:\n    uses: $/.github/workflows/called.yml\n", calledPath: called(amd)}, 1, "called.yml"},
		"input passed, arm64":          {map[string]string{workflow: passes(arm), calledPath: withInput("")}, 0, ""},
		"input passed, amd64":          {map[string]string{workflow: passes(amd), calledPath: withInput("")}, 1, "test"},
		"input defaulted to arm64":     {map[string]string{workflow: caller(""), calledPath: withInput("        default: " + arm + "\n")}, 0, ""},
		"input defaulted to amd64":     {map[string]string{workflow: caller(""), calledPath: withInput("        default: " + amd + "\n")}, 1, "test"},
		"input over its default":       {map[string]string{workflow: passes(amd), calledPath: withInput("        default: " + arm + "\n")}, 1, "test"},
		"the caller's matrix has arm":  {map[string]string{workflow: caller(matrix("[" + amd + ", " + arm + "]")), calledPath: withInput("")}, 0, ""},
		"the caller's matrix has none": {map[string]string{workflow: caller(matrix("[" + amd + "]")), calledPath: withInput("")}, 1, "test"},
		"input unreadable":             {map[string]string{workflow: passes("${{ vars.RUNNER }}"), calledPath: withInput("        default: " + arm + "\n")}, 1, "could not be read"},
		"a call inside a call":         {map[string]string{workflow: caller(""), calledPath: nested, second: called(amd)}, 1, "second.yml"},
		"a call that cycles":           {map[string]string{workflow: caller(""), calledPath: "on: workflow_call\njobs:\n  again:\n    uses: ./.github/workflows/called.yml\n"}, 0, ""},
		"judged on its own triggers":   {map[string]string{workflow: caller(""), calledPath: "on: [workflow_call, workflow_dispatch]\n" + job(amd)}, 0, ""},
		"no such file":                 {map[string]string{workflow: caller("")}, 0, ""},
		"another repository":           {map[string]string{workflow: "on: push\njobs:\n  call:\n    uses: owner/repo/.github/workflows/called.yml@v1\n", calledPath: called(amd)}, 0, ""},
		"an include that is an expression": {map[string]string{
			workflow:   caller("    strategy:\n      matrix:\n        include: ${{ fromJSON(vars.LEGS) }}\n    with:\n      runner: ${{ matrix.runner }}\n"),
			calledPath: withInput(""),
		}, 1, "could not be read"},
		"two calls inside a called one": {map[string]string{
			workflow:   caller(""),
			calledPath: "on: workflow_call\njobs:\n  arm:\n    uses: ./.github/workflows/second.yml\n    with:\n      runner: " + arm + "\n  amd:\n    uses: ./.github/workflows/second.yml\n    with:\n      runner: " + amd + "\n",
			second:     withInput(""),
		}, 1, "amd"},
		"an input named in another case": {map[string]string{
			workflow:   caller("    with:\n      Runner: " + arm + "\n"),
			calledPath: withInput(""),
		}, 0, ""},
		"an omitted boolean is false": {map[string]string{
			workflow:   caller(""),
			calledPath: "on:\n  workflow_call:\n    inputs:\n      soft:\n        type: boolean\njobs:\n  test:\n    runs-on: " + arm + "\n    continue-on-error: ${{ inputs.soft }}\n    steps:\n      - run: make test\n",
		}, 0, ""},
		"two calls, one amd64": {map[string]string{
			workflow:   passes(arm) + "  other:\n    uses: ./.github/workflows/called.yml\n    with:\n      runner: " + amd + "\n",
			calledPath: withInput(""),
		}, 1, "other"},
	}

	for name, c := range cases {
		got := runRule(t, firstparty.CheckArm64Runner, c.files)
		if len(got) != c.findings {
			t.Errorf("%s: findings %v, want %d", name, got, c.findings)

			continue
		}
		if c.findings > 0 && !strings.Contains(got[0].Message, c.mention) {
			t.Errorf("%s: message %q lacks %q", name, got[0].Message, c.mention)
		}
	}
}
