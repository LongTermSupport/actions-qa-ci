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

// A node that contains itself through an alias ends in the finding or the error named for it:
// never in a crash, a hang, a killed lane, or a result that says nothing of that node.
func TestAnAnchorThatContainsItselfEndsInItsVerdictOrItsError(t *testing.T) {
	if os.Getenv(childCheck) != "" {
		os.Exit(cli.RunWith(realEnv(t, thisProgram(t, roomy)), []string{"check", "--format", "agent"}, os.Stdout, os.Stderr))
	}
	const head = "on: [push, pull_request]\npermissions: {}\njobs:\n  one:\n"
	const run = "    steps:\n      - run: \"true\"\n"
	const action = "name: a\ndescription: d\nruns:\n  using: composite\n  steps: "
	const unread = "TO BE READ FROM THE RUN"
	cases := []struct {
		name, path, text string
		code             int
		want             string
	}{
		{"in runs-on", workflowPath, head + "    runs-on: &a [*a]\n" + run, 0, unread},
		{"in the steps", workflowPath, head + "    runs-on: ubuntu-24.04\n    steps: &a [*a]\n", 0, unread},
		{"in a step", workflowPath, head + "    runs-on: ubuntu-24.04\n    steps:\n      - &a\n        run: \"true\"\n        env: {X: *a}\n", 0, unread},
		{"in a job's env", workflowPath, head + "    runs-on: ubuntu-24.04\n    env: &a {X: *a}\n" + run, 0, unread},
		{"a job in itself", workflowPath, "on: [push, pull_request]\npermissions: {}\njobs:\n  one: &a\n    runs-on: ubuntu-24.04\n    env: *a\n" + run, 0, unread},
		{"in the matrix", workflowPath, head + "    runs-on: ubuntu-24.04\n    strategy:\n      matrix:\n        include: &a [*a]\n" + run, 0, unread},
		{"in job outputs", workflowPath, head + "    runs-on: ubuntu-24.04\n    outputs: &a {x: *a}\n" + run, 0, unread},
		{"in on", workflowPath, "on: &a {push: *a}\npermissions: {}\njobs:\n  one:\n    runs-on: ubuntu-24.04\n" + run, 0, unread},
		{"in an action", "action.yml", action + "&a [*a]\n", 0, unread},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("ACTIONS_QA_CI_TOOLS_DIR", toolsDirectory(t))
			repository(t, map[string]string{c.path: c.text})
			executable, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			child := exec.CommandContext(ctx, executable, "-test.run=^TestAnAnchorThatContainsItselfEndsInItsVerdictOrItsError$")
			child.Env = append(os.Environ(), childCheck+"=1")
			var stdout, stderr bytes.Buffer
			child.Stdout, child.Stderr = &stdout, &stderr

			err = child.Run()

			var exit *exec.ExitError
			if ctx.Err() != nil || !errors.As(err, &exit) {
				t.Fatalf("err = %v, ctx = %v; want an end that is not clean; stdout %.400q, stderr %.400q", err, ctx.Err(), stdout.String(), stderr.String())
			}
			said := stdout.String() + stderr.String()
			for _, broken := range []string{"goroutine ", "fatal error", "panic:", "did not finish within the time limit", "signal:"} {
				if strings.Contains(said, broken) {
					t.Errorf("the run says %q; it said %.900q", broken, said)
				}
			}
			if exit.ExitCode() != c.code || !strings.Contains(said, c.want) {
				var heads []string
				for _, line := range strings.Split(stdout.String(), "\n") {
					heads = append(heads, line[:min(len(line), 110)])
				}
				t.Errorf("exit %d, want %d with %q; stdout %q, stderr %.900q", exit.ExitCode(), c.code, c.want, heads, stderr.String())
			}
		})
	}
}
