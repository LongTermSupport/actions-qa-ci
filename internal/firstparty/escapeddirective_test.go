package firstparty_test

import (
	"slices"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
)

// ShellCheck reads the script YAML makes of a run value, not the text of the file, so a
// directive the two spell differently is still a suppression; one spelled the same is reported
// once.
func TestInlineSuppressionReadsTheScriptAShellGets(t *testing.T) {
	const head = "on: push\njobs:\n  test:\n    runs-on: ubuntu-24.04\n    steps:\n"
	cases := map[string]struct {
		steps string
		lines []int
	}{
		"an escaped hash":     {"      - run: \"\\x23 shellcheck disable=SC2115\\nrm -rf $DIR/*\"\n", []int{6}},
		"an escaped letter":   {"      - run: \"# shell\\x63heck disable=SC2115\\nrm -rf $DIR/*\"\n", []int{6}},
		"folded from two":     {"      - run: >\n          # shellcheck\n          disable=SC2115\n      - run: make\n", []int{6}},
		"a literal block":     {"      - run: |\n          # shellcheck disable=SC2115\n          rm -rf $DIR/*\n", []int{7}},
		"a folded line":       {"      - run: >\n          # shellcheck disable=SC2115\n", []int{7}},
		"quoted, plain":       {"      - run: \"# shellcheck disable=SC2115\"\n", []int{6}},
		"through an alias":    {"      - env:\n          S: &s \"\\x23 shellcheck disable=SC2115\"\n        run: *s\n", []int{7}},
		"the key an alias":    {"      - env:\n          K: &k run\n        *k : \"\\x23 shellcheck disable=SC2115\"\n", []int{8}},
		"not a script":        {"      - name: \"\\x23 shellcheck disable=SC2115\"\n        run: make\n", nil},
		"no directive at all": {"      - run: \"echo \\x23 shellcheck\"\n", nil},
	}

	for name, c := range cases {
		inTree(t, map[string]string{".github/workflows/ci.yml": head + c.steps})
		got, err := firstparty.CheckInlineSuppression(".github/workflows/ci.yml")
		if err != nil {
			t.Errorf("%s: %v", name, err)

			continue
		}
		var lines []int
		for _, f := range got {
			lines = append(lines, f.Line)
		}
		if !slices.Equal(lines, c.lines) {
			t.Errorf("%s: findings on lines %v, want %v (%v)", name, lines, c.lines, got)
		}
	}
}
