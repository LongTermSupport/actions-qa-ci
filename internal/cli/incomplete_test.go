package cli_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/check"
	"github.com/LongTermSupport/actions-qa-ci/internal/cli"
	"github.com/LongTermSupport/actions-qa-ci/internal/finding"
)

// A lane that fails does not take the other lanes' findings with it. The run keeps the exit code
// of the failure, and says that what it printed is not all there is.
func TestAFailedLaneLeavesTheOtherLanesFindingsMarkedIncomplete(t *testing.T) {
	fault := func(string) ([]finding.Finding, error) { return nil, errors.New("the tool fell over") }
	noVerdict := func(path string) ([]finding.Finding, error) {
		return nil, &check.NoVerdictError{Lane: "broken", Path: path, Reason: "it did not finish"}
	}

	for name, c := range map[string]struct {
		broken func(string) ([]finding.Finding, error)
		code   int
	}{
		"a fault":    {fault, cli.ExitToolchainFault},
		"no verdict": {noVerdict, cli.ExitNoVerdict},
	} {
		repository(t, map[string]string{workflowPath: "on: push\n"})
		var run laneRun
		env := checkEnv(t, run.lane("broken", yml, c.broken), run.lane("fake", yml, findsAlways))

		got := runWith(t, env, "check")

		if got.code != c.code {
			t.Errorf("%s: exit %d, want %d", name, got.code, c.code)
		}
		if !strings.HasPrefix(got.stdout, "INCOMPLETE RUN") || !strings.Contains(got.stdout, workflowPath+":3:5 "+templateDrift) {
			t.Errorf("%s: stdout should mark the run incomplete and list the finding:\n%s", name, got.stdout)
		}
		if !strings.Contains(got.stderr, "lane broken failed") || !strings.Contains(got.stderr, "incomplete") {
			t.Errorf("%s: stderr:\n%s", name, got.stderr)
		}

		// The JSON format stays a list; the mark is on standard error.
		asJSON := runWith(t, env, "check", "--format", "json")
		var list []map[string]any
		if err := json.Unmarshal([]byte(asJSON.stdout), &list); err != nil || len(list) != 1 {
			t.Errorf("%s: JSON stdout %q, error %v", name, asJSON.stdout, err)
		}
		if asJSON.code != c.code || !strings.Contains(asJSON.stderr, "incomplete") {
			t.Errorf("%s: JSON exit %d, stderr %s", name, asJSON.code, asJSON.stderr)
		}

		// With nothing found there is nothing to print: "0 findings" would read as a verdict.
		var quiet laneRun
		silent := runWith(t, checkEnv(t, quiet.lane("broken", yml, c.broken), quiet.lane("fake", yml, findsNothing)), "check")
		if silent.code != c.code || silent.stdout != "" {
			t.Errorf("%s with nothing else found: exit %d, stdout %q", name, silent.code, silent.stdout)
		}
	}
}
