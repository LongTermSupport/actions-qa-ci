package firstparty_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
)

// With no job skipping anything, a context that parts the two runs' groups is reported where a run
// can be cancelled; an expression that only reads it leaves one group, which is right.
func TestEventConcurrencyKeyWhereAContextPartsTheTwoRuns(t *testing.T) {
	const both = "on: [push, pull_request]\n"
	const jobs = "jobs:\n  test:\n    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n"
	for group, want := range map[string]int{
		"qa-${{ github.workflow_ref }}":                                   1,
		"qa-${{ github.workflow_sha }}":                                   1,
		"qa-${{ github.event.action }}":                                   1,
		"qa-${{ github.event.compare }}":                                  1,
		"qa-${{ github.event.pusher.name }}":                              1,
		"qa-${{ github.event.action == 'closed' && 'teardown' || 'ci' }}": 0,
		"qa-${{ github.event.pusher.name || github.actor }}":              0,
	} {
		text := both + "concurrency:\n  group: " + group + "\n  cancel-in-progress: true\n" + jobs
		got := runRule(t, firstparty.CheckEventConcurrencyKey, map[string]string{workflow: text})
		if len(got) != want {
			t.Errorf("%s: findings %v, want %d", group, got, want)
		}
	}
}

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

	const steps = "    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n"
	needing := func(needs, condition string) string {
		return "  after:\n    needs: " + needs + "\n    if: " + condition + "\n    concurrency: production\n" + steps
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

		// A job that needs a skipped job is skipped with it, unless its condition runs it anyway.
		"needs the guarded job":         {both + gated + needing("[scope]", "github.actor != 'x'"), 0},
		"needs it through another":      {both + gated + needing("middle", "github.actor != 'x'") + "  middle:\n    needs: scope\n" + steps, 0},
		"needs it and always runs":      {both + gated + needing("scope", "always()"), 1},
		"needs it, runs unless stopped": {both + gated + needing("scope", "${{ !cancelled() }}"), 1},
		"needs it, runs on failure":     {both + gated + needing("scope", "failure() || github.actor == 'x'"), 1},
		"needs an unguarded job":        {both + gated + needing("free", "github.actor != 'x'") + "  free:\n" + steps, 1},

		// A condition that rules out one of the two runs, and beside each one that does not.
		"not a pull request":           {both + gated + other("github.event_name != 'pull_request'", "production"), 0},
		"not a pull request, or a bot": {both + gated + other("github.event_name != 'pull_request' || github.actor == 'x'", "production"), 1},
		"a tag":                        {both + gated + other("startsWith(github.ref, 'refs/tags/')", "production"), 0},
		"a branch by prefix":           {both + gated + other("startsWith(github.ref, 'refs/heads/')", "production"), 1},
		"dispatched":                   {both + gated + other("github.event_name == 'workflow_dispatch'", "production"), 0},
		"dispatched or anyone":         {both + gated + other("github.event_name == 'workflow_dispatch' || github.actor == 'x'", "production"), 1},
		"main or master":               {both + gated + other("github.ref == 'refs/heads/main' || github.ref == 'refs/heads/master'", "production"), 0},
		"main or a release branch":     {both + gated + other("github.ref == 'refs/heads/main' || github.ref_name == 'release'", "production"), 1},

		// A context the two runs do not share keeps the groups apart.
		"the workflow's ref": {both + group("qa-${{ github.workflow_ref }}", "false") + gated, 0},
		"the event's action": {both + group("qa-${{ github.event.action }}", "false") + gated, 0},
		"the workflow's sha": {both + group("qa-${{ github.workflow_sha }}", "false") + gated, 0},
		"the compare link":   {both + group("qa-${{ github.event.compare }}", "false") + gated, 0},
		"who pushed":         {both + group("qa-${{ github.event.pusher.name }}", "false") + gated, 0},
		// Such a context parts the groups only where its own value is written into them.
		"chosen by the event's action": {both + group("qa-${{ github.event.action == 'closed' && 'teardown' || 'ci' }}", "false") + gated, 1},
		"the pusher or else the actor": {both + group("qa-${{ github.event.pusher.name || github.actor }}", "false") + gated, 1},

		// A job that runs for one of the two keeps its report where its group is shared with a job
		// that runs for the other.
		"a push-only job in the guarded job's group": {both + gated + "    concurrency: production\n" + other("github.event_name != 'pull_request'", "production"), 1},
		"a push-only job in its own group":           {both + gated + "    concurrency: production\n" + other("github.event_name != 'pull_request'", "elsewhere"), 0},
		"a push-only job and a dependent one":        {both + gated + needing("scope", "github.actor != 'x'") + other("github.event_name != 'pull_request'", "production"), 2},

		// The two ways of writing the branch that give one value are one group.
		"a push-only job spelling the branch the other way": {both + gated + "    concurrency: qa-${{ github.head_ref || github.ref_name }}\n" + other("github.event_name != 'pull_request'", "qa-${{ github.event.pull_request.head.ref || github.ref_name }}"), 1},
		"a push-only job in a group of another name":        {both + gated + "    concurrency: qa-${{ github.head_ref || github.ref_name }}\n" + other("github.event_name != 'pull_request'", "docs-${{ github.event.pull_request.head.ref || github.ref_name }}"), 0},

		"the commit before":   {both + group("qa-${{ github.event.before }}", "false") + gated, 1},
		"the workflow's name": {both + group("qa-${{ github.workflow }}", "false") + gated, 1},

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
