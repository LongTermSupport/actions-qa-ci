package cli_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/cli"
)

const threeAmdJobs = `on: workflow_dispatch
permissions: {}
jobs:
  a:
    runs-on: ubuntu-24.04
    steps:
      - run: echo a
  b:
    runs-on: ubuntu-24.04
    steps:
      - run: echo b
  c:
    runs-on: ubuntu-24.04
    steps:
      - run: echo c
`

func jobsRecord(id, place string) string {
	return "version: 1\nexceptions:\n  - id: " + id + "\n" + place +
		"    hazard: \"These jobs run their steps on amd64 only, so nothing of theirs is tried on arm64\"\n" +
		"    scope: \"Only the listed jobs: each reads results and reports them, and builds and tests nothing\"\n" +
		"    decision: https://example.org/decision\n"
}

const inCI = "    path: .github/workflows/ci.yml\n"

// One entry may name several jobs of one workflow. It excuses those alone, and each name that
// excuses nothing is stale by itself.
func TestAnArm64ExceptionMayListTheJobsItExcuses(t *testing.T) {
	t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))
	repository(t, map[string]string{
		workflowPath:                threeAmdJobs,
		".github/actions-qa-ci.yml": jobsRecord("actionsqaci.arm64Runner", inCI+"    jobs: [a, b, gone]\n"),
	})

	code, stdout, stderr := runReal(realEnv(t, thisProgram(t, roomy)), "check", "--format", "agent")

	if code != cli.ExitFindings || strings.Count(stdout, "actionsqaci.arm64Runner job ") != 1 || !strings.Contains(stdout, "job c runs") {
		t.Errorf("exit = %d, want one arm64Runner finding, for job c; stdout %q, stderr %q", code, stdout, stderr)
	}
	if strings.Count(stdout, "matched no finding") != 1 || !strings.Contains(stdout, "job gone") {
		t.Errorf("want one stale finding, naming job gone; stdout %q", stdout)
	}
}

// A list that could excuse more than its names is refused.
func TestAListOfJobsThatIsNotPlainlyThatIsRefused(t *testing.T) {
	const arm = "actionsqaci.arm64Runner"
	cases := map[string]string{
		"an empty list":       jobsRecord(arm, inCI+"    jobs: []\n"),
		"a key with no value": jobsRecord(arm, inCI+"    jobs:\n"),
		"an empty entry":      jobsRecord(arm, inCI+"    jobs: [a, ~]\n"),
		"a name pattern":      jobsRecord(arm, inCI+"    jobs: [\"lint-*\"]\n"),
		"a job twice":         jobsRecord(arm, inCI+"    jobs: [a, a]\n"),
		"a job beside it":     jobsRecord(arm, inCI+"    job: c\n    jobs: [a]\n"),
		"no path":             jobsRecord(arm, "    jobs: [a]\n"),
		"another defence":     jobsRecord("actionsqaci.pushConcurrency", inCI+"    jobs: [a]\n"),
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))
			repository(t, map[string]string{workflowPath: threeAmdJobs, ".github/actions-qa-ci.yml": text})

			code, stdout, stderr := runReal(realEnv(t, thisProgram(t, roomy)), "check", "--format", "agent")

			if code == cli.ExitOK || code == cli.ExitFindings || !strings.Contains(stderr, "exception 1") || !strings.Contains(stderr, "jobs") {
				t.Errorf("exit = %d, want the record refused for its jobs; stdout %q, stderr %q", code, stdout, stderr)
			}
		})
	}
}
