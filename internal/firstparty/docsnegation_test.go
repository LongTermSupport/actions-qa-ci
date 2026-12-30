package firstparty_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
)

// scopedRun reads the same conditions: a job whose if: is not the comparison it holds reads no scope.
func TestScopedRunReadsANegatedGroup(t *testing.T) {
	unread := strings.Replace(greenScoped, "      - env:\n          SCOPE: ${{ needs.scope.outputs.scope }}\n        run: make test SCOPE=\"$SCOPE\"\n", "      - run: make test\n", 1)
	for condition, findings := range map[string]int{
		"needs.scope.outputs.scope == 'full'":     0,
		"!!(needs.scope.outputs.scope != 'full')": 1,
	} {
		text := unread + "  release:\n    needs: scope\n    if: ${{ " + condition + " }}\n    runs-on: ubuntu-latest\n    steps:\n      - run: make release\n"
		got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: text})
		if len(got) != findings {
			t.Errorf("%s: findings %v, want %d", condition, got, findings)
		}
	}
}

// A negated group is not the comparison inside it: !(scope != 'docs') runs for documentation only.
func TestDocsOnlyPushReadsANegatedGroup(t *testing.T) {
	const out = "needs.scope.outputs.scope"
	cases := map[string]struct {
		condition string
		reported  bool
	}{
		"not equal to docs":                  {out + " != 'docs'", false},
		"a negated equality with docs":       {"!(" + out + " == 'docs')", false},
		"a negated double-quoted equality":   {"!(" + out + ` == "docs")`, false},
		"a negated inequality with full":     {"!(" + out + " != 'full')", false},
		"a negated inequality with changed":  {"!(" + out + " != 'changed')", false},
		"a negation that is not of the gate": {"!(github.event_name == 'x') && " + out + " != 'docs'", false},
		"a negated inequality with docs":     {"!(" + out + " != 'docs')", true},
		"a negated equality with full":       {"!(" + out + " == 'full')", true},
		"a doubly grouped negation":          {"!((" + out + " != 'docs'))", true},
		// Not evaluated: any other negation around the gate's answer is not taken as a skip.
		"a double negation":             {"!(!(" + out + " != 'docs'))", true},
		"a negated conjunction":         {"!(github.event_name == 'x' && " + out + " == 'docs')", true},
		"a negation around a full test": {"!(github.event_name == 'x' && " + out + " != 'docs')", true},
		"a rewrite behind another not":  {"!!(" + out + " != 'full')", true},
		"a negation compared":           {"!(" + out + " != 'full') == false", true},
		"a grouped negation compared":   {"(!(" + out + " != 'full')) == false", true},
		"a comparison before it":        {"false == !(" + out + " != 'full')", true},
		"a skipping group compared":     {"(" + out + " != 'docs') == false", true},
		"a negation beside another":     {"(!(" + out + " != 'full') && github.event_name != 'x')", false},
		"a function compared":           {"contains(github.ref, 'x') == false && " + out + " != 'docs'", false},
	}

	for name, c := range cases {
		text := "on: push\njobs:\n  scope:\n    runs-on: ubuntu-24.04\n    outputs:\n      scope: ${{ steps.s.outputs.scope }}\n" +
			"    steps:\n      - id: s\n        run: actions-qa scope\n  test:\n    needs: scope\n" +
			"    if: ${{ !cancelled() && " + c.condition + " }}\n    runs-on: ubuntu-24.04\n    steps:\n      - run: make test\n"
		got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: text})
		if (len(got) > 0) != c.reported {
			t.Errorf("%s: findings %v, want reported = %v", name, got, c.reported)
		}
	}
}
