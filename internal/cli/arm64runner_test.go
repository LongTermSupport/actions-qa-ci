package cli_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/cli"
)

// A build that runs only on amd64: one actionsqaci.arm64Runner finding, at the job.
const amd64Workflow = `name: build
on:
  push:
    paths: ['**.go']
permissions: {}
concurrency:
  group: build-${{ github.ref }}
jobs:
  test:
    runs-on: ubuntu-24.04
    steps:
      - run: echo test
`

// amd64Exceptions opts the workflow out, path by path or for the whole repository.
func amd64Exceptions(path string) string {
	text := "version: 1\nexceptions:\n  - id: actionsqaci.arm64Runner\n"
	if path != "" {
		text += "    path: " + path + "\n"
	}

	return text +
		"    hazard: \"The build tests the code on amd64 only, so an arm64-only defect ships untested\"\n" +
		"    scope: \"Only this workflow, while the project has no arm64 runner it can use\"\n" +
		"    decision: https://github.com/LongTermSupport/actions-qa-ci/issues/1\n"
}

func TestAnArm64RunnerFindingIsReportedAndAcceptedByAnExceptionOfTheRecord(t *testing.T) {
	t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))

	repository(t, map[string]string{workflowPath: amd64Workflow})
	result := runWith(t, realEnv(t, nil), "check", "--format", "agent")
	if result.code != cli.ExitFindings || !strings.Contains(result.stdout, "ci.yml:9:3 actionsqaci.arm64Runner") {
		t.Fatalf("without an exception: exit = %d, want a finding at the job; stdout %.600q; stderr %.300q", result.code, result.stdout, result.stderr)
	}

	// The finding is at the job's own key, so an exception that names the job excuses it, and one
	// that names another job matches nothing: the finding stays and the exception is reported stale.
	jobScoped := strings.Replace(amd64Exceptions(workflowPath), "    hazard:", "    job: test\n    hazard:", 1)
	repository(t, map[string]string{workflowPath: amd64Workflow, ".github/actions-qa-ci.yml": jobScoped})
	result = runWith(t, realEnv(t, nil), "check", "--format", "agent")
	if result.code != cli.ExitOK || !strings.Contains(result.stdout, "1 excepted") {
		t.Errorf("an exception naming the job: exit = %d, want clean with 1 excepted; stdout %.900q; stderr %.300q", result.code, result.stdout, result.stderr)
	}
	otherJob := strings.Replace(amd64Exceptions(workflowPath), "    hazard:", "    job: lint\n    hazard:", 1)
	repository(t, map[string]string{workflowPath: amd64Workflow, ".github/actions-qa-ci.yml": otherJob})
	result = runWith(t, realEnv(t, nil), "check", "--format", "agent")
	if result.code != cli.ExitFindings || !strings.Contains(result.stdout, "ci.yml:9:3 actionsqaci.arm64Runner") || !strings.Contains(result.stdout, "actionsqaci.staleException") {
		t.Errorf("an exception naming another job: exit = %d, want the finding and a stale exception; stdout %.900q; stderr %.300q", result.code, result.stdout, result.stderr)
	}

	for name, path := range map[string]string{"for the workflow": workflowPath, "for the repository": ""} {
		repository(t, map[string]string{workflowPath: amd64Workflow, ".github/actions-qa-ci.yml": amd64Exceptions(path)})
		result = runWith(t, realEnv(t, nil), "check", "--format", "agent")
		if result.code != cli.ExitOK || !strings.Contains(result.stdout, "1 excepted") {
			t.Errorf("an exception %s: exit = %d, want clean with 1 excepted; stdout %.600q; stderr %.300q", name, result.code, result.stdout, result.stderr)
		}
	}
}
