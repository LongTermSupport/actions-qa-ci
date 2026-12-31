package firstparty_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
)

func TestEventConcurrencyKeyRequiresOneGroupForAPushAndAPullRequestOfABranch(t *testing.T) {
	const both = "on: [push, pull_request]\n"
	group := func(value, cancel string) string {
		return "concurrency:\n  group: " + value + "\n  cancel-in-progress: " + cancel + "\n"
	}
	byRef := group("ci-${{ github.head_ref || github.ref }}", "true")
	byBranch := group("ci-${{ github.head_ref || github.ref_name }}", "true")
	const masterPush = "on:\n  push:\n    branches: [master, 'release/**']\n  pull_request:\n"
	const mainPush = "on:\n  push:\n    branches: [main, 'release/**']\n  pull_request:\n"
	const perRunJob = "jobs:\n  a:\n    concurrency:\n      group: x-${{ github.sha }}\n      cancel-in-progress: true\n    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n"
	shapeJob := "jobs:\n  a:\n    concurrency:\n      group: " + prGroup + "\n      cancel-in-progress: " + prCancel + "\n    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n"

	cases := map[string]struct {
		text     string
		findings int
	}{
		"main, the accepted shape on a job under a top one":   {mainPush + byBranch + shapeJob, 0},
		"master, the accepted shape at the top":               {masterPush + group(prGroup, prCancel) + oneJob, 0},
		"master, the accepted shape on a job under a top one": {masterPush + byBranch + shapeJob, 0},
		"head_ref or ref":                             {both + byRef + oneJob, 1},
		"the sha, no push to main":                    {"on:\n  push:\n    branches: ['feature/**']\n  pull_request:\n" + group("ci-${{ github.sha }}", "true") + oneJob, 1},
		"the run id, likewise":                        {"on:\n  push:\n    branches: ['feature/**']\n  pull_request:\n" + group("ci-${{ github.head_ref || github.run_id }}", "true") + oneJob, 1},
		"the run number, likewise":                    {"on:\n  push:\n    branches: ['feature/**']\n  pull_request:\n" + group("ci-${{ github.run_number }}", "true") + oneJob, 1},
		"the pushed commit, judged":                   {both + group("ci-${{ github.event.head_commit.id }}", "true") + oneJob, 0},
		"the commit, no push main":                    {"on:\n  push:\n    branches: ['feature/**']\n  pull_request:\n" + group("ci-${{ github.event.head_commit.id }}", "true") + oneJob, 1},
		"run id after the branch":                     {"on:\n  push:\n    branches: ['feature/**']\n  pull_request:\n" + group("ci-${{ github.head_ref || github.ref_name || github.run_id }}", "true") + oneJob, 0},
		"sha after the branch":                        {"on:\n  push:\n    branches: ['feature/**']\n  pull_request:\n" + group("ci-${{ github.event.pull_request.head.ref || github.ref_name || github.sha }}", "true") + oneJob, 0},
		"two after the branch":                        {"on:\n  push:\n    branches: ['feature/**']\n  pull_request:\n" + group("ci-${{ github.head_ref || github.ref_name || github.sha || github.run_id }}", "true") + oneJob, 0},
		"sha beside the branch":                       {"on:\n  push:\n    branches: ['feature/**']\n  pull_request:\n" + group("ci-${{ github.head_ref || github.ref_name }}-${{ github.sha }}", "true") + oneJob, 1},
		"ref alone":                                   {both + group("ci-${{ github.ref }}", "true") + oneJob, 1},
		"ref_name alone":                              {both + group("ci-${{ github.ref_name }}", "true") + oneJob, 1},
		"head_ref alone":                              {both + group("ci-${{ github.head_ref }}", "true") + oneJob, 1},
		"the event name":                              {both + group("ci-${{ github.event_name }}-${{ github.head_ref || github.ref_name }}", "true") + oneJob, 1},
		"the pull request number":                     {both + group("ci-${{ github.event.pull_request.number || github.ref_name }}", "true") + oneJob, 1},
		"cancel by expression":                        {both + group("ci-${{ github.ref }}", "${{ github.event_name == 'pull_request' }}") + oneJob, 1},
		"head_ref or ref_name":                        {both + group("ci-${{ github.head_ref || github.ref_name }}", "true") + oneJob, 0},
		"spaced":                                      {both + group("ci-${{github.head_ref||github.ref_name}}", "true") + oneJob, 0},
		"the head ref of the event":                   {both + group("ci-${{ github.event.pull_request.head.ref || github.ref_name }}", "true") + oneJob, 0},
		"one group for all":                           {both + group("ci-${{ github.workflow }}", "true") + oneJob, 0},
		"cancel false":                                {both + group("ci-${{ github.ref }}", "false") + oneJob, 0},
		"cancel not stated":                           {both + "concurrency: ci-${{ github.ref }}\n" + oneJob, 0},
		"per run is another rule's":                   {both + group(prGroup, prCancel) + oneJob, 0},
		"push of main alone":                          {"on:\n  push:\n    branches: [main]\n  pull_request:\n" + byRef + oneJob, 0},
		"push of tags alone":                          {"on:\n  push:\n    tags: ['v*']\n  pull_request:\n" + byRef + oneJob, 0},
		"push of other branches":                      {"on:\n  push:\n    branches: [main, 'feature/%%']\n  pull_request:\n" + byRef + oneJob, 1},
		"push ignoring some":                          {"on:\n  push:\n    branches-ignore: [main]\n  pull_request:\n" + byRef + oneJob, 1},
		"no pull request":                             {"on: push\n" + byRef + oneJob, 0},
		"no push":                                     {"on: pull_request\n" + byRef + oneJob, 0},
		"push of main and master":                     {"on:\n  push:\n    branches: [main, master]\n  pull_request:\n" + byRef + oneJob, 0},
		"per run, main ignored":                       {"on:\n  push:\n    branches-ignore: [main]\n  pull_request:\n" + group("ci-${{ github.head_ref || github.run_id }}", "true") + oneJob, 1},
		"cancel False":                                {both + group("ci-${{ github.ref }}", "False") + oneJob, 0},
		"contexts in capitals":                        {both + group("ci-${{ GitHub.Ref }}", "true") + oneJob, 1},
		"a push-only job's group":                     {both + "jobs:\n  a:\n    if: github.event_name == 'push'\n    concurrency:\n      group: d-${{ github.ref }}\n      cancel-in-progress: true\n    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n", 0},
		"a job for either event":                      {both + "jobs:\n  a:\n    if: github.event_name == 'push' || github.actor != 'x'\n    concurrency:\n      group: d-${{ github.ref }}\n      cancel-in-progress: true\n    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n", 1},
		"a negated job condition":                     {both + "jobs:\n  a:\n    if: ${{ !(github.event_name == 'push' && github.ref == 'refs/heads/main') }}\n    concurrency:\n      group: d-${{ github.ref }}\n      cancel-in-progress: true\n    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n", 1},
		"a job's group":                               {both + "jobs:\n  a:\n    concurrency:\n      group: a-${{ github.ref }}\n      cancel-in-progress: true\n    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n", 1},
		"master, a per-run job group under a top one": {masterPush + byBranch + perRunJob, 1},
		"master, a per-run job group alone":           {masterPush + perRunJob, 0},
		"master, a per-run top group":                 {masterPush + group("ci-${{ github.sha }}", "true") + oneJob, 0},
		"main, a per-run job group under a top one":   {mainPush + byBranch + perRunJob, 1},
		"main, a per-run job group alone":             {mainPush + perRunJob, 0},
		"main, a per-run top group":                   {mainPush + group("ci-${{ github.sha }}", "true") + oneJob, 0},
	}

	for name, c := range cases {
		got := runRule(t, firstparty.CheckEventConcurrencyKey, map[string]string{workflow: c.text})
		if len(got) != c.findings {
			t.Errorf("%s: findings %v, want %d", name, got, c.findings)

			continue
		}
		if c.findings > 0 && (got[0].ID != firstparty.EventConcurrencyKey || !strings.Contains(got[0].Message, "github.head_ref || github.ref_name")) {
			t.Errorf("%s: finding %+v does not name the rule and give the fix", name, got[0])
		}
	}
}
