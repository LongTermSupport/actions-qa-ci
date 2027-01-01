package cli_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/cli"
)

const (
	aliasHead = "on: workflow_dispatch\npermissions: {}\njobs:\n"

	aliasedLabels = aliasHead + "  one:\n    runs-on: &pool [self-hosted, linux]\n    steps:\n      - run: \"true\"\n" +
		"  two:\n    runs-on: *pool\n    steps:\n      - run: \"true\"\n"
	aliasedStep = aliasHead + "  one:\n    runs-on: ubuntu-24.04\n    steps:\n      - &shared\n        run: \"true\"\n" +
		"  two:\n    runs-on: ubuntu-24.04\n    steps:\n      - *shared\n"
	aliasedJob = aliasHead + "  one: &whole\n    runs-on: ubuntu-24.04\n    steps:\n      - run: \"true\"\n  two: *whole\n"
)

// An exception names a job in a workflow that holds an alias as it does in any other.
func TestAnExceptionNamingAJobHoldsInAWorkflowWithAnAlias(t *testing.T) {
	const arm = "actionsqaci.arm64Runner"
	entry := func(place string) string {
		return "  - id: " + arm + "\n" + inCI + place +
			"    hazard: \"These jobs run their steps on amd64 only, so nothing of theirs is tried on arm64\"\n" +
			"    scope: \"Only the named jobs: each reads results and reports them, and builds and tests nothing\"\n" +
			"    decision: https://example.org/decision\n"
	}
	const head = "version: 1\nexceptions:\n"
	records := map[string]string{
		"jobs":          head + entry("    jobs: [one, two]\n"),
		"job, each one": head + entry("    job: one\n") + entry("    job: two\n"),
	}
	workflows := map[string]string{"aliased labels": aliasedLabels, "an aliased step": aliasedStep, "an aliased job": aliasedJob}
	for shape, text := range workflows {
		for form, record := range records {
			t.Run(shape+", "+form, func(t *testing.T) {
				t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))
				repository(t, map[string]string{workflowPath: text, ".github/actions-qa-ci.yml": record})

				code, stdout, stderr := runReal(realEnv(t, thisProgram(t, roomy)), "check", "--format", "agent")

				if code == cli.ExitUsage || strings.Contains(stdout, arm+" job ") || strings.Contains(stdout, "matched no finding") {
					t.Errorf("exit = %d, want every arm64Runner finding excepted and no entry stale; stdout %q, stderr %q", code, stdout, stderr)
				}
			})
		}
	}
}
