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
	// titleCheck reads the pull request's title and no file: no scope can narrow it.
	titleCheck = "on:\n  pull_request:\n    types: [opened, edited, synchronize]\njobs:\n  title:\n    runs-on: ubuntu-latest\n    steps:\n      - env:\n          TITLE: ${{ github.event.pull_request.title }}\n        run: |\n          printf '%s\\n' \"$TITLE\" | grep -Eq '^(feat|fix|chore): '\n"

	// leakScan scans every file of every push and pull request, documentation above all.
	leakScan = "on:\n  push:\n    branches: [main]\n  pull_request:\njobs:\n  scan:\n    runs-on: ubuntu-latest\n    steps:\n      - run: ./scripts/scan-for-secrets.sh\n"

	fullEveryChangeReason = "The title decides the release, so it is checked for every pull request, documentation included"
	fullEveryChangeRecord = "version: 1\ndocsOnly:\n  exempt:\n    - workflow: .github/workflows/ci.yml\n      reason: " + fullEveryChangeReason + "\n"

	// installLane is gated: documentation is skipped, and every other change runs the one install
	// there is, since a part of an install proves nothing.
	installLane = `on:
  push:
    branches: [main]
  pull_request:
jobs:
  scope:
    runs-on: ubuntu-latest
    outputs:
      scope: ${{ steps.gate.outputs.scope }}
    steps:
      - id: gate
        run: git diff --name-only --no-renames "$BASE" "$GITHUB_SHA" | actions-qa scope --event "$EVENT" >> "$GITHUB_OUTPUT"
  install:
    needs: scope
    if: ${{ !cancelled() && needs.scope.outputs.scope != 'docs' }}
    runs-on: ubuntu-24.04-arm
    steps:
      - run: ./install.sh --unattended
`
	indivisibleReason = "The install lane provisions a whole machine, and half an install proves nothing about the rest"
	indivisibleRecord = "version: 1\nfullRun:\n  indivisible:\n    - workflow: .github/workflows/ci.yml\n      job: install\n      reason: " + indivisibleReason + "\n"
)

// Shapes 1 and 3: a workflow whose input is not the changed files runs in full on every change by
// design. With no record it is the missing-gate finding; docsOnly.exempt, with its reason, is the
// recognised construction.
func TestAWorkflowThatRunsInFullOnEveryChangeIsDeclaredUnderDocsOnlyExempt(t *testing.T) {
	for name, text := range map[string]string{"a title check": titleCheck, "a leak scan": leakScan} {
		red := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: text})
		if len(red) != 1 || !strings.Contains(red[0].Message, "docsOnly.exempt") {
			t.Errorf("%s with no record: %v, want the missing-gate finding naming docsOnly.exempt", name, red)
		}
		// A workflow that already narrows its own work is not told only to exempt itself: the
		// message names the rule page section that is for it.
		if len(red) == 1 && !strings.Contains(red[0].Message, "A repository with a scope gate of its own") {
			t.Errorf("%s with no record: %q does not name the section for a workflow with a scope gate of its own", name, red[0].Message)
		}
		if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: text, record.Path: fullEveryChangeRecord}); len(got) != 0 {
			t.Errorf("%s declared under docsOnly.exempt: %v, want none", name, got)
		}
	}

	other := strings.ReplaceAll(fullEveryChangeRecord, "ci.yml", "scan.yml")
	if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: titleCheck, record.Path: other}); len(got) != 1 {
		t.Errorf("with another workflow exempt: %v, want the finding", got)
	}
}

// An exempt entry declares that the workflow runs in full on every change: an exempt workflow that
// has a scope gate anyway is held to the standard like any other.
func TestAnExemptWorkflowWithAGateIsStillJudged(t *testing.T) {
	nominal := strings.Replace(installLane, "      - run: ./install.sh --unattended\n", "      - env:\n          SCOPE: ${{ needs.scope.outputs.scope }}\n        run: echo \"scope is $SCOPE\"\n      - run: ./install.sh --unattended\n", 1)
	if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: nominal, record.Path: fullEveryChangeRecord}); len(got) != 1 {
		t.Errorf("an exempt workflow with a gate whose answer is only printed: %v, want one finding", got)
	}
}

// An exempt entry excuses something when either rule would report the workflow: a pull-request
// title check starts on no push, so only scopedRun would.
func TestADocsOnlyExemptEntryForAnUngatedPullRequestWorkflowExcusesScopedRun(t *testing.T) {
	if got := docsOnlyRecordCheck(t, map[string]string{record.Path: fullEveryChangeRecord, workflow: titleCheck}); len(got) != 0 {
		t.Errorf("findings %v, want none: the entry excuses the missing gate", got)
	}
}

// Shape 2: a job with no partial form skips documentation and runs in full otherwise. With no
// record the gate is reported; fullRun.indivisible, with its reason, is the recognised construction.
func TestAnIndivisibleJobIsDeclaredUnderFullRunIndivisible(t *testing.T) {
	red := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: installLane})
	if len(red) != 1 || red[0].Line != 6 || !strings.Contains(red[0].Message, "fullRun.indivisible") {
		t.Errorf("with no record: %v, want one at the gate (line 6) naming fullRun.indivisible", red)
	}
	if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: installLane, record.Path: indivisibleRecord}); len(got) != 0 {
		t.Errorf("with the job declared indivisible: %v, want none", got)
	}

	// Another QA job that neither reads the scope nor is declared has a partial form nobody used.
	second := installLane + "  lint:\n    needs: scope\n    if: ${{ !cancelled() && needs.scope.outputs.scope != 'docs' }}\n    runs-on: ubuntu-latest\n    steps:\n      - run: make lint\n"
	if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: second, record.Path: indivisibleRecord}); len(got) != 1 {
		t.Errorf("a second QA job, undeclared and not reading the scope: %v, want the gate finding", got)
	}
}

// scopedRunRecordCheck writes the files, makes them all tracked, and runs the scopedRun check on
// the project record.
func scopedRunRecordCheck(t *testing.T, files map[string]string) []finding.Finding {
	t.Helper()

	expanded := map[string]string{}
	var tracked []string
	for name, text := range files {
		expanded[name] = globs(text)
		tracked = append(tracked, name)
	}
	inTree(t, expanded)
	gitindextest.Write(t, ".", gitindextest.Files(tracked...)...)

	got, err := firstparty.CheckScopedRun(everything)(record.Path)
	if err != nil {
		t.Fatalf("check failed: %v", err)
	}
	for _, f := range got {
		if f.ID != firstparty.ScopedRun || f.Path != record.Path {
			t.Errorf("finding %+v is not a %s finding at the record", f, firstparty.ScopedRun)
		}
		if err := f.Validate(); err != nil {
			t.Errorf("finding %+v is not valid: %v", f, err)
		}
	}

	return got
}

// An indivisible entry names a real job of a gated workflow that skips documentation by the gate
// and reads the scope nowhere else; one that names anything else would excuse a job added later.
func TestAnIndivisibleEntryNamesARealIndivisibleJob(t *testing.T) {
	if got := scopedRunRecordCheck(t, map[string]string{record.Path: indivisibleRecord, workflow: installLane}); len(got) != 0 {
		t.Errorf("a real indivisible job: %v, want none", got)
	}

	cases := map[string]struct {
		files   map[string]string
		mention string
	}{
		"no workflow":     {map[string]string{record.Path: indivisibleRecord}, "no tracked workflow"},
		"no such job":     {map[string]string{record.Path: indivisibleRecord, workflow: strings.Replace(installLane, "  install:\n", "  build:\n", 1)}, "has no job install"},
		"no gate":         {map[string]string{record.Path: indivisibleRecord, workflow: leakScan}, "no scope gate"},
		"no docs skip":    {map[string]string{record.Path: indivisibleRecord, workflow: strings.Replace(installLane, "    if: ${{ !cancelled() && needs.scope.outputs.scope != 'docs' }}\n", "", 1)}, "skip documentation"},
		"reads the scope": {map[string]string{record.Path: indivisibleRecord, workflow: strings.Replace(installLane, "      - run: ./install.sh --unattended\n", "      - env:\n          SCOPE: ${{ needs.scope.outputs.scope }}\n        run: ./install.sh --scope \"$SCOPE\"\n", 1)}, "reads the scope"},
	}
	for name, c := range cases {
		got := scopedRunRecordCheck(t, c.files)
		if len(got) != 1 || got[0].Line != 4 || !strings.Contains(got[0].Message, c.mention) {
			t.Errorf("%s: findings %v, want one at line 4 mentioning %q", name, got, c.mention)
		}
	}
}

func TestAnIndivisibleEntryWithoutAReasonIsAnUnjustifiedExceptionFinding(t *testing.T) {
	path := inRepository(t, "version: 1\nfullRun:\n  indivisible:\n    - workflow: .github/workflows/ci.yml\n      job: install\n      reason: legacy\n")
	got, err := firstparty.CheckRecord(everythingIsKnown)(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != firstparty.UnjustifiedException || got[0].Line != 4 || !strings.Contains(got[0].Message, "fullRun indivisible entry 1 (job install of .github/workflows/ci.yml)") {
		t.Errorf("findings %v, want one unjustifiedException at line 4 naming the entry", got)
	}
}

// Gaming: a read of the scope that changes nothing the job does is no read. Each nominal form is
// reported at the gate; each real form is not.
func TestANominalReadOfTheScopeIsAFinding(t *testing.T) {
	const install = "      - run: ./install.sh --unattended\n"
	withSteps := func(steps string) string { return strings.Replace(installLane, install, steps+install, 1) }
	env := "      - env:\n          SCOPE: ${{ needs.scope.outputs.scope }}\n        run: "
	fullJob := installLane + "  full:\n    needs: scope\n    if: needs.scope.outputs.scope == 'full'\n    runs-on: ubuntu-latest\n    steps:\n      - run: echo full\n"

	nominal := map[string]string{
		"an echo":                                    withSteps(env + "echo \"scope is $SCOPE\"\n"),
		"a printf to the step summary":               withSteps(env + "printf 'scope=%s\\n' \"$SCOPE\" >> \"$GITHUB_STEP_SUMMARY\"\n"),
		"a no-op":                                    withSteps(env + "|\n          : \"$SCOPE\"\n"),
		"an echo piped into cat":                     withSteps(env + "echo \"$SCOPE\" | cat\n"),
		"a comment":                                  withSteps(env + "|\n          ./build.sh # $SCOPE\n"),
		"an assignment nothing uses":                 withSteps(env + "|\n          mode=\"$SCOPE\"\n          ./build.sh\n"),
		"a test that only prints":                    withSteps(env + "|\n          if [ \"$SCOPE\" = full ]; then\n            echo full run\n          fi\n"),
		"a short test that only prints":              withSteps(env + "|\n          [ \"$SCOPE\" = full ] && echo full run\n"),
		"an expression in an echo":                   withSteps("      - run: echo '${{ needs.scope.outputs.scope }}'\n"),
		"a full-only step that prints":               withSteps("      - if: needs.scope.outputs.scope == 'full'\n        run: echo this is a full run\n"),
		"a full-only job that prints":                fullJob,
		"an unread GITHUB_ENV write":                 withSteps(env + "echo \"MODE=$SCOPE\" >> \"$GITHUB_ENV\"\n"),
		"a full-only job that checks out and prints": installLane + "  full:\n    needs: scope\n    if: needs.scope.outputs.scope == 'full'\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/checkout@0123456789abcdef0123456789abcdef01234567\n      - uses: actions/setup-go@0123456789abcdef0123456789abcdef01234567\n      - run: echo full\n",
		"a test of presence":                         withSteps(env + "|\n          [ -n \"$SCOPE\" ] && ./build.sh\n"),
		"a test whose result is dropped":             withSteps(env + "|\n          [ \"$SCOPE\" = full ]; ./build.sh\n"),
		"a documentation skip in a script":           withSteps(env + "|\n          if [ \"$SCOPE\" = docs ]; then exit 0; fi\n          ./build.sh\n"),
		"an echo by its path":                        withSteps(env + "|\n          /bin/echo \"$SCOPE\"\n"),
		"an echo through command":                    withSteps(env + "|\n          command echo \"$SCOPE\"\n"),
		"a test that only sleeps":                    withSteps(env + "|\n          [ \"$SCOPE\" = full ] && sleep 1\n"),
		"a job if that names full apart":             strings.Replace(installLane, "needs.scope.outputs.scope != 'docs' }}", "needs.scope.outputs.scope != 'docs' && 'full' != '' }}", 1),
		"a one-line if that only prints, then work":  withSteps(env + "|\n          if [ \"$SCOPE\" = full ]; then echo full; fi\n          ./build.sh\n"),
		"a job env beside an action":                 strings.Replace(installLane, "    runs-on: ubuntu-24.04-arm\n", "    runs-on: ubuntu-24.04-arm\n    env:\n      SCOPE: ${{ needs.scope.outputs.scope }}\n", 1) + "      - uses: golangci/golangci-lint-action@0123456789abcdef0123456789abcdef01234567\n",
		"a case whose full arm only prints":          withSteps(env + "|\n          case \"$SCOPE\" in\n            docs) exit 0 ;;\n            full) echo full ;;\n          esac\n"),
		"a one-line case whose full arm only prints": withSteps(env + "|\n          case \"$SCOPE\" in docs) exit 0 ;; full) echo full ;; esac\n"),
		"a loop that only prints and breaks":         withSteps(env + "|\n          while [ \"$SCOPE\" = full ]; do echo full; break; done\n"),
		"a step if that is always true":              withSteps("      - if: needs.scope.outputs.scope == 'full' || true\n        run: make all\n"),
	}
	for name, text := range nominal {
		got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: text})
		if len(got) != 1 || got[0].Line != 6 {
			t.Errorf("%s: findings %v, want one at the gate (line 6)", name, got)
		}
	}

	real := map[string]string{
		"an argument":              env + "./build.sh --scope \"$SCOPE\"\n",
		"an if that chooses work":  env + "|\n          if [ \"$SCOPE\" = changed ]; then\n            make test-changed\n          else\n            make test\n          fi\n",
		"a case that chooses work": env + "|\n          case \"$SCOPE\" in\n            full) make all ;;\n            *) make changed ;;\n          esac\n",
		"a short test":             env + "|\n          [ \"$SCOPE\" = full ] && make all\n",
		"an assignment then used":  env + "|\n          mode=\"$SCOPE\"\n          make test MODE=\"$mode\"\n",
		"an expression":            "      - run: make test SCOPE=${{ needs.scope.outputs.scope }}\n",
		"through GITHUB_ENV":       env + "echo \"MODE=$SCOPE\" >> \"$GITHUB_ENV\"\n      - run: make test MODE=\"$MODE\"\n",
		"through a step output":    "      - id: mode\n        env:\n          SCOPE: ${{ needs.scope.outputs.scope }}\n        run: echo \"mode=$SCOPE\" >> \"$GITHUB_OUTPUT\"\n      - if: steps.mode.outputs.mode == 'full'\n        run: make all\n",
		"a full-only step":         "      - if: needs.scope.outputs.scope == 'full'\n        run: make all\n",
		"an action input":          "      - uses: example/qa@0123456789abcdef0123456789abcdef01234567\n        with:\n          scope: ${{ needs.scope.outputs.scope }}\n",
	}
	real["an action given the scope in env"] = "      - uses: example/qa@0123456789abcdef0123456789abcdef01234567\n        env:\n          SCOPE: ${{ needs.scope.outputs.scope }}\n"
	real["a substitution in a print"] = "      - id: plan\n        env:\n          SCOPE: ${{ needs.scope.outputs.scope }}\n        run: |\n          echo \"args=$(./plan \"$SCOPE\")\" >> \"$GITHUB_OUTPUT\"\n"
	real["a one-line case"] = env + "|\n          case \"$SCOPE\" in full) make all ;; esac\n"
	for name, steps := range real {
		if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: withSteps(steps)}); len(got) != 0 {
			t.Errorf("%s: findings %v, want none", name, got)
		}
	}

	reusable := installLane + "  full:\n    needs: scope\n    if: needs.scope.outputs.scope == 'full'\n    uses: example/repo/.github/workflows/full.yml@0123456789abcdef0123456789abcdef01234567\n"
	if got := runRule(t, firstparty.CheckScopedRun(everything), map[string]string{workflow: reusable}); len(got) != 0 {
		t.Errorf("a reusable workflow called only on a full run: findings %v, want none", got)
	}
}
