package cli_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/catalogue"
	"github.com/LongTermSupport/actions-qa-ci/internal/record"
)

func TestABuildWithNoReleaseVersionDoesNotCallAVersionPinExceptionStale(t *testing.T) {
	pinned := "version: 1.2.3\nexceptions:\n  - id: actionsqaci.templateDrift\n    path: " + record.Path + "\n" +
		"    hazard: \"The record is pinned to a release that the runner image cannot install yet\"\n" +
		"    scope: \"Only the record of this repository, until the runner image moves in March\"\n" +
		"    decision: \"Agreed by the maintainers in issue 12 of this repository\"\n"
	pinned = strings.Replace(pinned, "actionsqaci.templateDrift", "actionsqaci.versionPin", 1)

	for running, stale := range map[string]bool{"": false, "1.2.3": true} {
		repository(t, map[string]string{record.Path: pinned})
		var run laneRun
		env := checkEnv(t, run.lane("versionPin", func(p string) bool { return p == record.Path }, findsNothing))
		reg, err := catalogue.Registry()
		if err != nil {
			t.Fatal(err)
		}
		env.Registry = reg
		env.Version = running

		got := runWith(t, env, "check")
		if said := strings.Contains(got.stdout, "actionsqaci.staleException"); said != stale {
			t.Errorf("running %q: stale %v, want %v; stdout: %s stderr: %s", running, said, stale, got.stdout, got.stderr)
		}
	}
}
