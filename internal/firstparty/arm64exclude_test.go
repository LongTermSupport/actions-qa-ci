package firstparty_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
)

// An exclude that compares a value this check has not read may drop the arm64 combination, so
// that combination is not taken to run.
func TestArm64RunnerDoesNotCountACombinationAnUnreadExcludeMayDrop(t *testing.T) {
	const both = "[ubuntu-24.04, ubuntu-24.04-arm]"
	steps := "    runs-on: ${{ matrix.runner }}\n    steps:\n      - run: make test\n"
	job := func(matrix string) string {
		return "jobs:\n  test:\n    strategy:\n      matrix:\n" + matrix + steps
	}
	direct := func(matrix string) map[string]string {
		return map[string]string{workflow: "on: push\n" + job(matrix)}
	}
	excluding := func(entry string) string { return "        exclude:\n          - " + entry + "\n" }
	runners := "        runner: " + both + "\n"

	cases := map[string]struct {
		files    map[string]string
		findings int
	}{
		"the runner itself": {direct(runners + excluding("runner: ${{ vars.SKIP }}")), 1},
		"a mistyped input of a called workflow": {map[string]string{
			workflow:   "on: push\njobs:\n  call:\n    uses: ./.github/workflows/called.yml\n",
			calledPath: "on:\n  workflow_call:\n    inputs:\n      x:\n        type: boolean\n        default: 'false'\n" + job(runners+excluding("runner: ${{ inputs.x }}")),
		}, 1},
		"another key of the combination":   {direct(runners + "        go: [a]\n" + excluding("go: ${{ vars.SKIP }}")), 1},
		"a value of the matrix":            {direct(runners + "        go: ['${{ vars.GO }}']\n" + excluding("go: a")), 1},
		"a key that rules the arm leg out": {direct(runners + "        go: [a]\n" + excluding("runner: ubuntu-24.04\n            go: ${{ vars.SKIP }}")), 0},
		"an arm leg an include adds":       {direct(runners + excluding("runner: ${{ vars.SKIP }}") + "        include:\n          - runner: windows-11-arm\n"), 0},
		"the matrix of a call": {map[string]string{
			workflow: "on: push\njobs:\n  call:\n    strategy:\n      matrix:\n        runner: [ubuntu-24.04-arm]\n" + excluding("runner: ${{ vars.SKIP }}") +
				"    uses: ./.github/workflows/called.yml\n    with:\n      runner: ${{ matrix.runner }}\n",
			calledPath: "on:\n  workflow_call:\n    inputs:\n      runner:\n        type: string\njobs:\n  test:\n    runs-on: ${{ inputs.runner }}\n    steps:\n      - run: make test\n",
		}, 1},
	}

	for name, c := range cases {
		got := runRule(t, firstparty.CheckArm64Runner, c.files)
		if len(got) != c.findings {
			t.Errorf("%s: findings %v, want %d", name, got, c.findings)
		}
	}
}

func TestArm64RunnerUnreadExcludeFollowUps(t *testing.T) {
	const steps = "    steps:\n      - run: make test\n"
	const matrixJob = "jobs:\n  test:\n    strategy:\n      matrix:\n        runner: [ubuntu-24.04, ubuntu-24.04-arm]\n"

	// A literal field rules the exclude out, whatever the field beside it holds.
	ruledOut := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: "on: push\n" + matrixJob +
		"        target:\n          - os: linux\n            version: ${{ vars.VERSION }}\n" +
		"        exclude:\n          - target:\n              os: windows\n              version: a\n" +
		"    runs-on: ${{ matrix.runner }}\n" + steps})
	if len(ruledOut) != 0 {
		t.Errorf("an object value a literal field rules out: findings %v, want none", ruledOut)
	}

	// The finding says the exclude is the cause, not the runner.
	blamed := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: "on: push\n" + matrixJob +
		"        exclude:\n          - runner: ${{ vars.SKIP }}\n    runs-on: ${{ matrix.runner }}\n" + steps})
	if len(blamed) != 1 || !strings.Contains(blamed[0].Message, "exclude") || strings.Contains(blamed[0].Message, "runner could not be read") {
		t.Errorf("findings %v, want one that blames the exclude", blamed)
	}

	// An unread exclude on a call reaches through a nested call.
	nested := runRule(t, firstparty.CheckArm64Runner, map[string]string{
		workflow: "on: push\njobs:\n  call:\n    strategy:\n      matrix:\n        go: [a]\n        exclude:\n          - go: ${{ vars.SKIP }}\n" +
			"    uses: ./.github/workflows/called.yml\n",
		calledPath:                    "on:\n  workflow_call:\njobs:\n  inner:\n    uses: ./.github/workflows/inner.yml\n",
		".github/workflows/inner.yml": "on:\n  workflow_call:\njobs:\n  test:\n    runs-on: ubuntu-24.04-arm\n" + steps,
	})
	if len(nested) != 1 || !strings.Contains(nested[0].Message, "exclude") {
		t.Errorf("a nested call: findings %v, want one that blames the exclude", nested)
	}
}
