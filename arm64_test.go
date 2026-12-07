package actionsqaci_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

// The runners every check job runs on. A release ships an arm64 bundle beside the amd64 one, and
// much of what runs it is arm64, so the gate a change merges on proves the program on both.
const (
	amd64Runner = "ubuntu-24.04"
	arm64Runner = "ubuntu-24.04-arm"
)

// trialBundleArch is how the trial release names the bundle of the runner it runs on.
const trialBundleArch = "_linux_${{ runner.arch == 'ARM64' && 'arm64' || 'amd64' }}.tar.gz"

// archExempt names the jobs of a pull_request workflow that run on one architecture only, each
// with its reason. A job is exempt by being written here, never by being left out of a matrix.
var archExempt = map[string]string{
	"ci.yml/scope": "decides only which jobs run; its answer reads the diff and is the same on every architecture",
	"ci.yml/CI":    "runs no check itself; it judges the results of the check jobs, which run on both",
}

// gateJudge is the job of ci.yml that branch protection would wait on: the one check that judges
// every other job, so a check job is gated by being needed by it.
const gateJudge = "CI"

type ciJob struct {
	Needs    yaml.Node `yaml:"needs"`
	If       string    `yaml:"if"`
	RunsOn   yaml.Node `yaml:"runs-on"`
	Strategy struct {
		Matrix yaml.Node `yaml:"matrix"`
	} `yaml:"strategy"`
	Steps []struct {
		Uses string    `yaml:"uses"`
		Env  yaml.Node `yaml:"env"`
	} `yaml:"steps"`
}

// Every job of a workflow that gates a pull request runs on amd64 and on arm64, from a matrix
// over the runner, so the merge gate cannot go green on one architecture alone.
func TestEveryPullRequestJobRunsOnArm64AndAmd64(t *testing.T) {
	jobs := pullRequestJobs(t)
	used := map[string]bool{}
	checked := 0
	for key, job := range jobs {
		if _, exempt := archExempt[key]; exempt {
			used[key] = true

			continue
		}
		checked++
		runners := jobRunners(t, key, job)
		for _, want := range []string{amd64Runner, arm64Runner} {
			if !slices.Contains(runners, want) {
				t.Errorf("%s does not run on %s (its runners: %v); run it from a matrix over both, or exempt it in archExempt with a reason", key, want, runners)
			}
		}
	}
	if checked == 0 {
		t.Error("no job of a pull_request workflow was checked, so nothing proves the gate runs on arm64")
	}
	for key := range archExempt {
		if !used[key] {
			t.Errorf("archExempt names %s, which is no job of a pull_request workflow", key)
		}
	}
}

// The trial release is installed by the action from this commit on each runner, so the bundle it
// installs is the runner's own architecture's: a fixed name would prove one bundle twice.
func TestTheTrialReleaseInstallsTheRunnersOwnBundle(t *testing.T) {
	found := 0
	for key, job := range pullRequestJobs(t) {
		for _, step := range job.Steps {
			bundle, ok := mappingValue(step.Env, "ACTIONS_QA_CI_BUNDLE")
			if step.Uses != "./" || !ok {
				continue
			}
			found++
			if !strings.HasSuffix(bundle, trialBundleArch) {
				t.Errorf("%s installs %q; name the bundle %s", key, bundle, trialBundleArch)
			}
		}
	}
	if found == 0 {
		t.Fatal("no pull_request job runs the action from this commit against a trial release")
	}
}

// The merge gate is one check, the CI job, so a job it does not need is a check nothing waits on:
// it can go red, on either architecture, and the change still merges. The judge needs every other
// job of ci.yml, and runs always, so a cancelled run is judged rather than skipped (a skipped
// check satisfies branch protection).
func TestTheCIJudgeNeedsEveryOtherJobAndAlwaysRuns(t *testing.T) {
	jobs := pullRequestJobs(t)
	judge, ok := jobs["ci.yml/"+gateJudge]
	if !ok {
		t.Fatalf("ci.yml has no %s job to judge the others", gateJudge)
	}
	if strings.Join(strings.Fields(judge.If), "") != "${{always()}}" {
		t.Errorf("ci.yml/%s runs if %q; it must be ${{ always() }}, so a cancelled run fails it rather than skipping it", gateJudge, judge.If)
	}
	var needs []string
	switch judge.Needs.Kind {
	case yaml.ScalarNode:
		needs = []string{judge.Needs.Value}
	case yaml.SequenceNode:
		for _, item := range judge.Needs.Content {
			needs = append(needs, item.Value)
		}
	}
	for key := range jobs {
		id, inCI := strings.CutPrefix(key, "ci.yml/")
		if !inCI || id == gateJudge {
			continue
		}
		if !slices.Contains(needs, id) {
			t.Errorf("ci.yml/%s does not need %s, so its result gates nothing; add it to needs", gateJudge, id)
		}
	}
	for _, id := range needs {
		if _, exists := jobs["ci.yml/"+id]; !exists {
			t.Errorf("ci.yml/%s needs %s, which is no job of ci.yml", gateJudge, id)
		}
	}
}

// pullRequestJobs reads every job of every workflow in .github/workflows whose on: names
// pull_request, keyed "<workflow file>/<job id>". Other workflows are not decoded past on:.
func pullRequestJobs(t *testing.T) map[string]ciJob {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(".github", "workflows", "*.y*ml"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]ciJob{}
	workflows := 0
	for _, path := range paths {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var workflow struct {
			On   yaml.Node            `yaml:"on"`
			Jobs map[string]yaml.Node `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(content, &workflow); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if !triggers(workflow.On, "pull_request") {
			continue
		}
		workflows++
		for id, node := range workflow.Jobs {
			var job ciJob
			if err := node.Decode(&job); err != nil {
				t.Fatalf("%s: job %s: %v", path, id, err)
			}
			out[filepath.Base(path)+"/"+id] = job
		}
	}
	if workflows == 0 {
		t.Fatal("no workflow is triggered on pull_request, so nothing gates a change")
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
			if item.Kind == yaml.ScalarNode && item.Value == event {
				return true
			}
		}
	case yaml.MappingNode:
		_, ok := mappingNode(on, event)

		return ok
	}

	return false
}

// jobRunners is the list of runners a job runs on. A job on one label yields that label alone; a
// job on ${{ matrix.runner }} yields the matrix's literal runner list. A matrix with include or
// exclude, or a runner list that is not literal, is refused: what it runs on is not read here.
func jobRunners(t *testing.T, key string, job ciJob) []string {
	t.Helper()
	if job.RunsOn.Kind != yaml.ScalarNode {
		t.Errorf("%s: runs-on must be one label or exactly ${{ matrix.runner }}", key)

		return nil
	}
	label := strings.Join(strings.Fields(job.RunsOn.Value), "")
	if label != "${{matrix.runner}}" {
		return []string{job.RunsOn.Value}
	}
	for _, refused := range []string{"include", "exclude"} {
		if _, ok := mappingNode(job.Strategy.Matrix, refused); ok {
			t.Errorf("%s: the matrix has %s, so the runners it covers are not a literal list; list them under runner alone", key, refused)

			return nil
		}
	}
	runner, ok := mappingNode(job.Strategy.Matrix, "runner")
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

// mappingNode is the value of key in a mapping node; false when the node is no mapping or has no
// such key.
func mappingNode(node yaml.Node, key string) (*yaml.Node, bool) {
	if node.Kind != yaml.MappingNode {
		return nil, false
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1], true
		}
	}

	return nil, false
}

// mappingValue is the scalar value of key in a mapping node.
func mappingValue(node yaml.Node, key string) (string, bool) {
	value, ok := mappingNode(node, key)
	if !ok || value.Kind != yaml.ScalarNode {
		return "", false
	}

	return value.Value, true
}
