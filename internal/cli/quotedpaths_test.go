package cli_test

import (
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/cli"
)

// git diff --name-only writes a name with an unusual byte in double quotes, escaped as in C. The
// gate judges the name, not its spelling.
func TestScopeReadsTheNamesGitQuotes(t *testing.T) {
	withRecord(t, "version: 1\nfullRun:\n  triggers: [judge-change, scheduled]\n  judgePaths: ['ci/**']\n")

	for name, c := range map[string]struct{ changed, answer string }{
		"a judge path outside ASCII":  {"\"ci/caf\\303\\251.sh\"\n", "scope=full\nfull-trigger=judge-change\n"},
		"a judge path with a quote":   {"\"ci/a\\\"b.sh\"\n", "scope=full\nfull-trigger=judge-change\n"},
		"documentation":               {"\"docs/caf\\303\\251.md\"\n", "scope=docs\nfull-trigger=\n"},
		"a quote inside a plain name": {"ci/a\"b.sh\n", "scope=full\nfull-trigger=judge-change\n"},
	} {
		if got := scope(t, c.changed, onPush...); got.code != cli.ExitOK || got.stdout != c.answer {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want %q", name, got.code, got.stdout, got.stderr, c.answer)
		}
	}
}

// A line that opens a quote and is not a quoted name is no name git wrote, so the change is not
// known and no scope is stated.
func TestScopeRefusesAQuotedNameItCannotRead(t *testing.T) {
	withRecord(t, "version: 1\n")

	for _, changed := range []string{"\"ci/a.sh\n", "\"ci/\\q.sh\"\n", "\"a\" \"b\"\n"} {
		if got := scope(t, changed, onPush...); got.code == cli.ExitOK || got.stdout != "" {
			t.Errorf("%q: exit %d, stdout %q; want an error and no scope", changed, got.code, got.stdout)
		}
	}
}
