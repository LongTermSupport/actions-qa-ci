package firstparty_test

import (
	"strings"
	"testing"
)

// A required check is reported on every pull request only by a workflow that starts for every
// one, so a job behind a filter does not stand for it.
func TestARequiredCheckOfAFilteredPullRequestWorkflowIsNotProduced(t *testing.T) {
	const steps = "jobs:\n  test:\n    runs-on: ubuntu-24.04-arm\n    steps:\n      - run: make\n"
	const call = "jobs:\n  test:\n    uses: ./.github/workflows/called.yml\n"

	cases := map[string]struct {
		filter, jobs, context, reason string
	}{
		"no filter":           {"", steps, "test", ""},
		"main admitted":       {"    branches: [main]\n", steps, "test", ""},
		"another branch only": {"    branches: [develop]\n", steps, "test", "branches"},
		"main ignored":        {"    branches-ignore: [main]\n", steps, "test", "branches-ignore"},
		"paths":               {"    paths: ['src/**']\n", steps, "test", "paths"},
		"not on a new commit": {"    types: [opened]\n", steps, "test", "types"},
		"a call":              {"", call, "test / inner", ""},
		"a filtered call":     {"    paths-ignore: ['docs/**']\n", call, "test / inner", "paths-ignore"},
	}

	for name, c := range cases {
		got := armProtection(t, "on:\n  pull_request:\n"+c.filter+c.jobs, c.context)
		switch {
		case c.reason == "" && len(got) != 0:
			t.Errorf("%s: findings %v, want none", name, got)
		case c.reason != "" && (len(got) != 1 || !strings.Contains(got[0].Message, "its "+c.reason+" filter")):
			t.Errorf("%s: findings %v, want one naming its %s filter", name, got, c.reason)
		}
	}
}
