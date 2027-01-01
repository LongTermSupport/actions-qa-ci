package cli_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/actions-qa-ci/internal/cli"
)

// childCheck tells the test binary, started again, to run the check in the working directory and
// exit as the program would: a walk that never ends takes the whole process with it.
const childCheck = "ACTIONS_QA_TEST_CHECK"

// A node that contains itself through an alias ends in a finding or a clear error: never in a
// crash, a hang or a clean result.
func TestAnAnchorThatContainsItselfEndsInAVerdictOrAClearError(t *testing.T) {
	if os.Getenv(childCheck) != "" {
		os.Exit(cli.RunWith(realEnv(t, thisProgram(t, roomy)), []string{"check", "--format", "agent"}, os.Stdout, os.Stderr))
	}
	const head = "on: [push, pull_request]\npermissions: {}\njobs:\n  one:\n"
	const run = "    steps:\n      - run: \"true\"\n"
	const action = "name: a\ndescription: d\nruns:\n  using: composite\n  steps: "
	cases := map[string]map[string]string{
		"in runs-on":     {workflowPath: head + "    runs-on: &a [*a]\n" + run},
		"in the steps":   {workflowPath: head + "    runs-on: ubuntu-24.04\n    steps: &a [*a]\n"},
		"in a step":      {workflowPath: head + "    runs-on: ubuntu-24.04\n    steps:\n      - &a\n        run: \"true\"\n        env: {X: *a}\n"},
		"in a job":       {workflowPath: head + "    runs-on: ubuntu-24.04\n    env: &a {X: *a}\n" + run},
		"in the matrix":  {workflowPath: head + "    runs-on: ubuntu-24.04\n    strategy:\n      matrix:\n        include: &a [*a]\n" + run},
		"in job outputs": {workflowPath: head + "    runs-on: ubuntu-24.04\n    outputs: &a {x: *a}\n" + run},
		"in on":          {workflowPath: "on: &a {push: *a}\npermissions: {}\njobs:\n  one:\n    runs-on: ubuntu-24.04\n" + run},
		"in an action":   {"action.yml": action + "&a [*a]\n"},
	}
	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))
			repository(t, files)
			executable, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			child := exec.CommandContext(ctx, executable, "-test.run=^TestAnAnchorThatContainsItselfEndsInAVerdictOrAClearError$")
			child.Env = append(os.Environ(), childCheck+"=1")
			var stdout, stderr bytes.Buffer
			child.Stdout, child.Stderr = &stdout, &stderr

			err = child.Run()

			var exit *exec.ExitError
			if ctx.Err() != nil || !errors.As(err, &exit) {
				t.Fatalf("err = %v, ctx = %v; want an end that is not clean; stdout %.400q, stderr %.400q", err, ctx.Err(), stdout.String(), stderr.String())
			}
			said := stderr.String()
			if crashed := strings.Contains(said, "goroutine ") || strings.Contains(said, "fatal error") || strings.Contains(said, "panic:"); crashed || stdout.Len()+stderr.Len() == 0 {
				t.Errorf("exit %d; stdout %.400q, stderr %.600q; want a finding or a clear error", exit.ExitCode(), stdout.String(), said)
			}
		})
	}
}
