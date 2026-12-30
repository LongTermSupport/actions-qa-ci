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
	saysNone       = "does not run on arm64"
	saysUnread     = "could not be read"
	saysContinuing = "continue-on-error"
	saysHidden     = "its failure there is hidden"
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
      - uses: golangci/golangci-lint-action@4afd733a84b1f43292c63897423277bb7f4313a9
`)
	greenDocsOnly = pushed(`  note:
    runs-on: ubuntu-latest
    steps: []
`)
	greenReusableOnly = pushed(`  call:
    uses: ./.github/workflows/test.yml
`)
	redScheduleOnly = `on:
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
	redUbuntuSingle = pushed(`  test:
    runs-on: ubuntu-latest
    steps:
      - run: go test ./...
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
		{"a schedule only", redScheduleOnly, false, "job sweep"},
		{"ubuntu-latest only", redUbuntuSingle, false, "job test"},
		{"self-hosted with no arch label", redSelfHostedNoArch, false, "job test"},
		{"a matrix with the arm entry excluded", redArmExcluded, false, "job test"},
		{"an unresolvable fromJSON runner", redFromJSON, false, saysUnread},
	}
	for _, fixture := range fixtures {
		got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: fixture.text})
		expectArm64(t, fixture.name, got, fixture.arm, fixture.mention)
	}
}

func TestArm64RunnerReportsEachJobAtItsOwnKeyNamingTheJobAndTheFix(t *testing.T) {
	got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: redUbuntuOnly})
	if len(got) != 2 {
		t.Fatalf("findings %v, want one for each of the two jobs", got)
	}
	for i, want := range []struct {
		job  string
		line int
	}{{"test", 4}, {"lint", 8}} {
		f := got[i]
		if f.Line != want.line || f.Col != 3 {
			t.Errorf("%s: at %d:%d, want %d:3 (the job's own key)", want.job, f.Line, f.Col, want.line)
		}
		for _, mention := range []string{"job " + want.job + " ", "ubuntu-24.04-arm", firstparty.Arm64Runner, record.Path, "this path and this job"} {
			if !strings.Contains(f.Message, mention) {
				t.Errorf("%s: message %q lacks %q", want.job, f.Message, mention)
			}
		}
		if strings.Contains(f.Message, saysUnread) || strings.Contains(f.Message, saysContinuing) {
			t.Errorf("%s: message %q speaks of a runner it read, or of continue-on-error it does not have", want.job, f.Message)
		}
	}
}

func TestArm64RunnerSaysWhichJobsRunnerCannotBeRead(t *testing.T) {
	got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: redFromJSON})
	expectArm64(t, "fromJSON", got, false, "runner could not be read")
	if len(got) == 1 && !strings.Contains(got[0].Message, "exception") {
		t.Errorf("message %q does not say that an exception declares it", got[0].Message)
	}
}

// Every workflow is judged whatever starts it, scheduled and manual ones included, except one only
// another workflow calls (its runner comes from the caller) and one with nothing to judge.
func TestArm64RunnerJudgesEveryWorkflowButOneOnlyAnotherCalls(t *testing.T) {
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
		"workflow_dispatch":      {"on: workflow_dispatch\n", true},
		"release":                {"on:\n  release:\n    types: [published]\n", true},
		"schedule and dispatch":  {"on:\n  schedule:\n    - cron: \"5 4 * * *\"\n  workflow_dispatch:\n", true},
		"workflow_run":           {"on:\n  workflow_run:\n    workflows: [CI]\n", true},
		"called and dispatched":  {"on:\n  workflow_call:\n  workflow_dispatch:\n", true},
		"workflow_call only":     {"on: workflow_call\n", false},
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
		expectArm64(t, name, got, !c.fires, "job test")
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
		"macos-15-intel":                      {"macos-15-intel", false, "job test"},
		"macos-14-large":                      {"macos-14-large", false, "job test"},
		"macos-latest-large":                  {"macos-latest-large", false, "job test"},
		"macos-13":                            {"macos-13", false, "job test"},
		"ubuntu-latest":                       {"ubuntu-latest", false, "job test"},
		"windows-latest":                      {"windows-latest", false, "job test"},
		"a label that merely holds arm":       {"armada-builder", false, "job test"},
		"self-hosted alone":                   {"self-hosted", false, "job test"},
		"self-hosted aarch64":                 {"[self-hosted, aarch64]", true, ""},
		"self-hosted arm64":                   {"[self-hosted, linux, arm64]", true, ""},
		"self-hosted x64":                     {"[self-hosted, linux, x64]", false, "job test"},
		"a group with an arm64 label":         {"{group: builders, labels: [self-hosted, ARM64]}", true, ""},
		"a group with no arch label":          {"{group: builders, labels: self-hosted}", false, "job test"},
		"a group with no labels":              {"{group: builders}", false, "job test"},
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
		"no arm value":               {matrix("        os: [ubuntu-latest, windows-latest]\n"), false, "job test"},
		"arm added by include":       {matrix("        os: [ubuntu-latest]\n        include:\n          - os: ubuntu-24.04-arm\n"), true, ""},
		"include alone":              {matrix("        include:\n          - os: macos-15\n          - os: ubuntu-latest\n"), true, ""},
		"arm excluded with its pair": {matrix("        os: [ubuntu-latest, ubuntu-24.04-arm]\n        go: ['1.24']\n        exclude:\n          - os: ubuntu-24.04-arm\n            go: '1.24'\n"), false, "job test"},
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
		"a field with no arm value":           {runsOn("${{ matrix.platform.runner }}", amd64Platforms), false, "job test"},
		"a field added by include":            {runsOn("${{ matrix.platform.runner }}", amd64Platforms+"        include:\n          - platform: {runner: ubuntu-24.04-arm, target: aarch64}\n"), true, ""},
		"a field written as an index":         {runsOn("${{ matrix['platform']['runner'] }}", platforms), true, ""},
		"a field of a value with no such key": {runsOn("${{ matrix.platform.os }}", platforms), false, saysUnread},
		"a field of a plain value":            {runsOn("${{ matrix.os.name }}", "        os: [ubuntu-24.04-arm]\n"), false, saysUnread},
		"a key written as an index":           {runsOn("${{ matrix['os'] }}", "        os: [ubuntu-latest, ubuntu-24.04-arm]\n"), true, ""},
		"an index with no arm value":          {runsOn("${{ matrix['os'] }}", "        os: [ubuntu-latest]\n"), false, "job test"},
	}
	for name, c := range cases {
		got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: c.text})
		expectArm64(t, name, got, c.arm, c.mention)
	}
}

func TestArm64RunnerAsksEveryStepRunningJobToRunOnArm64(t *testing.T) {
	text := pushed(`  lint:
    runs-on: ubuntu-latest
    steps:
      - run: make lint
  test:
    runs-on: ubuntu-24.04-arm
    steps:
      - run: make test
`)
	got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: text})
	expectArm64(t, "one job on arm64 and one not", got, false, "job lint")
	if len(got) == 1 && strings.Contains(got[0].Message, "job test") {
		t.Errorf("message %q names the job that does run on arm64", got[0].Message)
	}

	both := pushed(`  lint:
    runs-on: ubuntu-24.04-arm
    steps:
      - run: make lint
  test:
    runs-on: ubuntu-24.04-arm
    steps:
      - run: make test
`)
	expectArm64(t, "both jobs on arm64", runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: both}), true, "")

	stepless := pushed(`  label:
    runs-on: ubuntu-24.04-arm
    steps: []
  test:
    runs-on: ubuntu-latest
    steps:
      - run: make test
`)
	expectArm64(t, "an arm64 job that runs no step", runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: stepless}), false, "job test")

	mixed := pushed(`  call:
    uses: ./.github/workflows/test.yml
  test:
    runs-on: ubuntu-latest
    steps:
      - run: make test
`)
	got = runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: mixed})
	expectArm64(t, "a reusable call beside an amd64 job", got, false, "job test")
	if len(got) == 1 && strings.Contains(got[0].Message, "job call") {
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
		"continue-on-error on another job":   {job("") + "  call:\n    uses: ./.github/workflows/lint.yml\n    continue-on-error: true\n", true},
		"an arm64 job that may fail, beside": {job("    continue-on-error: true\n") + "  build:\n    runs-on: ubuntu-24.04-arm\n    steps:\n      - run: make\n", false},
	}
	for name, c := range cases {
		got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: c.text})
		expectArm64(t, name, got, c.arm, saysHidden)
	}
}

// A continue-on-error read from the matrix is read for each combination, with the runner of that
// combination: the job counts when an arm64 combination fails visibly.
func TestArm64RunnerReadsAMatrixContinueOnErrorForEachCombination(t *testing.T) {
	job := func(matrix, continueOnError string) string {
		return pushed("  test:\n    strategy:\n      matrix:\n" + matrix + "    runs-on: ${{ matrix.runner }}\n" +
			"    continue-on-error: " + continueOnError + "\n    steps:\n      - run: make test\n")
	}
	both := "        runner: [ubuntu-24.04, ubuntu-24.04-arm]\n"
	cases := map[string]struct {
		text string
		arm  bool
	}{
		"an amd64 nightly leg may fail": {job(both+"        toolchain: [stable]\n        experimental: [false]\n        include:\n          - {runner: ubuntu-24.04, toolchain: nightly, experimental: true}\n", "${{ matrix.experimental }}"), true},
		"the arm64 leg may fail":        {job(both+"        include:\n          - {runner: ubuntu-24.04-arm, experimental: true}\n", "${{ matrix.experimental }}"), false},
		"every leg may fail":            {job(both+"        experimental: [true]\n", "${{ matrix.experimental }}"), false},
		"the key is on no leg":          {job(both, "${{ matrix.experimental }}"), true},
		"the key on an unknown include": {job(both+"        include: ${{ fromJSON(inputs.include) }}\n", "${{ matrix.experimental }}"), false},
		"the key has unknown values":    {job(both+"        experimental: ${{ fromJSON(inputs.experimental) }}\n", "${{ matrix.experimental }}"), false},
		"a written index":               {job(both+"        experimental: [false]\n", "${{ matrix['experimental'] }}"), true},
		"another expression":            {job(both+"        experimental: [false]\n", "${{ !matrix.experimental }}"), false},
	}
	for name, c := range cases {
		got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: c.text})
		expectArm64(t, name, got, c.arm, saysHidden)
	}
}

// A step that may fail unseen hides an arm64 failure as the job's continue-on-error does: an arm64
// job counts only when one of its steps that run code fails visibly.
func TestArm64RunnerReadsTheContinueOnErrorOfTheStepsThatRunCode(t *testing.T) {
	job := func(steps string) string {
		return pushed("  test:\n    strategy:\n      matrix:\n        runner: [ubuntu-24.04, ubuntu-24.04-arm]\n        flaky: [false]\n" +
			"    runs-on: ${{ matrix.runner }}\n    steps:\n" + steps)
	}
	cases := map[string]struct {
		text string
		arm  bool
	}{
		"the only step may fail": {job("      - run: make test\n        continue-on-error: true\n"), false},
		"every step may fail":    {job("      - uses: actions/setup-go@0aaccfd150d50ccaeb58ebd88d36e91967a5f35b\n        continue-on-error: true\n      - run: make test\n        continue-on-error: true\n"), false},
		"one step fails visibly": {job("      - run: make lint\n      - run: make test\n        continue-on-error: true\n"), true},
		"only preparation fails visibly": {job("      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1\n" +
			"      - uses: actions/setup-go@0aaccfd150d50ccaeb58ebd88d36e91967a5f35b\n      - uses: actions/cache@0400d5f644dc74513175e3cd8d07132dd4860809\n" +
			"      - uses: actions/cache/restore@0400d5f644dc74513175e3cd8d07132dd4860809\n      - uses: Actions/Upload-Artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9\n" +
			"      - uses: actions/download-artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9\n      - run: make test\n        continue-on-error: true\n"), false},
		"preparation alone": {job("      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1\n"), false},
		"an action beyond preparation fails visibly": {job("      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1\n" +
			"      - uses: golangci/golangci-lint-action@4afd733a84b1f43292c63897423277bb7f4313a9\n      - run: make test\n        continue-on-error: true\n"), true},
		"a look-alike of preparation fails visibly": {job("      - uses: someone/actions-checkout@3d3c42e5aac5ba805825da76410c181273ba90b1\n      - run: make test\n        continue-on-error: true\n"), true},
		"a step false":                     {job("      - run: make test\n        continue-on-error: false\n"), true},
		"a step from a false matrix key":   {job("      - run: make test\n        continue-on-error: ${{ matrix.flaky }}\n"), true},
		"a step from an expression":        {job("      - run: make test\n        continue-on-error: ${{ inputs.flaky }}\n"), false},
		"a visible step that runs no code": {job("      - name: note\n      - run: make test\n        continue-on-error: true\n"), false},
	}
	for name, c := range cases {
		got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: c.text})
		expectArm64(t, name, got, c.arm, saysHidden)
	}
}

// A matrix value that is a list, written where one label goes, stands for its labels; one that is
// neither a label nor a list of labels cannot be read.
func TestArm64RunnerExpandsAListMatrixValueWrittenAsOneLabel(t *testing.T) {
	job := func(values, runsOn string) string {
		return pushed("  test:\n    strategy:\n      matrix:\n        l: " + values + "\n    runs-on: " + runsOn + "\n    steps:\n      - run: make test\n")
	}
	cases := map[string]struct {
		text    string
		arm     bool
		mention string
	}{
		"a list label":                 {job("[[self-hosted, arm64]]", "[\"${{ matrix.l }}\"]"), true, ""},
		"a list label beside another":  {job("[[linux, arm64]]", "[self-hosted, \"${{ matrix.l }}\"]"), true, ""},
		"a group label":                {job("[[self-hosted, arm64]]", "{group: builders, labels: \"${{ matrix.l }}\"}"), true, ""},
		"a group list label":           {job("[[self-hosted, arm64]]", "{group: builders, labels: [\"${{ matrix.l }}\"]}"), true, ""},
		"a list of no arm64 label":     {job("[[self-hosted, x64]]", "[\"${{ matrix.l }}\"]"), false, "job test"},
		"a mapping as a label":         {job("[{arch: arm64}]", "[\"${{ matrix.l }}\"]"), false, saysUnread},
		"a nested list as a label":     {job("[[[arm64]]]", "[\"${{ matrix.l }}\"]"), false, saysUnread},
		"a mapping in a group's label": {job("[{arch: arm64}]", "{group: builders, labels: \"${{ matrix.l }}\"}"), false, saysUnread},
	}
	for name, c := range cases {
		got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: c.text})
		expectArm64(t, name, got, c.arm, c.mention)
	}
}

// A self-hosted runner counts only through its architecture label: a hosted label's shape on a
// self-hosted runner says nothing about its architecture.
func TestArm64RunnerCountsASelfHostedRunnerOnlyByItsArchitectureLabel(t *testing.T) {
	cases := map[string]struct {
		runsOn string
		arm    bool
	}{
		"a self-hosted -arm label":            {"[self-hosted, my-arm]", false},
		"a self-hosted macos label":           {"[self-hosted, macos-14]", false},
		"a self-hosted xlarge label":          {"[Self-Hosted, macos-14-xlarge]", false},
		"a self-hosted arm64 label":           {"[self-hosted, my-arm, arm64]", true},
		"a self-hosted group -arm label":      {"{group: builders, labels: [self-hosted, linux-arm]}", false},
		"a hosted group -arm label":           {"{group: larger, labels: [ubuntu-24.04-arm]}", true},
		"a hosted list -arm label":            {"[ubuntu-24.04-arm]", true},
		"a self-hosted label from the matrix": {"[self-hosted, \"${{ matrix.arch }}\"]", true},
	}
	for name, c := range cases {
		text := pushed("  test:\n    strategy:\n      matrix:\n        arch: [arm64]\n    runs-on: " + c.runsOn + "\n    steps:\n      - run: make test\n")
		got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: text})
		expectArm64(t, name, got, c.arm, "job test")
	}
}

// GitHub's own example of include: each include is matched against the original combinations
// alone, is added to each it changes no original value of (overwriting what an earlier include
// added), and is a combination of its own when it fits none, even beside one an earlier include
// made just like it.
func TestTheMatrixExpandsAsGitHubsDocumentedExample(t *testing.T) {
	job := `strategy:
  matrix:
    fruit: [apple, pear]
    animal: [cat, dog]
    include:
      - color: green
      - color: pink
        animal: cat
      - fruit: apple
        shape: circle
      - fruit: banana
      - fruit: banana
        animal: cat
`
	got, complete, err := firstparty.MatrixCombinations(job)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"animal=cat,color=pink,fruit=apple,shape=circle",
		"animal=cat,color=pink,fruit=pear",
		"animal=cat,fruit=banana",
		"animal=dog,color=green,fruit=apple,shape=circle",
		"animal=dog,color=green,fruit=pear",
		"fruit=banana",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") || !complete {
		t.Errorf("combinations (complete %v):\n%s\nwant (complete):\n%s", complete, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestTheMatrixExpansionKnowsWhatItCannotRead(t *testing.T) {
	cases := map[string]struct {
		matrix   string
		want     []string
		complete bool
	}{
		"an absent key is absent": {"    os: [ubuntu-24.04]\n    go: ['1']\n    include:\n      - os: ubuntu-24.04-arm\n      - {os: ubuntu-24.04-arm, go: '2'}\n",
			[]string{"go=1,os=ubuntu-24.04", "go=2,os=ubuntu-24.04-arm", "os=ubuntu-24.04-arm"}, true},
		"an include compared with an unknown value": {"    os: ${{ fromJSON(inputs.os) }}\n    include:\n      - {os: linux, extra: x}\n",
			[]string{"extra=x,os=linux", "os=?"}, false},
		"an unknown include": {"    os: [linux]\n    include: ${{ fromJSON(inputs.include) }}\n",
			[]string{"os=linux"}, false},
		"an include item that is an expression": {"    os: [linux]\n    include:\n      - ${{ fromJSON(inputs.one) }}\n",
			[]string{"os=linux"}, false},
	}
	for name, c := range cases {
		got, complete, err := firstparty.MatrixCombinations("strategy:\n  matrix:\n" + c.matrix)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if strings.Join(got, "\n") != strings.Join(c.want, "\n") || complete != c.complete {
			t.Errorf("%s: combinations %v (complete %v), want %v (complete %v)", name, got, complete, c.want, c.complete)
		}
	}
}

// Includes that fit no original combination each make their own, so one never overwrites another.
func TestArm64RunnerKeepsEachStandaloneIncludeAsItsOwnCombination(t *testing.T) {
	matrix := func(body, runsOn string) string {
		return pushed("  test:\n    strategy:\n      matrix:\n" + body + "    runs-on: " + runsOn +
			"\n    continue-on-error: ${{ matrix.experimental }}\n    steps:\n      - run: make test\n")
	}
	cases := map[string]struct {
		text    string
		arm     bool
		mention string
	}{
		"a plain arm64 include, then an experimental one": {matrix("        os: [ubuntu-24.04]\n        include:\n          - os: ubuntu-24.04-arm\n          - {os: ubuntu-24.04-arm, experimental: true}\n", "${{ matrix.os }}"), true, ""},
		"an experimental arm64 include, then a plain one": {matrix("        os: [ubuntu-24.04]\n        include:\n          - {os: ubuntu-24.04-arm, experimental: true}\n          - os: ubuntu-24.04-arm\n", "${{ matrix.os }}"), true, ""},
		"a second include with another runner":            {matrix("        os: [linux]\n        runner: [ubuntu-24.04]\n        include:\n          - {os: other, runner: ubuntu-24.04-arm}\n          - {os: other, runner: ubuntu-24.04}\n", "${{ matrix.runner }}"), true, ""},
		"an absent experimental key is false":             {matrix("        os: [ubuntu-24.04]\n        go: ['1']\n        include:\n          - os: ubuntu-24.04-arm\n          - {os: ubuntu-24.04-arm, go: '2'}\n", "${{ matrix.os }}"), true, ""},
		"only an experimental arm64 include":              {matrix("        os: [ubuntu-24.04]\n        include:\n          - {os: ubuntu-24.04-arm, experimental: true}\n", "${{ matrix.os }}"), false, saysHidden},
		"an unknown include beside amd64":                 {matrix("        os: [ubuntu-24.04]\n        include: ${{ fromJSON(inputs.include) }}\n", "${{ matrix.os }}"), false, "runner could not be read"},
		"an include item that is an expression":           {matrix("        os: [ubuntu-24.04]\n        include:\n          - ${{ fromJSON(inputs.one) }}\n", "${{ matrix.os }}"), false, "runner could not be read"},
	}
	for name, c := range cases {
		got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: c.text})
		expectArm64(t, name, got, c.arm, c.mention)
	}
}

// An include merges into every combination whose original values it matches, and may overwrite a
// value an earlier include added, as GitHub expands it.
func TestArm64RunnerFollowsAnIncludeThatOverwritesAnEarlierOne(t *testing.T) {
	matrix := func(includes string) string {
		return pushed("  test:\n    strategy:\n      matrix:\n        os: [linux]\n        include:\n" + includes +
			"    runs-on: ${{ matrix.runner }}\n    steps:\n      - run: make test\n")
	}
	cases := map[string]struct {
		text string
		arm  bool
	}{
		"arm64 overwritten by amd64": {matrix("          - {os: linux, runner: ubuntu-24.04-arm}\n          - {os: linux, runner: ubuntu-24.04}\n"), false},
		"amd64 overwritten by arm64": {matrix("          - {os: linux, runner: ubuntu-24.04}\n          - {os: linux, runner: ubuntu-24.04-arm}\n"), true},
		"a second combination":       {matrix("          - {os: linux, runner: ubuntu-24.04}\n          - {os: windows, runner: windows-11-arm}\n"), true},
	}
	for name, c := range cases {
		got := runRule(t, firstparty.CheckArm64Runner, map[string]string{workflow: c.text})
		expectArm64(t, name, got, c.arm, "job test")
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
