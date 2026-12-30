package cli_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/catalogue"
	"github.com/LongTermSupport/actions-qa-ci/internal/record"
)

func TestTheRuleCommandSaysWhenItCouldNotCompareThePinnedVersion(t *testing.T) {
	cases := map[string]struct {
		pinned, running string
		said            bool
	}{
		"a full version, no release version": {"1.2.3", "", true},
		"a full version, compared":           {"1.2.3", "1.2.3", false},
		"a whole number":                     {"1", "", false},
	}

	for name, c := range cases {
		repository(t, map[string]string{record.Path: "version: " + c.pinned + "\n"})
		reg, err := catalogue.Registry()
		if err != nil {
			t.Fatal(err)
		}
		env := checkEnv(t)
		env.Registry = reg
		env.Version = c.running

		got := runWith(t, env, "rule", "actionsqaci.versionPin", record.Path)
		if said := strings.Contains(got.stderr, "was not compared"); said != c.said {
			t.Errorf("%s: said %v, want %v; stderr: %s", name, said, c.said, got.stderr)
		}
	}
}
