package firstparty_test

import (
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
)

// A negated group is not the comparison inside it: !(scope != 'docs') runs for documentation only.
func TestDocsOnlyPushReadsANegatedGroup(t *testing.T) {
	const out = "needs.scope.outputs.scope"
	cases := map[string]struct {
		condition string
		findings  int
	}{
		"not equal to docs":                  {out + " != 'docs'", 0},
		"a negated equality with docs":       {"!(" + out + " == 'docs')", 0},
		"a negated double-quoted equality":   {"!(" + out + ` == "docs")`, 0},
		"a negated inequality with full":     {"!(" + out + " != 'full')", 0},
		"a negated inequality with changed":  {"!(" + out + " != 'changed')", 0},
		"a negation that is not of the gate": {"!(github.event_name == 'x') && " + out + " != 'docs'", 0},
		"a negated inequality with docs":     {"!(" + out + " != 'docs')", 1},
		"a negated equality with full":       {"!(" + out + " == 'full')", 1},
		"a doubly grouped negation":          {"!((" + out + " != 'docs'))", 1},
		// Not evaluated: any other negation around the gate's answer is not taken as a skip.
		"a double negation":             {"!(!(" + out + " != 'docs'))", 1},
		"a negated conjunction":         {"!(github.event_name == 'x' && " + out + " == 'docs')", 1},
		"a negation around a full test": {"!(github.event_name == 'x' && " + out + " != 'docs')", 1},
	}

	for name, c := range cases {
		text := "on: push\njobs:\n  scope:\n    runs-on: ubuntu-24.04\n    outputs:\n      scope: ${{ steps.s.outputs.scope }}\n" +
			"    steps:\n      - id: s\n        run: actions-qa scope\n  test:\n    needs: scope\n" +
			"    if: ${{ !cancelled() && " + c.condition + " }}\n    runs-on: ubuntu-24.04\n    steps:\n      - run: make test\n"
		got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: text})
		if len(got) != c.findings {
			t.Errorf("%s: findings %v, want %d", name, got, c.findings)
		}
	}
}
