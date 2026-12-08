package firstparty_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
	"github.com/LongTermSupport/actions-qa-ci/internal/record"
)

// pushed is a workflow named build, triggered by a push, with the jobs given.
func pushed(jobs string) string { return "name: build\non: push\njobs:\n" + jobs }

// The fixtures of actionsqaci.arm64Runner: each is a whole workflow.
var (
	greenArmMatrix = pushed(`  test:
    strategy:
      matrix:
        runner: [ubuntu-24.04, ubuntu-24.04-arm]
    runs-on: ${{ matrix.runner }}
    steps:
      - run: go test ./...
`)
	greenArmLiteral = pushed(`  test:
    runs-on: ubuntu-24.04-arm
    steps:
      - run: go test ./...
`)
	greenSelfHostedArm = pushed(`  test:
    runs-on: [self-hosted, linux, ARM64]
    steps:
      - run: make test
`)
	greenMacOS = pushed(`  test:
    runs-on: macos-latest
    steps:
      - uses: actions/setup-go@0aaccfd150d50ccaeb58ebd88d36e91967a5f35b
`)
	greenDocsOnly = pushed(`  note:
    runs-on: ubuntu-latest
    steps: []
`)
	greenReusableOnly = pushed(`  call:
    uses: ./.github/workflows/test.yml
`)
	greenScheduleOnly = `on:
  schedule:
    - cron: "17 3 * * *"
jobs:
  sweep:
    runs-on: ubuntu-latest
    steps:
      - run: make sweep
`
	redUbuntuOnly = pushed(`  test:
    runs-on: ubuntu-latest
    steps:
      - run: go test ./...
  lint:
    runs-on: ubuntu-24.04
    steps:
      - uses: golangci/golangci-lint-action@4afd733a84b1f43292c63897423277bb7f4313a9
`)
	redSelfHostedNoArch = pushed(`  test:
    runs-on: [self-hosted, linux]
    steps:
      - run: make test
`)
	redArmExcluded = pushed(`  test:
    strategy:
      matrix:
        runner: [ubuntu-24.04, ubuntu-24.04-arm]
        exclude:
          - runner: ubuntu-24.04-arm
    runs-on: ${{ matrix.runner }}
    steps:
      - run: go test ./...
`)
	redFromJSON = pushed(`  test:
    runs-on: ${{ fromJSON(inputs.runners) }}
    steps:
      - run: go test ./...
`)
)

func TestArm64RunnerFiresOnItsRedFixturesAndNotOnItsGreenOnes(t *testing.T) {
	fixtures := []struct {
		name  string
		text  string
		fires bool
	}{
		{"a matrix with ubuntu-24.04-arm", greenArmMatrix, false},
		{"a literal ubuntu-24.04-arm", greenArmLiteral, false},
		{"self-hosted with ARM64", greenSelfHostedArm, false},
		{"macos-latest", greenMacOS, false},
		{"a push workflow with no run or uses step", greenDocsOnly, false},
		{"reusable calls only", greenReusableOnly, false},
		{"a schedule only", greenScheduleOnly, false},
		{"ubuntu-latest only", redUbuntuOnly, true},
		{"self-hosted with no arch label", redSelfHostedNoArch, true},
		{"a matrix with the arm entry excluded", redArmExcluded, true},
		{"an unresolvable fromJSON runner", redFromJSON, true},
	}
	for _, fixture := range fixtures {
		got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: fixture.text})
		if (len(got) > 0) != fixture.fires {
			t.Errorf("%s: findings %v, want findings = %v", fixture.name, got, fixture.fires)
		}
		for _, f := range got {
			if f.ID != firstparty.Arm64Runner {
				t.Errorf("%s: reported %s", fixture.name, f.ID)
			}
		}
	}
}

func TestArm64RunnerReportsOnceAtTheJobsKeyNamingTheWorkflowAndTheFix(t *testing.T) {
	got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: redUbuntuOnly})
	if len(got) != 1 {
		t.Fatalf("findings = %v, want one for the workflow", got)
	}
	f := got[0]
	if f.Line != 3 || f.Col != 1 {
		t.Errorf("at %d:%d, want 3:1 (the jobs key)", f.Line, f.Col)
	}
	for _, want := range []string{"build", workflow, "test", "lint", "ubuntu-24.04-arm", firstparty.Arm64Runner, record.Path} {
		if !strings.Contains(f.Message, want) {
			t.Errorf("message %q lacks %q", f.Message, want)
		}
	}
}

func TestArm64RunnerSaysWhenARunnerCannotBeRead(t *testing.T) {
	got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: redFromJSON})
	if len(got) != 1 {
		t.Fatalf("findings = %v, want one", got)
	}
	for _, want := range []string{"could not be read", "exception"} {
		if !strings.Contains(got[0].Message, want) {
			t.Errorf("message %q lacks %q", got[0].Message, want)
		}
	}
	if strings.Contains(got[0].Message, "could not be read") && !strings.Contains(got[0].Message, "job test") {
		t.Errorf("message %q does not name the job whose runner could not be read", got[0].Message)
	}
}

func TestArm64RunnerJudgesOnlyWorkflowsThatACodeChangeStarts(t *testing.T) {
	job := "jobs:\n  test:\n    runs-on: ubuntu-latest\n    steps:\n      - run: make test\n"
	cases := map[string]struct {
		on    string
		fires bool
	}{
		"push":                   {"on: push\n", true},
		"pull_request":           {"on: [pull_request]\n", true},
		"pull_request_target":    {"on:\n  pull_request_target:\n    types: [opened]\n", true},
		"merge_group":            {"on:\n  merge_group:\n", true},
		"push among others":      {"on:\n  workflow_dispatch:\n  push:\n    branches: [main]\n", true},
		"workflow_call":          {"on: workflow_call\n", false},
		"workflow_dispatch":      {"on: workflow_dispatch\n", false},
		"release":                {"on:\n  release:\n    types: [published]\n", false},
		"schedule and dispatch":  {"on:\n  schedule:\n    - cron: \"5 4 * * *\"\n  workflow_dispatch:\n", false},
		"workflow_run":           {"on:\n  workflow_run:\n    workflows: [CI]\n", false},
		"no trigger at all":      {"", false},
		"no jobs":                {"on: push\njobs: {}\n", false},
		"jobs that are no table": {"on: push\njobs: []\n", false},
	}
	for name, c := range cases {
		text := c.on + job
		if strings.Contains(c.on, "jobs:") {
			text = c.on
		}
		got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: text})
		if (len(got) > 0) != c.fires {
			t.Errorf("%s: findings %v, want findings = %v", name, got, c.fires)
		}
	}
}

func TestArm64RunnerReadsTheRunnerLabelsGitHubAndSelfHostedRunnersUse(t *testing.T) {
	cases := map[string]struct {
		runsOn string
		arm    bool
	}{
		"ubuntu-24.04-arm":                {"ubuntu-24.04-arm", true},
		"ubuntu-22.04-arm":                {"ubuntu-22.04-arm", true},
		"windows-11-arm":                  {"windows-11-arm", true},
		"upper case":                      {"Ubuntu-24.04-ARM", true},
		"macos-14":                        {"macos-14", true},
		"macos-15":                        {"macos-15", true},
		"macos-26":                        {"macos-26", true},
		"macos-latest":                    {"macos-latest", true},
		"macos-15-intel":                  {"macos-15-intel", false},
		"macos-14-large":                  {"macos-14-large", false},
		"macos-13":                        {"macos-13", false},
		"ubuntu-latest":                   {"ubuntu-latest", false},
		"windows-latest":                  {"windows-latest", false},
		"a label that merely holds arm":   {"armada-builder", false},
		"self-hosted alone":               {"self-hosted", false},
		"self-hosted aarch64":             {"[self-hosted, aarch64]", true},
		"self-hosted arm64":               {"[self-hosted, linux, arm64]", true},
		"self-hosted x64":                 {"[self-hosted, linux, x64]", false},
		"a group with an arm64 label":     {"{group: builders, labels: [self-hosted, ARM64]}", true},
		"a group with no arch label":      {"{group: builders, labels: self-hosted}", false},
		"a group with no labels":          {"{group: builders}", false},
		"an expression of something else": {"\"${{ inputs.runner }}\"", false},
		"a list holding a matrix value":   {"[self-hosted, \"${{ matrix.arch }}\"]", true},
		"a list holding an unknown value": {"[self-hosted, \"${{ inputs.arch }}\"]", false},
	}
	for name, c := range cases {
		text := pushed("  test:\n    strategy:\n      matrix:\n        arch: [x64, arm64]\n    runs-on: " + c.runsOn + "\n    steps:\n      - run: make test\n")
		got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: text})
		if (len(got) == 0) != c.arm {
			t.Errorf("%s: findings %v, want arm64 = %v", name, got, c.arm)
		}
	}
}

func TestArm64RunnerResolvesAMatrixAsGitHubExpandsIt(t *testing.T) {
	matrix := func(body string) string {
		return pushed("  test:\n    strategy:\n      matrix:\n" + body + "    runs-on: ${{ matrix.os }}\n    steps:\n      - run: make test\n")
	}
	cases := map[string]struct {
		text string
		arm  bool
	}{
		"a plain list":               {matrix("        os: [ubuntu-latest, ubuntu-24.04-arm]\n"), true},
		"no arm value":               {matrix("        os: [ubuntu-latest, windows-latest]\n"), false},
		"arm added by include":       {matrix("        os: [ubuntu-latest]\n        include:\n          - os: ubuntu-24.04-arm\n"), true},
		"include alone":              {matrix("        include:\n          - os: macos-15\n          - os: ubuntu-latest\n"), true},
		"arm excluded with its pair": {matrix("        os: [ubuntu-latest, ubuntu-24.04-arm]\n        go: ['1.24']\n        exclude:\n          - os: ubuntu-24.04-arm\n            go: '1.24'\n"), false},
		"arm excluded for one value": {matrix("        os: [ubuntu-latest, ubuntu-24.04-arm]\n        go: ['1.24', '1.25']\n        exclude:\n          - os: ubuntu-24.04-arm\n            go: '1.24'\n"), true},
		"an exclude that matches no": {matrix("        os: [ubuntu-latest, ubuntu-24.04-arm]\n        exclude:\n          - os: ubuntu-24.04-arm\n            go: '1.24'\n"), true},
		"a label set as a value":     {matrix("        os:\n          - [self-hosted, x64]\n          - [self-hosted, arm64]\n"), true},
		"a key the matrix lacks":     {matrix("        runner: [ubuntu-24.04-arm]\n"), false},
		"a matrix from fromJSON":     {matrix("        os: ${{ fromJSON(inputs.os) }}\n"), false},
		"a whole matrix expression":  {pushed("  test:\n    strategy:\n      matrix: ${{ fromJSON(inputs.matrix) }}\n    runs-on: ${{ matrix.os }}\n    steps:\n      - run: make test\n"), false},
		"no matrix":                  {pushed("  test:\n    runs-on: ${{ matrix.os }}\n    steps:\n      - run: make test\n"), false},
		"an unknown exclude":         {matrix("        os: [ubuntu-latest, ubuntu-24.04-arm]\n        exclude: ${{ fromJSON(inputs.exclude) }}\n"), false},
		"an unknown include":         {matrix("        os: [ubuntu-latest, ubuntu-24.04-arm]\n        include: ${{ fromJSON(inputs.include) }}\n"), true},
		"another key unknown":        {matrix("        os: [ubuntu-latest, ubuntu-24.04-arm]\n        go: ${{ fromJSON(inputs.go) }}\n"), true},
	}
	for name, c := range cases {
		got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: c.text})
		if (len(got) == 0) != c.arm {
			t.Errorf("%s: findings %v, want arm64 = %v", name, got, c.arm)
		}
	}
}

func TestArm64RunnerAsksOnlyOneCodeRunningJobToRunOnArm64(t *testing.T) {
	text := pushed(`  lint:
    runs-on: ubuntu-latest
    steps:
      - run: make lint
  test:
    runs-on: ubuntu-24.04-arm
    steps:
      - run: make test
`)
	if got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: text}); len(got) != 0 {
		t.Errorf("findings = %v, want none: one code-running job runs on arm64", got)
	}

	stepless := pushed(`  label:
    runs-on: ubuntu-24.04-arm
    steps: []
  test:
    runs-on: ubuntu-latest
    steps:
      - run: make test
`)
	if got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: stepless}); len(got) != 1 {
		t.Errorf("findings = %v, want one: the arm64 job runs no code", got)
	}

	mixed := pushed(`  call:
    uses: ./.github/workflows/test.yml
  test:
    runs-on: ubuntu-latest
    steps:
      - run: make test
`)
	got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: mixed})
	if len(got) != 1 {
		t.Fatalf("findings = %v, want one: the reusable call is not judged and the other job is amd64", got)
	}
	if strings.Contains(got[0].Message, "call") {
		t.Errorf("message %q names the reusable call, which is not judged here", got[0].Message)
	}
}

func TestArm64RunnerLeavesAWorkflowThatIsNotYAMLToTheSyntaxCheck(t *testing.T) {
	for _, text := range []string{"on: [\n", "- a list\n", ""} {
		if got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: text}); len(got) != 0 {
			t.Errorf("%q: findings %v, want none", text, got)
		}
	}
}

func TestArm64RunnerFailsOnAWorkflowItCannotOpen(t *testing.T) {
	inTree(t, map[string]string{"other.yml": "x: 1\n"})
	if _, err := firstparty.CheckArm64Runner(workflow); err == nil {
		t.Error("a missing workflow was not an error")
	}
}
