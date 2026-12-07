package actionsqaci_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

// The arm64 runner every check job runs on beside amd64. A release ships an arm64 bundle, and
// much of what runs it is arm64, so the gate a change merges on proves the program there too.
const (
	amd64Runner = "ubuntu-24.04"
	arm64Runner = "ubuntu-24.04-arm"
)

// archExempt names the jobs of a pull_request workflow that run on one architecture only, each
// with its reason. A job is exempt by being written here, never by being left out of a matrix.
var archExempt = map[string]string{
	"ci.yml/scope": "decides only which jobs run; its answer reads the diff and is the same on every architecture",
}

type ciWorkflow struct {
	On   yaml.Node        `yaml:"on"`
	Jobs map[string]ciJob `yaml:"jobs"`
}

type ciJob struct {
	RunsOn   yaml.Node `yaml:"runs-on"`
	Strategy struct {
		Matrix map[string]yaml.Node `yaml:"matrix"`
	} `yaml:"strategy"`
	Steps []struct {
		Uses string            `yaml:"uses"`
		Env  map[string]string `yaml:"env"`
	} `yaml:"steps"`
}

// Every job of a workflow that gates a pull request runs on amd64 and on arm64, from a matrix
// over the runner, so the merge gate cannot go green on one architecture alone.
func TestEveryPullRequestJobRunsOnArm64AndAmd64(t *testing.T) {
	workflows := pullRequestWorkflows(t)
	if len(workflows) == 0 {
		t.Fatal("no workflow is triggered on pull_request, so nothing gates a change")
	}
	used := map[string]bool{}
	for name, workflow := range workflows {
		for id, job := range workflow.Jobs {
			key := name + "/" + id
			if _, exempt := archExempt[key]; exempt {
				used[key] = true

				continue
			}
			runners := matrixRunners(t, key, job)
			for _, want := range []string{amd64Runner, arm64Runner} {
				if !slices.Contains(runners, want) {
					t.Errorf("%s does not run on %s (its runners: %v); run it from a matrix over both, or exempt it in archExempt with a reason", key, want, runners)
				}
			}
		}
	}
	for key := range archExempt {
		if !used[key] {
			t.Errorf("archExempt names %s, which is no job of a pull_request workflow", key)
		}
	}
}

// The trial release is installed by the action from this commit on each runner, so the bundle it
// installs is the runner's own architecture's: a fixed name would install amd64 on arm64 and fail,
// or, worse, prove one bundle twice.
func TestTheTrialReleaseInstallsTheRunnersOwnBundle(t *testing.T) {
	found := 0
	for name, workflow := range pullRequestWorkflows(t) {
		for id, job := range workflow.Jobs {
			for _, step := range job.Steps {
				bundle, ok := step.Env["ACTIONS_QA_CI_BUNDLE"]
				if step.Uses != "./" || !ok {
					continue
				}
				found++
				if !strings.Contains(bundle, "runner.arch") || strings.Contains(bundle, "_linux_amd64") || strings.Contains(bundle, "_linux_arm64") {
					t.Errorf("%s/%s installs %q; name the bundle from runner.arch", name, id, bundle)
				}
			}
		}
	}
	if found == 0 {
		t.Fatal("no pull_request job runs the action from this commit against a trial release")
	}
}

// pullRequestWorkflows reads every workflow in .github/workflows whose on: names pull_request.
func pullRequestWorkflows(t *testing.T) map[string]ciWorkflow {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(".github", "workflows", "*.y*ml"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]ciWorkflow{}
	for _, path := range paths {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var workflow ciWorkflow
		if err := yaml.Unmarshal(content, &workflow); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if triggers(workflow.On, "pull_request") {
			out[filepath.Base(path)] = workflow
		}
	}

	return out
}

// triggers says whether an on: node, a string, a list or a mapping, names the event.
func triggers(on yaml.Node, event string) bool {
	switch on.Kind {
	case yaml.ScalarNode:
		return on.Value == event
	case yaml.SequenceNode:
		for _, item := range on.Content {
			if item.Value == event {
				return true
			}
		}
	case yaml.MappingNode:
		for i := 0; i < len(on.Content); i += 2 {
			if on.Content[i].Value == event {
				return true
			}
		}
	}

	return false
}

// matrixRunners is the list of runners a job runs on: its runs-on must be the matrix's runner
// key, and that key a literal list. A job on a single runner label yields that label alone.
func matrixRunners(t *testing.T, key string, job ciJob) []string {
	t.Helper()
	if job.RunsOn.Kind != yaml.ScalarNode {
		t.Errorf("%s: runs-on is not a single label or matrix expression", key)

		return nil
	}
	label := strings.TrimSpace(job.RunsOn.Value)
	if label != "${{ matrix.runner }}" {
		return []string{label}
	}
	runner, ok := job.Strategy.Matrix["runner"]
	if !ok || runner.Kind != yaml.SequenceNode {
		t.Errorf("%s: runs-on reads matrix.runner, but strategy.matrix.runner is not a literal list", key)

		return nil
	}
	var runners []string
	for _, item := range runner.Content {
		runners = append(runners, item.Value)
	}

	return runners
}
