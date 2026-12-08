package firstparty_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/finding"
	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
	"github.com/LongTermSupport/actions-qa-ci/internal/record"
)

// pushed is a workflow named build, triggered by a push, with the jobs given.
func pushed(jobs string) string { return "name: build\non: push\njobs:\n" + jobs }

// The key parts of the rule's message: what every finding says, what it adds when a runner could
// not be read, and what it adds when an arm64 job may fail unseen.
const (
	saysNone       = "runs none of them on arm64"
	saysUnread     = "could not be read"
	saysContinuing = "continue-on-error"
)

// expectArm64 asserts the verdict of the rule on one workflow: no finding when it runs on arm64,
// else exactly one finding of the rule whose message carries the mention.
func expectArm64(t *testing.T, name string, got []finding.Finding, arm bool, mention string) {
	t.Helper()
	if arm {
		if len(got) != 0 {
			t.Errorf("%s: findings %v, want none (arm64)", name, got)
		}

		return
	}
	if len(got) != 1 {
		t.Errorf("%s: findings %v, want one", name, got)

		return
	}
	if got[0].ID != firstparty.Arm64Runner {
		t.Errorf("%s: reported %s, want %s", name, got[0].ID, firstparty.Arm64Runner)
	}
	for _, want := range []string{saysNone, mention} {
		if !strings.Contains(got[0].Message, want) {
			t.Errorf("%s: message %q lacks %q", name, got[0].Message, want)
		}
	}
}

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
		name    string
		text    string
		arm     bool
		mention string
	}{
		{"a matrix with ubuntu-24.04-arm", greenArmMatrix, true, ""},
		{"a literal ubuntu-24.04-arm", greenArmLiteral, true, ""},
		{"self-hosted with ARM64", greenSelfHostedArm, true, ""},
		{"macos-latest", greenMacOS, true, ""},
		{"a push workflow with no run or uses step", greenDocsOnly, true, ""},
		{"reusable calls only", greenReusableOnly, true, ""},
		{"a schedule only", greenScheduleOnly, true, ""},
		{"ubuntu-latest only", redUbuntuOnly, false, "jobs test, lint"},
		{"self-hosted with no arch label", redSelfHostedNoArch, false, "jobs test"},
		{"a matrix with the arm entry excluded", redArmExcluded, false, "jobs test"},
		{"an unresolvable fromJSON runner", redFromJSON, false, saysUnread},
	}
	for _, fixture := range fixtures {
		got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: fixture.text})
		expectArm64(t, fixture.name, got, fixture.arm, fixture.mention)
	}
}

func TestArm64RunnerReportsOnceAtTheJobsKeyNamingTheWorkflowAndTheFix(t *testing.T) {
	got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: redUbuntuOnly})
	expectArm64(t, "ubuntu-latest only", got, false, "build")
	if len(got) != 1 {
		return
	}
	f := got[0]
	if f.Line != 3 || f.Col != 1 {
		t.Errorf("at %d:%d, want 3:1 (the jobs key)", f.Line, f.Col)
	}
	for _, want := range []string{"build", workflow, "test", "lint", "ubuntu-24.04-arm", firstparty.Arm64Runner, record.Path, "no job or step"} {
		if !strings.Contains(f.Message, want) {
			t.Errorf("message %q lacks %q", f.Message, want)
		}
	}
	if strings.Contains(f.Message, saysUnread) || strings.Contains(f.Message, saysContinuing) {
		t.Errorf("message %q speaks of a runner it read, or of continue-on-error it does not have", f.Message)
	}
}

func TestArm64RunnerSaysWhichJobsRunnerCannotBeRead(t *testing.T) {
	got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: redFromJSON})
	expectArm64(t, "fromJSON", got, false, "runner of job test could not be read")
	if len(got) == 1 && !strings.Contains(got[0].Message, "exception") {
		t.Errorf("message %q does not say that an exception declares it", got[0].Message)
	}
}

func TestArm64RunnerJudgesOnlyWorkflowsThatACodeChangeStarts(t *testing.T) {
	job := "jobs:\n  test:\n    runs-on: ubuntu-latest\n    steps:\n      - run: make test\n"
	cases := map[string]struct {
		on    string
		fires bool
	}{
		"push":                   {"on: push\n", true},
		"a tag push":             {"on:\n  push:\n    tags: ['v*']\n", true},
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
		expectArm64(t, name, got, !c.fires, "jobs test")
	}
}

func TestArm64RunnerReadsTheRunnerLabelsGitHubAndSelfHostedRunnersUse(t *testing.T) {
	cases := map[string]struct {
		runsOn  string
		arm     bool
		mention string
	}{
		"ubuntu-24.04-arm":                    {"ubuntu-24.04-arm", true, ""},
		"ubuntu-22.04-arm":                    {"ubuntu-22.04-arm", true, ""},
		"windows-11-arm":                      {"windows-11-arm", true, ""},
		"upper case":                          {"Ubuntu-24.04-ARM", true, ""},
		"macos-14":                            {"macos-14", true, ""},
		"macos-15":                            {"macos-15", true, ""},
		"macos-26":                            {"macos-26", true, ""},
		"macos-latest":                        {"macos-latest", true, ""},
		"macos-13-xlarge":                     {"macos-13-xlarge", true, ""},
		"macos-14-xlarge":                     {"macos-14-xlarge", true, ""},
		"macos-15-xlarge":                     {"macos-15-xlarge", true, ""},
		"macos-latest-xlarge":                 {"macos-latest-xlarge", true, ""},
		"macos-15-intel":                      {"macos-15-intel", false, "jobs test"},
		"macos-14-large":                      {"macos-14-large", false, "jobs test"},
		"macos-latest-large":                  {"macos-latest-large", false, "jobs test"},
		"macos-13":                            {"macos-13", false, "jobs test"},
		"ubuntu-latest":                       {"ubuntu-latest", false, "jobs test"},
		"windows-latest":                      {"windows-latest", false, "jobs test"},
		"a label that merely holds arm":       {"armada-builder", false, "jobs test"},
		"self-hosted alone":                   {"self-hosted", false, "jobs test"},
		"self-hosted aarch64":                 {"[self-hosted, aarch64]", true, ""},
		"self-hosted arm64":                   {"[self-hosted, linux, arm64]", true, ""},
		"self-hosted x64":                     {"[self-hosted, linux, x64]", false, "jobs test"},
		"a group with an arm64 label":         {"{group: builders, labels: [self-hosted, ARM64]}", true, ""},
		"a group with no arch label":          {"{group: builders, labels: self-hosted}", false, "jobs test"},
		"a group with no labels":              {"{group: builders}", false, "jobs test"},
		"a group label from the matrix":       {"{group: builders, labels: [\"${{ matrix.arch }}\"]}", true, ""},
		"a group single label from matrix":    {"{group: builders, labels: \"${{ matrix.arch }}\"}", true, ""},
		"a group label of no matrix key":      {"{group: builders, labels: [\"${{ matrix.os }}\"]}", false, saysUnread},
		"a group label of something else":     {"{group: builders, labels: [\"${{ inputs.arch }}\"]}", false, saysUnread},
		"an expression of something else":     {"\"${{ inputs.runner }}\"", false, saysUnread},
		"a list holding a matrix value":       {"[self-hosted, \"${{ matrix.arch }}\"]", true, ""},
		"a list holding a matrix index value": {"[self-hosted, \"${{ matrix['arch'] }}\"]", true, ""},
		"a list holding an unknown value":     {"[self-hosted, \"${{ inputs.arch }}\"]", false, saysUnread},
	}
	for name, c := range cases {
		text := pushed("  test:\n    strategy:\n      matrix:\n        arch: [x64, arm64]\n    runs-on: " + c.runsOn + "\n    steps:\n      - run: make test\n")
		got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: text})
		expectArm64(t, name, got, c.arm, c.mention)
	}
}

func TestArm64RunnerResolvesAMatrixAsGitHubExpandsIt(t *testing.T) {
	matrix := func(body string) string {
		return pushed("  test:\n    strategy:\n      matrix:\n" + body + "    runs-on: ${{ matrix.os }}\n    steps:\n      - run: make test\n")
	}
	runsOn := func(expression, body string) string {
		return pushed("  test:\n    strategy:\n      matrix:\n" + body + "    runs-on: " + expression + "\n    steps:\n      - run: make test\n")
	}
	platforms := "        platform:\n          - {runner: ubuntu-24.04, target: x86_64}\n          - {runner: ubuntu-24.04-arm, target: aarch64}\n"
	amd64Platforms := "        platform:\n          - {runner: ubuntu-24.04, target: x86_64}\n"
	cases := map[string]struct {
		text    string
		arm     bool
		mention string
	}{
		"a plain list":               {matrix("        os: [ubuntu-latest, ubuntu-24.04-arm]\n"), true, ""},
		"no arm value":               {matrix("        os: [ubuntu-latest, windows-latest]\n"), false, "jobs test"},
		"arm added by include":       {matrix("        os: [ubuntu-latest]\n        include:\n          - os: ubuntu-24.04-arm\n"), true, ""},
		"include alone":              {matrix("        include:\n          - os: macos-15\n          - os: ubuntu-latest\n"), true, ""},
		"arm excluded with its pair": {matrix("        os: [ubuntu-latest, ubuntu-24.04-arm]\n        go: ['1.24']\n        exclude:\n          - os: ubuntu-24.04-arm\n            go: '1.24'\n"), false, "jobs test"},
		"arm excluded for one value": {matrix("        os: [ubuntu-latest, ubuntu-24.04-arm]\n        go: ['1.24', '1.25']\n        exclude:\n          - os: ubuntu-24.04-arm\n            go: '1.24'\n"), true, ""},
		"an exclude that matches no": {matrix("        os: [ubuntu-latest, ubuntu-24.04-arm]\n        exclude:\n          - os: ubuntu-24.04-arm\n            go: '1.24'\n"), true, ""},
		"a label set as a value":     {matrix("        os:\n          - [self-hosted, x64]\n          - [self-hosted, arm64]\n"), true, ""},
		"a key the matrix lacks":     {matrix("        runner: [ubuntu-24.04-arm]\n"), false, saysUnread},
		"a matrix from fromJSON":     {matrix("        os: ${{ fromJSON(inputs.os) }}\n"), false, saysUnread},
		"a whole matrix expression":  {pushed("  test:\n    strategy:\n      matrix: ${{ fromJSON(inputs.matrix) }}\n    runs-on: ${{ matrix.os }}\n    steps:\n      - run: make test\n"), false, saysUnread},
		"no matrix":                  {pushed("  test:\n    runs-on: ${{ matrix.os }}\n    steps:\n      - run: make test\n"), false, saysUnread},
		"an unknown exclude":         {matrix("        os: [ubuntu-latest, ubuntu-24.04-arm]\n        exclude: ${{ fromJSON(inputs.exclude) }}\n"), false, saysUnread},
		"an unknown include":         {matrix("        os: [ubuntu-latest, ubuntu-24.04-arm]\n        include: ${{ fromJSON(inputs.include) }}\n"), true, ""},
		"another key unknown":        {matrix("        os: [ubuntu-latest, ubuntu-24.04-arm]\n        go: ${{ fromJSON(inputs.go) }}\n"), true, ""},

		"a field of a matrix value":           {runsOn("${{ matrix.platform.runner }}", platforms), true, ""},
		"a field with no arm value":           {runsOn("${{ matrix.platform.runner }}", amd64Platforms), false, "jobs test"},
		"a field added by include":            {runsOn("${{ matrix.platform.runner }}", amd64Platforms+"        include:\n          - platform: {runner: ubuntu-24.04-arm, target: aarch64}\n"), true, ""},
		"a field written as an index":         {runsOn("${{ matrix['platform']['runner'] }}", platforms), true, ""},
		"a field of a value with no such key": {runsOn("${{ matrix.platform.os }}", platforms), false, saysUnread},
		"a field of a plain value":            {runsOn("${{ matrix.os.name }}", "        os: [ubuntu-24.04-arm]\n"), false, saysUnread},
		"a key written as an index":           {runsOn("${{ matrix['os'] }}", "        os: [ubuntu-latest, ubuntu-24.04-arm]\n"), true, ""},
		"an index with no arm value":          {runsOn("${{ matrix['os'] }}", "        os: [ubuntu-latest]\n"), false, "jobs test"},
	}
	for name, c := range cases {
		got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: c.text})
		expectArm64(t, name, got, c.arm, c.mention)
	}
}

func TestArm64RunnerAsksOnlyOneStepRunningJobToRunOnArm64(t *testing.T) {
	text := pushed(`  lint:
    runs-on: ubuntu-latest
    steps:
      - run: make lint
  test:
    runs-on: ubuntu-24.04-arm
    steps:
      - run: make test
`)
	expectArm64(t, "one job on arm64", runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: text}), true, "")

	stepless := pushed(`  label:
    runs-on: ubuntu-24.04-arm
    steps: []
  test:
    runs-on: ubuntu-latest
    steps:
      - run: make test
`)
	expectArm64(t, "an arm64 job that runs no step", runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: stepless}), false, "jobs test")

	mixed := pushed(`  call:
    uses: ./.github/workflows/test.yml
  test:
    runs-on: ubuntu-latest
    steps:
      - run: make test
`)
	got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: mixed})
	expectArm64(t, "a reusable call beside an amd64 job", got, false, "jobs test")
	if len(got) == 1 && strings.Contains(got[0].Message, "call") {
		t.Errorf("message %q names the reusable call, which is not judged here", got[0].Message)
	}
}

// An arm64 job allowed to fail does not count: its failure would be hidden, so arm64 would not
// be tested.
func TestArm64RunnerDoesNotCountAnArm64JobThatMayFailUnseen(t *testing.T) {
	job := func(continueOnError string) string {
		return pushed("  test:\n    strategy:\n      matrix:\n        runner: [ubuntu-24.04, ubuntu-24.04-arm]\n    runs-on: ${{ matrix.runner }}\n" +
			continueOnError + "    steps:\n      - run: make test\n")
	}
	cases := map[string]struct {
		text string
		arm  bool
	}{
		"no continue-on-error":               {job(""), true},
		"continue-on-error false":            {job("    continue-on-error: false\n"), true},
		"continue-on-error true":             {job("    continue-on-error: true\n"), false},
		"continue-on-error from the matrix":  {job("    continue-on-error: ${{ matrix.runner == 'ubuntu-24.04-arm' }}\n"), false},
		"continue-on-error from an input":    {job("    continue-on-error: ${{ inputs.experimental }}\n"), false},
		"continue-on-error on another job":   {job("") + "  lint:\n    runs-on: ubuntu-latest\n    continue-on-error: true\n    steps:\n      - run: make lint\n", true},
		"an arm64 job that may fail, beside": {job("    continue-on-error: true\n") + "  build:\n    runs-on: ubuntu-24.04-arm\n    steps:\n      - run: make\n", true},
	}
	for name, c := range cases {
		got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: c.text})
		expectArm64(t, name, got, c.arm, "job test runs on arm64 but has "+saysContinuing)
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
