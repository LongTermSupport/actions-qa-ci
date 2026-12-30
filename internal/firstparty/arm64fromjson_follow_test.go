package firstparty_test

import (
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
)

// Truthiness, omitted inputs and the forms of the call, as GitHub reads them.
func TestArm64RunnerReadsInputsAsGitHubDoes(t *testing.T) {
	const both, amd = `'["ubuntu-24.04", "ubuntu-24.04-arm"]'`, `'["ubuntu-24.04"]'`
	// The condition picks both architectures when x is true, amd64 alone when it is not.
	const onX = `${{ fromJSON(inputs.x && inputs.runners || '["ubuntu-24.04"]') }}`

	called := func(x, value string) string {
		return "on:\n  workflow_call:\n    inputs:\n      runners:\n        type: string\n        default: " + both +
			"\n      arm64:\n        type: boolean\n        default: true\n      x:\n" + x +
			"jobs:\n  test:\n    strategy:\n      matrix:\n        runner: " + value +
			"\n    runs-on: ${{ matrix.runner }}\n    steps:\n      - run: make test\n"
	}
	number := func(def string) string { return "        type: number\n        default: " + def + "\n" }
	const text = "        type: string\n"

	cases := map[string]struct {
		called   string
		findings int
	}{
		"zero with a point":             {called(number("0.0"), onX), 1},
		"minus zero":                    {called(number("-0"), onX), 1},
		"zero in hex":                   {called(number("0x0"), onX), 1},
		"one":                           {called(number("1"), onX), 0},
		"a string input saying false":   {called(text+"        default: false\n", onX), 0},
		"a string with no default":      {called(text, "${{ fromJSON(inputs.x || inputs.runners) }}"), 0},
		"a number with no default":      {called("        type: number\n", "${{ fromJSON(inputs.x || inputs.runners) }}"), 0},
		"written over several lines":    {called(text, "|\n          ${{ fromJSON(\n            inputs.runners\n          ) }}"), 0},
		"not":                           {called(text, "${{ fromJSON(!inputs.arm64 && "+amd+" || inputs.runners) }}"), 0},
		"and binds tighter than or":     {called(text, "${{ fromJSON(inputs.runners || inputs.arm64 && "+amd+") }}"), 0},
		"a quote written twice in text": {called(text, `${{ fromJSON('["it''s", "ubuntu-24.04-arm"]') }}`), 0},
	}

	for name, c := range cases {
		got := runRule(t, firstparty.CheckArm64Runner, map[string]string{
			workflow:   "on: push\njobs:\n  call:\n    uses: ./.github/workflows/called.yml\n",
			calledPath: c.called,
		})
		if len(got) != c.findings {
			t.Errorf("%s: findings %v, want %d", name, got, c.findings)
		}
	}
}
