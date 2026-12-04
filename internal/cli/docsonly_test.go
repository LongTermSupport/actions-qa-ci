package cli_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/cli"
)

// docsOnly runs `actions-qa docs-only` with the given changed files on standard input.
func docsOnly(t *testing.T, changed string, args ...string) result {
	t.Helper()

	env := envWith(t)
	env.Stdin = strings.NewReader(changed)
	var stdout, stderr bytes.Buffer
	code := cli.RunWith(env, append([]string{"docs-only"}, args...), &stdout, &stderr)

	return result{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

func TestDocsOnlyAnswersWhetherEveryChangedFileIsDocumentation(t *testing.T) {
	cases := map[string]struct {
		changed string
		answer  string
	}{
		"documentation alone":              {"README.md\ndocs/guide/install.md\nnotes/plan.md\n", "docs-only=true\n"},
		"no newline after the last":        {"README.md", "docs-only=true\n"},
		"a code file among them":           {"README.md\nmain.go\n", "docs-only=false\n"},
		"instruction markdown is not docs": {"docs/x.md\nCLAUDE.md\n", "docs-only=false\n"},
		"a workflow is not docs":           {".github/workflows/ci.yml\n", "docs-only=false\n"},
		"nothing changed runs everything":  {"", "docs-only=false\n"},
		"blank lines alone are nothing":    {"\n\n", "docs-only=false\n"},
	}

	for name, c := range cases {
		withRecord(t, "version: 1\n")
		got := docsOnly(t, c.changed)
		if got.code != cli.ExitOK || got.stdout != c.answer {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want exit 0 and %q", name, got.code, got.stdout, got.stderr, c.answer)
		}
	}
}

func TestDocsOnlyReadsTheRecordForInputsAndPaths(t *testing.T) {
	withRecord(t, "version: 1\ndocsOnly:\n  paths: [CLAUDE/Plan/00001-example/run.bash]\n  inputs:\n    - path: README.md\n      reason: The usage test reads the README examples, so a change to them can break the build\n")

	if got := docsOnly(t, "README.md\n"); got.stdout != "docs-only=false\n" {
		t.Errorf("a docs file the record names an input: stdout %q, stderr %q; want docs-only=false", got.stdout, got.stderr)
	}
	if got := docsOnly(t, "CLAUDE/Plan/00001-example/run.bash\nnotes/x.md\n"); got.stdout != "docs-only=true\n" {
		t.Errorf("a file the record adds to docsOnly.paths: stdout %q, stderr %q; want docs-only=true", got.stdout, got.stderr)
	}
}

func TestDocsOnlyWithNoRecordUsesTheDefaults(t *testing.T) {
	t.Chdir(t.TempDir())
	if got := docsOnly(t, "README.md\n"); got.code != cli.ExitOK || got.stdout != "docs-only=true\n" {
		t.Errorf("exit %d, stdout %q, stderr %q; want docs-only=true", got.code, got.stdout, got.stderr)
	}
}

func TestDocsOnlyRefusesAnInvalidRecordAndArguments(t *testing.T) {
	withRecord(t, "version: 1\ndocsOnly:\n  events: []\n")
	if got := docsOnly(t, "README.md\n"); got.code != cli.ExitUsage || got.stdout != "" || !strings.Contains(got.stderr, "not valid") {
		t.Errorf("an invalid record: exit %d, stdout %q, stderr %q; want exit %d and no answer", got.code, got.stdout, got.stderr, cli.ExitUsage)
	}

	withRecord(t, "version: 1\n")
	if got := docsOnly(t, "README.md\n", "README.md"); got.code != cli.ExitUsage || got.stdout != "" {
		t.Errorf("an argument: exit %d, stdout %q, stderr %q; want exit %d and no answer", got.code, got.stdout, got.stderr, cli.ExitUsage)
	}
}
