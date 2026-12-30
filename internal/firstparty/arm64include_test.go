package firstparty_test

import (
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
)

// What an include may overwrite, and how GitHub reads a number in an exclude.
func TestArm64RunnerIncludeOverwritesAndNumberForms(t *testing.T) {
	const arm = "ubuntu-24.04-arm"
	const both = "        runner: [ubuntu-24.04, ubuntu-24.04-arm]\n"
	const onRunner = "    runs-on: ${{ matrix.runner }}\n"
	workflowOf := func(matrix, job string) map[string]string {
		return map[string]string{workflow: "on: push\njobs:\n  test:\n    strategy:\n      matrix:\n" + matrix +
			job + "    steps:\n      - run: make test\n"}
	}
	excluding := func(value, filter string) map[string]string {
		return workflowOf(both+"        go: ["+value+"]\n        exclude:\n          - runner: "+arm+"\n            go: "+filter+"\n", onRunner)
	}

	cases := map[string]struct {
		files    map[string]string
		findings int
	}{
		// The first entry may have joined the combination, which the second then overwrites.
		"an include overwriting one known only in part": {
			workflowOf("        target:\n          - {os: '${{ vars.OS }}', arch: x}\n        include:\n"+
				"          - {target: {os: linux}, runner: "+arm+"}\n          - {target: {arch: x}, runner: ubuntu-24.04}\n", onRunner), 1},
		"an include that may give a mapping the same value": {
			// h is absent from the second entry's own leg, so only the original combination counts.
			workflowOf("        os: ['${{ vars.OS }}']\n        h: [false]\n        include:\n"+
				"          - cfg: {runner: "+arm+"}\n          - {os: linux, cfg: {runner: "+arm+"}}\n",
				"    runs-on: ${{ matrix.cfg.runner }}\n    continue-on-error: ${{ matrix.h }}\n"), 0},
		// GitHub reads 010 as ten, and 1_000 as a string.
		"a number with a leading zero":     {excluding("010", "10"), 1},
		"a number with an underscore":      {excluding("1000", "1_000"), 0},
		"a quoted number with that zero":   {excluding("'010'", "10"), 1},
		"a quoted text keeps its own zero": {excluding("'010'", "'10'"), 0},
		// A string compared with a number converts by the expression rules, not by YAML's.
		"a string the expression rules do not read as infinity": {excluding("'.inf'", ".inf"), 0},
		"a string they read as infinity":                        {excluding("'Infinity'", ".inf"), 1},
		"infinity whatever its case":                            {excluding("'INFINITY'", ".inf"), 1},
		"a string they read as minus infinity":                  {excluding("'-Infinity'", "-.inf"), 1},
		// GitHub reads 0x and 0o in 32 bits, with a sign.
		"a hexadecimal string wider than 32 bits":   {excluding("'0x100000001'", "4294967297"), 0},
		"a hexadecimal string with the top bit set": {excluding("'0xFFFFFFFF'", "-1"), 1},
		// A decimal too large to hold is infinity, not a string.
		"two numbers too large to hold": {excluding("1e999", "1e1000"), 1},
	}

	for name, c := range cases {
		got := runRule(t, firstparty.CheckArm64Runner, c.files)
		if len(got) != c.findings {
			t.Errorf("%s: findings %v, want %d", name, got, c.findings)
		}
	}
}
