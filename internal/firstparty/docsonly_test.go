package firstparty_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/finding"
	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
	"github.com/LongTermSupport/actions-qa-ci/internal/gitindex/gitindextest"
	"github.com/LongTermSupport/actions-qa-ci/internal/record"
)

const (
	inputReason  = "The README is read by the usage test, so a change to it can break the build"
	exemptReason = "The public-safety scan has to see every file a docs-only push publishes"

	// readmeIsAnInput leaves documentation out and takes the README back in, because a test
	// reads it.
	readmeIsAnInput = "on:\n  push:\n    branches: [main]\n    paths: ['%%', '!%%.md', '!docs/%%', 'README.md']\n" + oneJob

	// scanEveryPush has no paths filter: it must see every push.
	scanEveryPush = "on:\n  push:\n    branches: [main]\n" + oneJob

	inputRecord  = "version: 1\ndocsOnly:\n  inputs:\n    - path: README.md\n      reason: " + inputReason + "\n"
	exemptRecord = "version: 1\ndocsOnly:\n  exempt:\n    - workflow: .github/workflows/ci.yml\n      reason: " + exemptReason + "\n"
)

// docsOnlyRecordCheck writes the files, makes them all tracked, and runs the docsOnlyPush check
// on the project record.
func docsOnlyRecordCheck(t *testing.T, files map[string]string) []finding.Finding {
	t.Helper()

	expanded := map[string]string{}
	var tracked []string
	for name, text := range files {
		expanded[name] = globs(text)
		tracked = append(tracked, name)
	}
	inTree(t, expanded)
	gitindextest.Write(t, ".", gitindextest.Files(tracked...)...)

	got, err := firstparty.CheckDocsOnlyPush(everything)(record.Path)
	if err != nil {
		t.Fatalf("check failed: %v", err)
	}
	for _, f := range got {
		if f.ID != firstparty.DocsOnlyPush || f.Path != record.Path {
			t.Errorf("finding %+v is not a %s finding at the record", f, firstparty.DocsOnlyPush)
		}
		if err := f.Validate(); err != nil {
			t.Errorf("finding %+v is not valid: %v", f, err)
		}
	}

	return got
}

func TestDocsOnlyInputsDiscriminate(t *testing.T) {
	red := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: readmeIsAnInput})
	if len(red) != 1 || !strings.Contains(red[0].Message, "README.md") || !strings.Contains(red[0].Message, "docsOnly.inputs") {
		t.Errorf("a filter taking README.md back in, with no input declared: %v, want one finding naming README.md and docsOnly.inputs", red)
	}

	green := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: readmeIsAnInput, record.Path: inputRecord})
	if len(green) != 0 {
		t.Errorf("with README.md declared an input: %v, want none", green)
	}

	stillDocs := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: redDocsOnly, record.Path: inputRecord})
	if len(stillDocs) != 1 || strings.Contains(stillDocs[0].Message, "README.md") || !strings.Contains(stillDocs[0].Message, "docs/guide/install.md") {
		t.Errorf("an input takes out only what it names: %v, want one finding naming the other docs", stillDocs)
	}
}

func TestDocsOnlyExemptDiscriminates(t *testing.T) {
	red := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: scanEveryPush})
	if len(red) != 1 || !strings.Contains(red[0].Message, "docsOnly.exempt") {
		t.Errorf("a workflow with no filter, not exempt: %v, want one finding naming docsOnly.exempt", red)
	}

	green := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: scanEveryPush, record.Path: exemptRecord})
	if len(green) != 0 {
		t.Errorf("with the workflow exempt: %v, want none", green)
	}

	other := strings.ReplaceAll(exemptRecord, "ci.yml", "scan.yml")
	if got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: scanEveryPush, record.Path: other}); len(got) != 1 {
		t.Errorf("with another workflow exempt: %v, want the finding", got)
	}
}

func TestDocsOnlyEntriesThatNameSomethingRealAndNeededAreNoFinding(t *testing.T) {
	both := "version: 1\ndocsOnly:\n  inputs:\n    - path: README.md\n      reason: " + inputReason +
		"\n  exempt:\n    - workflow: .github/workflows/scan.yml\n      reason: " + exemptReason + "\n"
	got := docsOnlyRecordCheck(t, map[string]string{
		record.Path:                  both,
		"README.md":                  "# x\n",
		workflow:                     readmeIsAnInput,
		".github/workflows/scan.yml": scanEveryPush,
	})
	if len(got) != 0 {
		t.Errorf("findings %v, want none", got)
	}
}

func TestADocsOnlyInputThatMatchesNoTrackedFileIsAFinding(t *testing.T) {
	stale := "version: 1\ndocsOnly:\n  inputs:\n    - path: README.md\n      reason: " + inputReason +
		"\n    - path: 'guide/*.md'\n      reason: The guide pages are rendered into the binary by the build step\n"
	got := docsOnlyRecordCheck(t, map[string]string{record.Path: stale, "README.md": "# x\n"})
	if len(got) != 1 || got[0].Line != 6 || !strings.Contains(got[0].Message, "guide/*.md") || !strings.Contains(got[0].Message, "matches no tracked file") {
		t.Errorf("findings %v, want one at line 6 naming the input that matches nothing", got)
	}
}

func TestADocsOnlyExemptWorkflowThatDoesNotExistIsAFinding(t *testing.T) {
	got := docsOnlyRecordCheck(t, map[string]string{record.Path: exemptRecord})
	if len(got) != 1 || got[0].Line != 4 || !strings.Contains(got[0].Message, ".github/workflows/ci.yml") || !strings.Contains(got[0].Message, "no tracked workflow") {
		t.Errorf("findings %v, want one at line 4 naming the missing workflow", got)
	}
}

func TestADocsOnlyExemptWorkflowTheRuleWouldNotReportIsAFinding(t *testing.T) {
	filtered := "on:\n  push:\n    paths-ignore: ['%%.md', 'docs/%%']\n" + oneJob
	got := docsOnlyRecordCheck(t, map[string]string{record.Path: exemptRecord, workflow: filtered})
	if len(got) != 1 || got[0].Line != 4 || !strings.Contains(got[0].Message, "excuses nothing") {
		t.Errorf("findings %v, want one at line 4 saying the exemption excuses nothing", got)
	}
}

func TestADocsOnlyEntryWithoutAReasonIsAnUnjustifiedExceptionFinding(t *testing.T) {
	noReasons := "version: 1\ndocsOnly:\n  inputs:\n    - path: README.md\n  exempt:\n    - workflow: .github/workflows/ci.yml\n      reason: legacy\n"
	path := inRepository(t, noReasons)

	got, err := firstparty.CheckRecord(everythingIsKnown)(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("findings %v, want two", got)
	}
	for i, want := range []struct {
		line    int
		mention string
	}{{4, "reason of docsOnly input 1 (README.md) is missing"}, {6, "reason of docsOnly exempt entry 1 (.github/workflows/ci.yml)"}} {
		f := got[i]
		if f.ID != firstparty.UnjustifiedException || f.Line != want.line || !strings.Contains(f.Message, want.mention) {
			t.Errorf("finding %d = %+v, want %s at line %d mentioning %q", i, f, firstparty.UnjustifiedException, want.line, want.mention)
		}
	}

	justified := inRepository(t, inputRecord)
	if got, err := firstparty.CheckRecord(everythingIsKnown)(justified); err != nil || len(got) != 0 {
		t.Errorf("with a real reason: findings %v, error %v; want none", got, err)
	}
}

// The gate shape: a workflow that runs on every push, whose first job asks actions-qa scope
// whether the change is documentation alone and exports the answer, and whose other jobs need it
// and skip on it. A skipped job reports success, so a required check is met and no run is spent.
const (
	gateHead = `on:
  push:
    branches: [main]
  pull_request:
concurrency:
  group: ci-${{ github.ref }}
  cancel-in-progress: true
jobs:
  changes:
    runs-on: ubuntu-latest
    outputs:
      scope: ${{ steps.gate.outputs.scope }}
    steps:
      - id: gate
        run: git diff --name-only --no-renames "$BASE" "$GITHUB_SHA" | actions-qa scope --event "$EVENT" >> "$GITHUB_OUTPUT"
`
	gatedTest = `  test:
    needs: changes
    if: needs.changes.outputs.scope != 'docs' && !cancelled()
    runs-on: ubuntu-latest
    steps:
      - run: "true"
`
	// gatedRelease needs a gated job, so it is skipped with it.
	gatedRelease = `  release:
    needs: [test]
    runs-on: ubuntu-latest
    steps:
      - run: "true"
`
	greenGate = gateHead + gatedTest + gatedRelease
)

func TestADocsOnlyGateEveryJobSkipsOnIsAccepted(t *testing.T) {
	for id, check := range triggerRules() {
		if got := runRule(t, check, map[string]string{workflow: greenGate}); len(got) != 0 {
			t.Errorf("rule %s on the gate fixture: %v, want none: every job but the gate needs it, or a job that does, and skips on its answer", id, got)
		}
	}
}

func TestAJobTheGateDoesNotSkipIsAFinding(t *testing.T) {
	const run = "    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n"
	cases := map[string]string{
		"no needs and no if":                           "  lint:\n" + run,
		"needs the gate, no if on its answer":          "  lint:\n    needs: changes\n    if: github.ref == 'refs/heads/main'\n" + run,
		"an if on the answer without needing the gate": "  lint:\n    if: needs.changes.outputs.scope != 'docs' && !cancelled()\n" + run,
		"needs a gated job but runs always":            "  lint:\n    needs: test\n    if: always()\n" + run,
		"needs a gated job but runs unless it failed":  "  lint:\n    needs: test\n    if: ${{ !failure() }}\n" + run,
	}

	for name, job := range cases {
		got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: greenGate + job})
		if len(got) != 1 || got[0].Line != 27 || !strings.Contains(got[0].Message, "lint") || !strings.Contains(got[0].Message, "needs.changes.outputs.scope") {
			t.Errorf("%s: findings %v, want one at line 27 naming lint and the gate's answer", name, got)
		}
	}
}

func TestASkippedReusableCallerOrMatrixJobIsAFinding(t *testing.T) {
	const call = "    uses: example/repo/.github/workflows/reusable.yml@0123456789abcdef0123456789abcdef01234567\n"
	cases := map[string]string{
		"a call that skips on the gate":                 "  test:\n    needs: changes\n    if: needs.changes.outputs.scope != 'docs' && !cancelled()\n" + call,
		"a call that needs a skipped job":               "  test:\n    needs: changes\n    if: needs.changes.outputs.scope != 'docs' && !cancelled()\n    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n  caller:\n    needs: test\n" + call,
		"a matrix job with no name":                     "  test:\n    needs: changes\n    if: needs.changes.outputs.scope != 'docs' && !cancelled()\n    strategy:\n      matrix:\n        os: [a, b]\n    runs-on: ${{ matrix.os }}\n    steps:\n      - run: \"true\"\n",
		"a call that passes the answer and skips on it": "  test:\n    needs: changes\n    if: needs.changes.outputs.scope != 'docs' && !cancelled()\n    with:\n      scope: ${{ needs.changes.outputs.scope }}\n" + call,
		"a matrix job named from its matrix":            "  test:\n    needs: changes\n    if: needs.changes.outputs.scope != 'docs' && !cancelled()\n    name: test (${{ matrix.os }})\n    strategy:\n      matrix:\n        os: [a, b]\n    runs-on: ${{ matrix.os }}\n    steps:\n      - run: \"true\"\n",
	}
	for name, text := range cases {
		got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: gateHead + text})
		if len(got) != 1 || !strings.Contains(got[0].Message, "reports no check of its own") {
			t.Errorf("%s: findings %v, want one saying a skipped job reports no check of its own", name, got)
		}
	}
}

// Issue 71: branch protection measures the pull_request event, so a gate judged only on a
// push that the filter already keeps docs off would leave a skipped matrix check unjudged.
const filteredPushGateHead = `on:
  push:
    branches: [main]
    paths: ['**', '!**.md', '!docs/**', '**/CLAUDE.md', '**/AGENTS.md']
  pull_request:
` + `concurrency:
  group: ci-${{ github.ref }}
  cancel-in-progress: true
jobs:
  changes:
    runs-on: ubuntu-latest
    outputs:
      scope: ${{ steps.gate.outputs.scope }}
    steps:
      - id: gate
        run: git diff --name-only --no-renames "$BASE" "$GITHUB_SHA" | actions-qa scope --event "$EVENT" >> "$GITHUB_OUTPUT"
`

func TestAPullRequestGateIsJudgedWhenOnlyThePushIsFiltered(t *testing.T) {
	const matrixJob = "  test:\n    needs: changes\n    if: needs.changes.outputs.scope != 'docs' && !cancelled()\n    strategy:\n      matrix:\n        os: [a, b]\n    runs-on: ${{ matrix.os }}\n    steps:\n      - run: \"true\"\n"
	got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: filteredPushGateHead + matrixJob})
	if len(got) != 1 || !strings.Contains(got[0].Message, "reports no check of its own") {
		t.Errorf("a gated matrix job under a filtered push: findings %v, want one saying a skipped job reports no check of its own", got)
	}

	const named = "  test:\n    needs: changes\n    if: needs.changes.outputs.scope != 'docs' && !cancelled()\n    name: test (${{ matrix.os }})\n    strategy:\n      matrix:\n        os: [a, b]\n    runs-on: ${{ matrix.os }}\n    steps:\n      - run: \"true\"\n"
	got = runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: filteredPushGateHead + named})
	if len(got) != 1 {
		t.Errorf("a named matrix job under a filtered push: findings %v, want the one the push-triggered gate gives", got)
	}

	got = runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: filteredPushGateHead + gatedTest + gatedRelease})
	if len(got) != 0 {
		t.Errorf("a gated plain job under a filtered push: findings %v, want none", got)
	}
}

func TestAFilteredPushWithNoGateIsNotJudgedForItsPullRequest(t *testing.T) {
	text := "on:\n  push:\n    paths: ['**', '!**.md', '!docs/**', '**/CLAUDE.md', '**/AGENTS.md']\n  pull_request:\njobs:\n  test:\n    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n"
	if got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: text}); len(got) != 0 {
		t.Errorf("no gate, filtered push, unfiltered pull_request: findings %v, want none (the default events stay push)", got)
	}
}

func TestAPullRequestFilterThatLeavesDocsOutIsNotJudgedForItsGate(t *testing.T) {
	const matrixJob = "  test:\n    needs: changes\n    if: needs.changes.outputs.scope != 'docs' && !cancelled()\n    strategy:\n      matrix:\n        os: [a, b]\n    runs-on: ${{ matrix.os }}\n    steps:\n      - run: \"true\"\n"
	text := strings.Replace(filteredPushGateHead, "  pull_request:\n", "  pull_request:\n    paths: ['**', '!**.md', '!docs/**', '**/CLAUDE.md', '**/AGENTS.md']\n", 1) + matrixJob
	if got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: text}); len(got) != 0 {
		t.Errorf("a pull_request that docs do not start: findings %v, want none (the workflow does not run for a docs-only change)", got)
	}
}

func TestATagsOnlyPushWithAGatedMatrixJobOnPullRequestIsAFinding(t *testing.T) {
	const matrixJob = "  test:\n    needs: changes\n    if: needs.changes.outputs.scope != 'docs' && !cancelled()\n    strategy:\n      matrix:\n        os: [a, b]\n    runs-on: ${{ matrix.os }}\n    steps:\n      - run: \"true\"\n"
	text := strings.Replace(filteredPushGateHead, "    branches: [main]\n    paths: ['**', '!**.md', '!docs/**', '**/CLAUDE.md', '**/AGENTS.md']\n", "    tags: ['v*']\n", 1) + matrixJob
	got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: text})
	if len(got) != 1 || !strings.Contains(got[0].Message, "reports no check of its own") {
		t.Errorf("tags-only push, gated matrix job on pull_request: findings %v, want one saying a skipped job reports no check of its own", got)
	}
}

func TestACallerThatDoesNotPassTheAnswerIsAFindingAndAFixedNameMatrixIsNot(t *testing.T) {
	const call = "    uses: example/repo/.github/workflows/reusable.yml@0123456789abcdef0123456789abcdef01234567\n"
	got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: gateHead + "  test:\n    needs: changes\n" + call})
	if len(got) != 2 {
		t.Errorf("a caller with no with: : findings %v, want the gate never consulted and the caller running", got)
	}

	fixed := gateHead + "  test:\n    needs: changes\n    if: needs.changes.outputs.scope != 'docs' && !cancelled()\n    name: fixed\n    strategy:\n      matrix:\n        os: [a, b]\n    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n"
	if got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: fixed}); len(got) != 0 {
		t.Errorf("a matrix job with a fixed name: %v, want none", got)
	}
}

func TestACallerThatPassesTheAnswerIsAccepted(t *testing.T) {
	text := gateHead + "  test:\n    needs: changes\n    uses: example/repo/.github/workflows/reusable.yml@0123456789abcdef0123456789abcdef01234567\n    with:\n      scope: ${{ needs.changes.outputs.scope }}\n"
	for id, check := range triggerRules() {
		if got := runRule(t, check, map[string]string{workflow: text}); len(got) != 0 {
			t.Errorf("rule %s: %v, want none: the call runs and the workflow it calls reads the answer", id, got)
		}
	}
}

// A job that reads the gate's answer in its own env, run or step conditions decides what a docs-only
// change runs: the repository-wide defences (record, suppression, summary, docs, ci) judge pages and
// the generated summary that docs/** hides from a Go-only run.
func TestAJobThatReadsTheAnswerItselfIsAccepted(t *testing.T) {
	cases := map[string]string{
		"in env and run": "  defences:\n    needs: changes\n    runs-on: ubuntu-latest\n    env:\n      SCOPE: ${{ needs.changes.outputs.scope }}\n    steps:\n      - run: |\n          if [ \"$SCOPE\" = docs ]; then go tool go-qa run -t docs; else go tool go-qa run; fi\n",
		"in a step if":   "  defences:\n    needs: changes\n    runs-on: ubuntu-latest\n    steps:\n      - run: go tool go-qa run -t docs\n      - if: needs.changes.outputs.scope != 'docs' && !cancelled()\n        run: go tool go-qa run\n",
	}
	for name, job := range cases {
		for id, check := range triggerRules() {
			if got := runRule(t, check, map[string]string{workflow: gateHead + job}); len(got) != 0 {
				t.Errorf("%s: rule %s: %v, want none: the job reads the answer and decides for itself", name, id, got)
			}
		}
	}
}

func TestAGateAloneInARepositoryWithDefencePagesIsAFinding(t *testing.T) {
	files := map[string]string{
		workflow:             greenGate,
		"docs/defences/x.md": "# x\n",
	}
	expanded := map[string]string{}
	var tracked []string
	for name, text := range files {
		expanded[name] = globs(text)
		tracked = append(tracked, name)
	}
	inTree(t, expanded)
	gitindextest.Write(t, ".", gitindextest.Files(tracked...)...)

	got, err := firstparty.CheckDocsOnlyPush(everything)(workflow)
	if err != nil {
		t.Fatalf("check failed: %v", err)
	}
	if len(got) != 1 || !strings.Contains(got[0].Message, "docs/defences") || !strings.Contains(got[0].Message, "-t record") {
		t.Errorf("findings %v, want one saying the gate alone skips the defences that judge docs/defences pages, naming the stages to run", got)
	}
}

func TestAGateAloneWithNoDefencePagesOrWithAnotherFindingIsNotTheDefencePagesFinding(t *testing.T) {
	got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: greenGate, "docs/guide.md": "# g\n"})
	if len(got) != 0 {
		t.Errorf("a gate alone with no docs/defences page: findings %v, want none", got)
	}

	const call = "    uses: example/repo/.github/workflows/reusable.yml@0123456789abcdef0123456789abcdef01234567\n"
	files := map[string]string{
		workflow:             gateHead + "  test:\n    needs: changes\n    if: needs.changes.outputs.scope != 'docs' && !cancelled()\n" + call,
		"docs/defences/x.md": "# x\n",
	}
	got = runRule(t, firstparty.CheckDocsOnlyPush(everything), files)
	if len(got) != 1 || !strings.Contains(got[0].Message, "reports no check of its own") {
		t.Errorf("a skipped caller beside defence pages: findings %v, want only the skipped-caller finding", got)
	}
}

func TestASkipConditionThatDoesNotSkipDocumentationIsAFinding(t *testing.T) {
	const run = "    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n"
	cases := map[string]string{
		"runs only on docs":     "  lint:\n    needs: changes\n    if: needs.changes.outputs.scope == 'docs' && !cancelled()\n" + run,
		"a bare answer":         "  lint:\n    needs: changes\n    if: needs.changes.outputs.scope && !cancelled()\n" + run,
		"an always true branch": "  lint:\n    needs: changes\n    if: needs.changes.outputs.scope != 'docs' || true\n" + run,
	}
	for name, job := range cases {
		got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: gateHead + job})
		found := false
		for _, f := range got {
			found = found || strings.Contains(f.Message, "lint") && strings.Contains(f.Message, "does not skip")
		}
		if !found {
			t.Errorf("%s: findings %v, want lint reported as not skipping on the gate", name, got)
		}
	}
}

func TestAJobThatTheFailureOfTheGateSkipsIsAFinding(t *testing.T) {
	const run = "    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n"
	plain := "  lint:\n    needs: changes\n    if: needs.changes.outputs.scope != 'docs'\n" + run
	got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: gateHead + plain})
	if len(got) != 1 || !strings.Contains(got[0].Message, "gate fails") || got[0].Line != 16 {
		t.Errorf("findings %v, want one at lint (line 16) saying a failed gate skips it", got)
	}
}

func TestTheGateCommandMayBeRunThroughGoOrFromAPath(t *testing.T) {
	for _, command := range []string{"go run ./cmd/actions-qa scope --event \"$EVENT\" >> \"$GITHUB_OUTPUT\"", "./bin/actions-qa scope >> \"$GITHUB_OUTPUT\"", "EVENT=push actions-qa scope >> \"$GITHUB_OUTPUT\""} {
		text := strings.Replace(greenGate, "git diff --name-only --no-renames \"$BASE\" \"$GITHUB_SHA\" | actions-qa scope --event \"$EVENT\" >> \"$GITHUB_OUTPUT\"", command, 1)
		if got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: text}); len(got) != 0 {
			t.Errorf("%s: findings %v, want none: it runs the gate", command, got)
		}
	}
}

func TestTheGateCommandInOtherShapesIsStillAGate(t *testing.T) {
	const original = "git diff --name-only --no-renames \"$BASE\" \"$GITHUB_SHA\" | actions-qa scope --event \"$EVENT\" >> \"$GITHUB_OUTPUT\""
	for _, command := range []string{
		"if [ -n \"$BASE\" ]; then actions-qa scope >> \"$GITHUB_OUTPUT\"; fi",
		"sudo actions-qa scope >> \"$GITHUB_OUTPUT\"",
		"\"$BIN_DIR/actions-qa\" scope >> \"$GITHUB_OUTPUT\"",
		"echo start && actions-qa scope >> \"$GITHUB_OUTPUT\"",
		"go run -mod=mod ./cmd/actions-qa scope >> \"$GITHUB_OUTPUT\"",
	} {
		text := strings.Replace(greenGate, original, command, 1)
		if got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: text}); len(got) != 0 {
			t.Errorf("%s: findings %v, want none: it runs the gate", command, got)
		}
	}
}

func TestOnlyAConditionThatSkipsDocumentationOnEveryBranchSkipsIt(t *testing.T) {
	const run = "    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n"
	const answer = "needs.changes.outputs.scope"
	for condition, want := range map[string]bool{
		"!cancelled() && " + answer + " != 'docs'":                                  true,
		"!cancelled() && !(" + answer + " == 'docs')":                               true,
		"!cancelled() && (" + answer + " == 'changed' || " + answer + " == 'full')": true,
		"!cancelled() && " + answer + " != 'docs' || github.run_attempt > 1":        false,
		"!cancelled() && (" + answer + " == 'changed' || " + answer + " == 'docs')": false,
		"cancelled() && " + answer + " != 'docs'":                                   false,
	} {
		job := "  lint:\n    needs: changes\n    if: ${{ " + condition + " }}\n" + run
		got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: gateHead + job})
		if (len(got) == 0) != want {
			t.Errorf("if: %s: findings %v, accepted = %v, want %v", condition, got, len(got) == 0, want)
		}
	}
}

// A rename of main.go to docs/main.go lists only docs/main.go unless renames are turned off: the
// removal of code would then be judged documentation.
func TestAGateThatListsChangesWithoutNoRenamesIsAFinding(t *testing.T) {
	blind := strings.Replace(greenGate, "--name-only --no-renames", "--name-only", 1)
	got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: blind})
	if len(got) != 1 || got[0].Line != 9 || !strings.Contains(got[0].Message, "--no-renames") {
		t.Errorf("findings %v, want one at the gate (line 9) naming --no-renames", got)
	}

	for _, command := range []string{
		"git diff --name-status --no-renames \"$BASE\" \"$GITHUB_SHA\"",
		"git diff --no-renames --name-only \"$BASE\" \"$GITHUB_SHA\"",
		"git -c core.quotepath=off diff --name-only --no-renames \"$BASE\" \"$GITHUB_SHA\"",
	} {
		text := strings.Replace(greenGate, "git diff --name-only --no-renames \"$BASE\" \"$GITHUB_SHA\"", command, 1)
		if got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: text}); len(got) != 0 {
			t.Errorf("%s: findings %v, want none", command, got)
		}
	}

	for _, command := range []string{
		"git diff --name-status \"$BASE\" \"$GITHUB_SHA\"",
		"git -c core.quotepath=off diff --name-only \"$BASE\" \"$GITHUB_SHA\"",
		"git diff --name-only --find-renames \"$BASE\" \"$GITHUB_SHA\"",
	} {
		text := strings.Replace(greenGate, "git diff --name-only --no-renames \"$BASE\" \"$GITHUB_SHA\"", command, 1)
		got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: text})
		if len(got) != 1 || !strings.Contains(got[0].Message, "--no-renames") {
			t.Errorf("%s: findings %v, want one naming --no-renames", command, got)
		}
	}
}

func TestTheListingIsJudgedByTheCommandNotByTheLine(t *testing.T) {
	const listing = "git diff --name-only --no-renames \"$BASE\" \"$GITHUB_SHA\""
	for command, wantFinding := range map[string]bool{
		"git diff --name-only \\\n            --no-renames \"$BASE\" \"$GITHUB_SHA\"":              false,
		"git diff --name-only \\\n            \"$BASE\" \"$GITHUB_SHA\"":                           true,
		"# git diff --name-only\n          " + listing:                                             false,
		"echo git diff --name-only\n          " + listing:                                          false,
		"git diff --stat \"$BASE\" && git diff --name-only --no-renames \"$BASE\" \"$GITHUB_SHA\"": false,
		"git diff --no-renames --stat \"$BASE\" && git diff --name-only \"$BASE\" \"$GITHUB_SHA\"": true,
		"git diff-tree --name-only -r \"$GITHUB_SHA\"":                                             false,
	} {
		const tail = " | actions-qa scope --event \"$EVENT\" >> \"$GITHUB_OUTPUT\"\n"
		text := strings.Replace(greenGate, "        run: "+listing+tail, "        run: |\n          "+command+tail, 1)
		got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: text})
		if (len(got) == 1 && strings.Contains(got[0].Message, "--no-renames")) != wantFinding || len(got) > 1 {
			t.Errorf("%q: findings %v, want finding = %v", command, got, wantFinding)
		}
	}
}

// A push to a feature branch measured from the previous push (github.event.before) lets a
// documentation-only commit carry an earlier red code commit of the same branch through; the
// whole branch is measured from its merge base with the default branch.
func TestAGateThatMeasuresABranchPushFromTheLastPushIsAFinding(t *testing.T) {
	before := strings.Replace(greenGate, "      - id: gate\n        run:", "      - id: gate\n        env:\n          BASE: ${{ github.event.pull_request.base.sha || github.event.before }}\n        run:", 1)
	got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: before})
	if len(got) != 1 || got[0].Line != 9 || !strings.Contains(got[0].Message, "merge-base") {
		t.Errorf("findings %v, want one at the gate (line 9) naming merge-base", got)
	}

	commented := strings.Replace(before, "        run: git diff", "        run: |\n          # a merge-base is the better base\n          git diff", 1)
	if got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: commented}); len(got) != 1 {
		t.Errorf("a comment that names merge-base: findings %v, want the finding", got)
	}

	measured := strings.Replace(before, "        run: git diff", "        run: BASE=$(git merge-base origin/main HEAD) && git diff", 1)
	if got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: measured}); len(got) != 0 {
		t.Errorf("a gate that takes the merge base: findings %v, want none", got)
	}
}

func TestAnEchoOfTheGateCommandIsNoGate(t *testing.T) {
	text := strings.Replace(greenGate, "git diff --name-only --no-renames \"$BASE\" \"$GITHUB_SHA\" | actions-qa scope --event \"$EVENT\" >> \"$GITHUB_OUTPUT\"", "echo actions-qa scope", 1)
	got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: text})
	if len(got) != 1 || !strings.Contains(got[0].Message, "runs this workflow in full") {
		t.Errorf("findings %v, want the unfiltered push reported: an echo is no gate", got)
	}
}

func TestAGateWhoseAnswerIsNeverConsultedIsAFinding(t *testing.T) {
	got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: gateHead})
	if len(got) != 1 || got[0].Line != 9 || !strings.Contains(got[0].Message, "never consulted") {
		t.Errorf("a gate alone: findings %v, want one at the gate (line 9) saying its answer is never consulted", got)
	}

	unconsulted := gateHead + "  test:\n    needs: changes\n    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n"
	got = runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: unconsulted})
	lines := map[int]string{}
	for _, f := range got {
		lines[f.Line] = f.Message
	}
	if len(got) != 2 || !strings.Contains(lines[9], "never consulted") || !strings.Contains(lines[16], "test") {
		t.Errorf("a gate no job skips on: findings %v, want one at the gate (line 9) and one at test (line 16)", got)
	}
}

func TestADocsOnlyStepWhoseAnswerIsNotAJobOutputIsAFinding(t *testing.T) {
	noOutput := strings.Replace(greenGate, "    outputs:\n      scope: ${{ steps.gate.outputs.scope }}\n", "", 1)
	noID := strings.Replace(greenGate, "      - id: gate\n        run:", "      - run:", 1)

	for name, text := range map[string]string{"no outputs": noOutput, "a step with no id": noID} {
		got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: text})
		if len(got) != 1 || got[0].Line != 9 || !strings.Contains(got[0].Message, "no output") {
			t.Errorf("%s: findings %v, want one at the gate (line 9) saying no output of the job carries the answer", name, got)
		}
	}
}

func TestWithoutAGateTheFindingNamesTheGateAsTheOtherFix(t *testing.T) {
	got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{workflow: scanEveryPush})
	if len(got) != 1 || !strings.Contains(got[0].Message, "actions-qa scope") {
		t.Errorf("findings %v, want one naming the actions-qa scope gate", got)
	}
}

func TestADocsOnlyExemptEntryForAGatedWorkflowExcusesNothing(t *testing.T) {
	got := docsOnlyRecordCheck(t, map[string]string{record.Path: exemptRecord, workflow: greenGate})
	if len(got) != 1 || got[0].Line != 4 || !strings.Contains(got[0].Message, "excuses nothing") {
		t.Errorf("findings %v, want one at line 4 saying the exemption excuses nothing", got)
	}
}
