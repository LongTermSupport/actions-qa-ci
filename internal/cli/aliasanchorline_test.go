package cli_test

import (
	"slices"
	"strings"
	"testing"
)

// openIn says whether a finding of the identifier is open in the workflow itself: a stale entry's
// message names the identifier too, at the record's path.
func openIn(stdout, identifier string) bool {
	return slices.ContainsFunc(strings.Split(stdout, "\n"), func(line string) bool {
		return strings.HasPrefix(line, workflowPath+":") && strings.Contains(line, " "+identifier+" ")
	})
}

// A backend's finding inside a repeated step, away from the anchor's line, may be about the job
// that repeats it too; in a step nothing repeats, the same finding is excused.
func TestABackendFindingInARepeatedStepIsExcusedByNeitherJob(t *testing.T) {
	const identifier = "actionsqaci.shellcheck.SC2115"
	const first = "on: workflow_dispatch\npermissions: {}\njobs:\n  one:\n    runs-on: ubuntu-24.04\n    steps:\n"
	const script = "run: |\n          rm -rf \"$BUILD_DIR/\"*\n        shell: bash\n"
	const second = "  two:\n    runs-on: ubuntu-24.04\n    steps:\n"
	record := "version: 1\nexceptions:\n  - id: " + identifier + "\n" + inCI + "    job: one\n" +
		"    hazard: \"Job one is accepted as it is written, and what is found in it is not changed\"\n" +
		"    scope: \"Only job one: it reads results and reports them, and builds and tests nothing\"\n" +
		"    decision: https://example.org/decision\n"
	for name, c := range map[string]struct {
		text string
		open bool
	}{
		"repeated": {first + "      - &shared\n        " + script + second + "      - *shared\n", true},
		"its own":  {first + "      - " + script + second + "      - run: \"true\"\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))
			repository(t, map[string]string{workflowPath: c.text, ".github/actions-qa-ci.yml": record})

			code, stdout, stderr := runReal(realEnv(t, thisProgram(t, roomy)), "check", "--format", "agent")

			if openIn(stdout, identifier) != c.open {
				t.Errorf("exit = %d, want the finding open: %v; stdout %q, stderr %q", code, c.open, stdout, stderr)
			}
		})
	}
}

// actionlint reports what an alias repeats on the line of the anchor itself, so a finding there
// may be about the job that repeats it: an exception for the job that wrote it does not excuse it.
func TestAFindingOnAnAnchorsOwnLineIsExcusedByNeitherJob(t *testing.T) {
	const head = "on: workflow_dispatch\npermissions: {}\njobs:\n  one:\n    runs-on: ubuntu-24.04\n"
	cases := map[string]string{
		"an anchored step": head + "    steps:\n      - &shared\n        name: nothing\n      - run: \"true\"\n" +
			"  two:\n    runs-on: ubuntu-24.04\n    steps:\n      - *shared\n      - run: \"true\"\n",
		"an anchored env": head + "    env: &shared\n      - FIRST\n    steps:\n      - run: \"true\"\n" +
			"  two:\n    runs-on: ubuntu-24.04\n    env: *shared\n    steps:\n      - run: \"true\"\n",
	}
	entry := func(id string) string {
		return "  - id: " + id + "\n" + inCI + "    job: one\n" +
			"    hazard: \"Job one is accepted as it is written, and what is found in it is not changed\"\n" +
			"    scope: \"Only job one: it reads results and reports them, and builds and tests nothing\"\n" +
			"    decision: https://example.org/decision\n"
	}
	record := "version: 1\nexceptions:\n" + entry("actionsqaci.actionlint.syntax-check") + entry("actionsqaci.arm64Runner")
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))
			repository(t, map[string]string{workflowPath: text, ".github/actions-qa-ci.yml": record})

			code, stdout, stderr := runReal(realEnv(t, thisProgram(t, roomy)), "check", "--format", "agent")

			if !openIn(stdout, "actionsqaci.actionlint.syntax-check") {
				t.Errorf("exit = %d, want the finding on the anchor's line open; stdout %q, stderr %q", code, stdout, stderr)
			}
			// Job two has no exception: its finding shows the run reported what it found.
			if !strings.Contains(stdout, "actionsqaci.arm64Runner job two ") {
				t.Errorf("exit = %d, want job two's finding open; stdout %q, stderr %q", code, stdout, stderr)
			}
			if strings.Contains(stdout, "actionsqaci.arm64Runner job one ") {
				t.Errorf("want job one's own key-line finding excepted still; stdout %q", stdout)
			}
		})
	}
}
