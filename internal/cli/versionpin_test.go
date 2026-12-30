package cli_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/record"
)

func TestCheckSaysWhenItCouldNotCompareThePinnedVersion(t *testing.T) {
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
		var run laneRun
		env := checkEnv(t, run.lane("versionPin", func(p string) bool { return p == record.Path }, findsNothing))
		env.Version = c.running

		for _, args := range [][]string{{"check"}, {"check", record.Path}} {
			got := runWith(t, env, args...)
			if said := strings.Contains(got.stderr, "was not compared"); said != c.said {
				t.Errorf("%s, %v: said %v, want %v; stderr: %s", name, args, said, c.said, got.stderr)
			}
		}
	}
}
