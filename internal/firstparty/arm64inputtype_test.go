package firstparty_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
	"github.com/LongTermSupport/actions-qa-ci/internal/record"
)

// A value that is not of its input's declared type is not judged: GitHub would not run it, and a
// guess at its truth could pass a job that never runs on arm64.
func TestArm64RunnerLeavesAMistypedInputUnread(t *testing.T) {
	const onX = `${{ fromJSON(inputs.x && '["ubuntu-24.04", "ubuntu-24.04-arm"]' || '["ubuntu-24.04"]') }}`
	const quoted = `${{ fromJSON('["x''-arm", "ubuntu-24.04"]') }}`

	called := func(x, value, more string) string {
		return "on:\n  workflow_call:\n    inputs:\n      x:\n" + x + "jobs:\n  test:\n    strategy:\n      matrix:\n        runner: " + value +
			"\n" + more + "    runs-on: ${{ matrix.runner }}\n    steps:\n      - run: make test\n"
	}
	input := func(kind, def string) string {
		text := "        type: " + kind + "\n"
		if def != "" {
			text += "        default: " + def + "\n"
		}

		return text
	}

	cases := map[string]struct {
		called, with string
		findings     int
	}{
		"a boolean default written as text": {called(input("boolean", "'false'"), onX, ""), "", 1},
		"a number default written as text":  {called(input("number", "'0'"), onX, ""), "", 1},
		"a boolean passed as text":          {called(input("boolean", "true"), onX, ""), "x: 'true'", 1},
		"a boolean default":                 {called(input("boolean", "true"), onX, ""), "", 0},
		"a value passed to a string input":  {called(input("string", ""), onX, ""), "x: false", 0},
		// The exclude names the label with one quote, so it matches only if the doubled one is read.
		"a doubled quote": {called(input("string", ""), quoted, "        exclude:\n          - runner: \"x'-arm\"\n"), "", 1},
	}

	for name, c := range cases {
		caller := "on: push\njobs:\n  call:\n    uses: ./.github/workflows/called.yml\n"
		if c.with != "" {
			caller += "    with:\n      " + c.with + "\n"
		}
		got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: caller, calledPath: c.called})
		if len(got) != c.findings {
			t.Errorf("%s: findings %v, want %d", name, got, c.findings)
		}
	}
}

func TestArtefactRetentionDoesNotOfferToIncludeAFileOfTheDefaultSet(t *testing.T) {
	const dependabot = ".github/dependabot.yml"
	inTree(t, map[string]string{
		dependabot:  uploads(upload, days("14")),
		record.Path: keeps(dependabot, "build", "14", goodReason) + "analyse:\n  include:\n    - .github/*.yml\n",
	})
	got, err := firstparty.CheckArtefactRetention(everything)(record.Path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !strings.Contains(got[0].Message, "remove the entry") || strings.Contains(got[0].Message, "analyse.include") {
		t.Errorf("findings %v, want one that says only to remove the entry", got)
	}
}
