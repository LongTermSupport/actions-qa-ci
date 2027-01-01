package firstparty_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
)

// Where a job skips a push off the default branch, that push run does not do the check, and in a
// group it shares with the pull request it can cancel or displace the run that does. The one fix
// given is to list only the default branch under push.
func TestEventConcurrencyKeyWhereAPushOffTheDefaultBranchIsSkipped(t *testing.T) {
	const both = "on: [push, pull_request]\n"
	const mainOnly = "on:\n  push:\n    branches: [main]\n  pull_request:\n"
	group := func(value, cancel string) string {
		return "concurrency:\n  group: " + value + "\n  cancel-in-progress: " + cancel + "\n"
	}
	shared := group("qa-${{ github.head_ref || github.ref_name }}", "true")
	job := func(condition string) string {
		return "jobs:\n  scope:\n    if: " + condition + "\n    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n"
	}
	const toDefault = "${{ github.event_name != 'push' || github.ref_name == github.event.repository.default_branch }}"
	gated := job(toDefault)
	other := func(condition, concurrency string) string {
		return "  other:\n    if: " + condition + "\n    concurrency: " + concurrency + "\n    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n"
	}

	cases := map[string]struct {
		text     string
		findings int
	}{
		// The shape of a shipped template: keys that differ, every branch pushed, the gate skipped.
		"separate keys":          {both + group("qa-${{ github.head_ref || github.ref }}", "true") + gated, 1},
		"one key":                {both + shared + gated, 1},
		"cancel by the event":    {both + group("qa-${{ github.head_ref || github.ref_name }}", "${{ github.event_name == 'pull_request' }}") + gated, 1},
		"nothing cancels":        {both + group("qa-${{ github.head_ref || github.ref_name }}", "false") + gated, 1},
		"a group alone":          {both + "concurrency: qa-${{ github.workflow }}\n" + gated, 1},
		"pull_request or main":   {both + shared + job("github.event_name == 'pull_request' || github.ref == 'refs/heads/main'"), 1},
		"the arms the other way": {both + shared + job("github.ref_name == 'master' || github.event_name != 'push'"), 1},

		"separate keys, nothing cancels": {both + group("qa-${{ github.head_ref || github.ref }}", "false") + gated, 0},
		"no concurrency":                 {both + gated, 0},
		"push of the default alone":      {mainOnly + shared + gated, 0},
		"a job for the default branch":   {both + shared + job("github.ref == 'refs/heads/main'"), 0},
		"a job for pushes to it":         {both + shared + job("github.event_name == 'push' && github.ref == 'refs/heads/main'"), 0},
		"any branch or a pull request":   {both + shared + job("github.event_name != 'push' || github.ref_name != 'wip'"), 0},

		// A job's group is judged only where the job can run for both a pull request and a push
		// off the default branch.
		"a job for both beside the gate":      {both + gated + other("github.actor != 'x'", "production"), 1},
		"a default-branch job's group":        {both + gated + other("github.ref == 'refs/heads/main'", "production"), 0},
		"a default-branch job, narrowed more": {both + gated + other("github.ref_name == 'main' && github.actor != 'x'", "production"), 0},
		"the guarded job's own group":         {both + gated + "    concurrency: production\n", 0},

		// Only main and master are taken to be the default branch.
		"another default branch": {"on:\n  push:\n    branches: [develop]\n  pull_request:\n" + shared + gated, 1},
	}

	for name, c := range cases {
		got := runRule(t, firstparty.CheckEventConcurrencyKey, map[string]string{workflow: c.text})
		if len(got) != c.findings {
			t.Errorf("%s: findings %v, want %d", name, got, c.findings)

			continue
		}
		if c.findings == 0 {
			continue
		}
		message := got[0].Message
		if !strings.Contains(message, "only main and master are taken to be the default branch") {
			t.Errorf("%s: finding %+v does not say which branches are taken as default", name, got[0])
		}
		if got[0].ID != firstparty.EventConcurrencyKey || !strings.Contains(message, "list only the default branch under push: branches") || strings.Contains(message, "github.head_ref || github.ref_name, which") {
			t.Errorf("%s: finding %+v does not give the one fix", name, got[0])
		}
	}
}
