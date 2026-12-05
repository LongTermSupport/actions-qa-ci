package cli_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/cli"
)

// scope runs `actions-qa scope` with the given changed files on standard input.
func scope(t *testing.T, changed string, args ...string) result {
	t.Helper()

	env := envWith(t)
	env.Stdin = strings.NewReader(changed)
	var stdout, stderr bytes.Buffer
	code := cli.RunWith(env, append([]string{"scope"}, args...), &stdout, &stderr)

	return result{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

var onPush = []string{"--event", "push", "--ref", "refs/heads/main"}

func TestScopeAnswersDocsChangedOrFullWithTheTrigger(t *testing.T) {
	cases := map[string]struct {
		changed string
		args    []string
		answer  string
	}{
		"documentation alone":             {"README.md\ndocs/guide/install.md\nnotes/plan.md\n", onPush, "scope=docs\nfull-trigger=\n"},
		"no newline after the last":       {"README.md", onPush, "scope=docs\nfull-trigger=\n"},
		"a code file among them":          {"README.md\nmain.go\n", onPush, "scope=changed\nfull-trigger=\n"},
		"instruction markdown is code":    {"docs/x.md\nCLAUDE.md\n", onPush, "scope=changed\nfull-trigger=\n"},
		"a workflow judges everything":    {".github/workflows/ci.yml\n", onPush, "scope=full\nfull-trigger=judge-change\n"},
		"nothing changed runs everything": {"", onPush, "scope=full\nfull-trigger=unknown-change\n"},
		"blank lines alone are nothing":   {"\n\n", onPush, "scope=full\nfull-trigger=unknown-change\n"},
		"a tag":                           {"main.go\n", []string{"--event", "push", "--ref", "refs/tags/v1.0.0"}, "scope=full\nfull-trigger=release-tag\n"},
		"by hand":                         {"", []string{"--event", "workflow_dispatch", "--ref", "refs/heads/main"}, "scope=full\nfull-trigger=manual\n"},
	}

	for name, c := range cases {
		withRecord(t, "version: 1\n")
		got := scope(t, c.changed, c.args...)
		if got.code != cli.ExitOK || got.stdout != c.answer {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want exit 0 and %q", name, got.code, got.stdout, got.stderr, c.answer)
		}
	}
}

func TestScopeReadsTheRecordForDocsAndFullRuns(t *testing.T) {
	withRecord(t, "version: 1\ndocsOnly:\n  paths: [CLAUDE/Plan/00001-example/run.bash]\n  inputs:\n    - path: README.md\n      reason: The usage test reads the README examples, so a change to them can break the build\n"+
		"fullRun:\n  triggers: [release-pr, judge-change, scheduled]\n  releaseBranches: [chore/release]\n  judgePaths: [ruff.toml]\n")

	for _, c := range []struct {
		changed string
		args    []string
		answer  string
	}{
		{"README.md\n", onPush, "scope=changed\nfull-trigger=\n"},
		{"CLAUDE/Plan/00001-example/run.bash\nnotes/x.md\n", onPush, "scope=docs\nfull-trigger=\n"},
		{"ruff.toml\n", onPush, "scope=full\nfull-trigger=judge-change\n"},
		{"VERSION\n", []string{"--event", "pull_request", "--ref", "refs/pull/1/merge", "--head-ref", "chore/release"}, "scope=full\nfull-trigger=release-pr\n"},
		{"main.go\n", []string{"--event", "push", "--ref", "refs/tags/v1.0.0"}, "scope=changed\nfull-trigger=\n"},
	} {
		if got := scope(t, c.changed, c.args...); got.code != cli.ExitOK || got.stdout != c.answer {
			t.Errorf("%q %v: exit %d, stdout %q, stderr %q; want %q", c.changed, c.args, got.code, got.stdout, got.stderr, c.answer)
		}
	}
}

func TestScopeReadsAReleaseTitleAndAReleaseBranchPush(t *testing.T) {
	withRecord(t, "version: 1\nfullRun:\n  triggers: [release-pr, release-branch, judge-change, scheduled]\n  releaseBranches: [chore/release]\n")

	for _, c := range []struct {
		args   []string
		answer string
	}{
		{[]string{"--event", "pull_request", "--ref", "refs/pull/1/merge", "--head-ref", "feature/x", "--title", "Release 1.4.0"}, "scope=full\nfull-trigger=release-pr\n"},
		{[]string{"--event", "pull_request", "--ref", "refs/pull/1/merge", "--head-ref", "feature/x", "--title", "Fix the release notes"}, "scope=changed\nfull-trigger=\n"},
		{[]string{"--event", "push", "--ref", "refs/heads/chore/release"}, "scope=full\nfull-trigger=release-branch\n"},
		{[]string{"--event", "push", "--ref", "refs/heads/feature/x"}, "scope=changed\nfull-trigger=\n"},
	} {
		if got := scope(t, "main.go\n", c.args...); got.code != cli.ExitOK || got.stdout != c.answer {
			t.Errorf("%v: exit %d, stdout %q, stderr %q; want %q", c.args, got.code, got.stdout, got.stderr, c.answer)
		}
	}
}

func TestScopeWithNoRecordUsesTheDefaults(t *testing.T) {
	t.Chdir(t.TempDir())
	if got := scope(t, "README.md\n", onPush...); got.code != cli.ExitOK || got.stdout != "scope=docs\nfull-trigger=\n" {
		t.Errorf("exit %d, stdout %q, stderr %q; want scope=docs", got.code, got.stdout, got.stderr)
	}
}

func TestScopeRefusesAnInvalidRecordAndBadArguments(t *testing.T) {
	withRecord(t, "version: 1\nfullRun:\n  triggers: [manual]\n")
	if got := scope(t, "README.md\n", onPush...); got.code != cli.ExitUsage || got.stdout != "" || !strings.Contains(got.stderr, "not valid") {
		t.Errorf("an invalid record: exit %d, stdout %q, stderr %q; want exit %d and no answer", got.code, got.stdout, got.stderr, cli.ExitUsage)
	}

	withRecord(t, "version: 1\n")
	for name, args := range map[string][]string{
		"no event":             {"--ref", "refs/heads/main"},
		"a stray argument":     {"--event", "push", "README.md"},
		"a flag with no value": {"--event"},
		"a flag twice":         {"--event", "push", "--event", "schedule"},
	} {
		if got := scope(t, "README.md\n", args...); got.code != cli.ExitUsage || got.stdout != "" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want exit %d and no answer", name, got.code, got.stdout, got.stderr, cli.ExitUsage)
		}
	}
}
