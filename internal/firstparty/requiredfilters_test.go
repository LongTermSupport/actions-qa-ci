package firstparty_test

import (
	"strings"
	"testing"
)

// A check is required of every pull request to a branch, so a workflow produces it only if its
// pull_request trigger starts for every one of them.
func TestARequiredCheckNeedsATriggerThatEveryPullRequestToTheBranchStarts(t *testing.T) {
	const onBranch = "version: 1\nrequiredChecks:\n  - context: test\n    branch: release/2\n"
	cases := map[string]struct {
		config, record, reason string
	}{
		"no filter":                       {"", requiredRecord("test"), ""},
		"main named":                      {"    branches: [main]\n", requiredRecord("test"), ""},
		"every branch":                    {"    branches: ['**']\n", requiredRecord("test"), ""},
		"every branch but main":           {"    branches: ['**', '!main']\n", requiredRecord("test"), "branches"},
		"a pattern that only fits master": {"    branches: ['*er']\n", requiredRecord("test"), "branches"},
		"master named":                    {"    branches: [master]\n", requiredRecord("test"), ""},
		"master named and then left out":  {"    branches: [master, '!mas*']\n", requiredRecord("test"), "branches"},
		"another branch only":             {"    branches: [develop]\n", requiredRecord("test"), "branches"},
		"main ignored":                    {"    branches-ignore: [main]\n", requiredRecord("test"), "branches-ignore"},
		"another ignored":                 {"    branches-ignore: [develop]\n", requiredRecord("test"), ""},
		"the named branch admitted":       {"    branches: ['release/*']\n", onBranch, ""},
		"the named branch left out":       {"    branches: [main]\n", onBranch, "branches"},
		"paths":                           {"    paths: ['src/**']\n", requiredRecord("test"), "paths"},
		"paths ignored":                   {"    paths-ignore: ['**.md']\n", requiredRecord("test"), "paths-ignore"},
		"only when closed":                {"    types: [closed]\n", requiredRecord("test"), "types"},
		"not on a new commit":             {"    types: [opened]\n", requiredRecord("test"), "types"},
		"opened and new commits, at once": {"    types: [opened, synchronize, labeled]\n", requiredRecord("test"), ""},
	}

	for name, c := range cases {
		got, err := checksIn(t, map[string]string{
			recordPath: c.record,
			".github/workflows/ci.yml": "on:\n  pull_request:\n" + c.config + "jobs:\n  test:\n" +
				"    runs-on: ubuntu-24.04\n    steps:\n      - run: make test\n",
		})
		switch {
		case err != nil:
			t.Errorf("%s: %v", name, err)
		case c.reason == "" && len(got) != 0:
			t.Errorf("%s: findings %v, want none", name, got)
		case c.reason != "" && (len(got) != 1 || !strings.Contains(got[0].Message, "its "+c.reason+" filter")):
			t.Errorf("%s: findings %v, want one naming its %s filter", name, got, c.reason)
		}
		// Only a branch filter judged against an unnamed default branch can be wrong about which
		// branch that is, so only its message says how to name it.
		hint := strings.HasPrefix(c.reason, "branches") && c.record != onBranch
		if len(got) == 1 && strings.Contains(got[0].Message, "`branch:`") != hint {
			t.Errorf("%s: %q; names `branch:` wrongly or not at all", name, got[0].Message)
		}
	}
}
