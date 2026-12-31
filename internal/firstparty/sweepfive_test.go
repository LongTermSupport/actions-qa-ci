package firstparty_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
)

// GitHub reads a context name without regard to case, and takes a property written as an index.
func TestSweepAnEventConditionInAnotherSpelling(t *testing.T) {
	for _, condition := range []string{
		"GitHub.Event_Name == 'push'",
		"github.REF == 'refs/heads/main'",
		"github['event_name'] == 'push'",
	} {
		text := strings.Replace(greenScoped, "        run: make test SCOPE=\"$SCOPE\"\n", "        run: make test SCOPE=\"$SCOPE\"\n      - if: "+condition+"\n        run: make everything\n", 1)
		if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: text}); len(got) != 1 {
			t.Errorf("%s: findings %v, want 1", condition, got)
		}
	}
}
