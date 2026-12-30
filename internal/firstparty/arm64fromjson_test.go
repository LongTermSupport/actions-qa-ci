package firstparty_test

import (
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
)

// A reusable workflow often takes its runners as a JSON string input, with arm64 in the default.
func TestArm64RunnerReadsFromJSONOfAnInputsValueInACalledWorkflow(t *testing.T) {
	const both, amd = `'["ubuntu-24.04", "ubuntu-24.04-arm"]'`, `'["ubuntu-24.04"]'`
	const conditional = `${{ fromJSON(inputs.arm64 && inputs.runners || '["ubuntu-24.04"]') }}`

	called := func(def, matrix, runsOn string) string {
		return "on:\n  workflow_call:\n    inputs:\n      runners:\n        type: string\n        default: " + def +
			"\n      arm64:\n        type: boolean\n        default: true\n" +
			"jobs:\n  test:\n" + matrix + "    runs-on: " + runsOn + "\n    steps:\n      - run: make test\n"
	}
	matrixed := func(def, value string) string {
		return called(def, "    strategy:\n      matrix:\n        runner: "+value+"\n", "${{ matrix.runner }}")
	}
	caller := func(with string) string {
		text := "on: push\njobs:\n  call:\n    uses: ./.github/workflows/called.yml\n"
		if with != "" {
			text += "    with:\n      " + with + "\n"
		}

		return text
	}

	cases := map[string]struct {
		called, with string
		findings     int
	}{
		"the default has arm64":            {matrixed(both, "${{ fromJSON(inputs.runners) }}"), "", 0},
		"the default is amd64 only":        {matrixed(amd, "${{ fromJSON(inputs.runners) }}"), "", 1},
		"the caller passes amd64 only":     {matrixed(both, "${{ fromJSON(inputs.runners) }}"), "runners: " + amd, 1},
		"a condition that holds":           {matrixed(both, conditional), "", 0},
		"the caller turns arm64 off":       {matrixed(both, conditional), "arm64: false", 1},
		"runs-on itself":                   {called(`'"ubuntu-24.04-arm"'`, "", "${{ fromJSON(inputs.runners) }}"), "", 0},
		"the function in another case":     {matrixed(both, "${{ fromjson(inputs.runners) }}"), "", 0},
		"an input nobody knows":            {matrixed(both, "${{ fromJSON(inputs.other) }}"), "", 1},
		"a value that is not JSON":         {matrixed("nope", "${{ fromJSON(inputs.runners) }}"), "", 1},
		"an expression from elsewhere":     {matrixed(both, "${{ fromJSON(inputs.runners) }}"), "runners: ${{ vars.RUNNERS }}", 1},
		"a condition on something unread":  {matrixed(both, "${{ fromJSON(github.ref && inputs.runners) }}"), "", 1},
		"brackets, which are not followed": {matrixed(both, "${{ fromJSON((inputs.runners)) }}"), "", 1},
	}

	for name, c := range cases {
		got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: caller(c.with), calledPath: c.called})
		if len(got) != c.findings {
			t.Errorf("%s: findings %v, want %d", name, got, c.findings)
		}
	}
}
