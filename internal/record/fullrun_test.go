package record_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/record"
)

const unscheduledReason = "The suite is rebuilt nightly by the owning platform team from the same commit"

func TestWithNoFullRunSectionTheStandardTriggersApply(t *testing.T) {
	rec, err := record.Parse([]byte("version: 1\n"), everythingIsKnown)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{record.TriggerReleaseTag, record.TriggerManual, record.TriggerJudgeChange, record.TriggerScheduled}
	if got := rec.FullRun.EffectiveTriggers(); !slices.Equal(got, want) {
		t.Errorf("triggers = %q, want %q", got, want)
	}
}

// What judges everything is the workflows, the QA and lint configuration, the module files and the
// pinned tool versions, wherever in the tree they sit: a diff cannot bound the effect of any.
func TestTheDefaultJudgePathsCoverTheQAAndLintConfigurationAndPinnedTools(t *testing.T) {
	rec, err := record.Parse([]byte("version: 1\n"), everythingIsKnown)
	if err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]bool{
		".golangci.yml":                true,
		".golangci.yaml":               true,
		"svc/.golangci.toml":           true,
		"qa/go-qa.toml":                true,
		"qa/rules/x.yml":               true,
		"tools/qa/go-qa.toml":          true,
		"tools.lock":                   true,
		"svc/tools.lock":               true,
		"go.work":                      true,
		".github/actions/x/action.yml": true,
		"internal/qa_helper/x.go":      false,
		"internal/cli/golangci.go":     false,
		"docs/qa.md":                   false,
		"docs/qa/guide.md":             true,
	} {
		if got := rec.FullRun.IsJudge(p); got != want {
			t.Errorf("IsJudge(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestAFullRunSectionDeclaresItsTriggers(t *testing.T) {
	data := "version: 1\nfullRun:\n  triggers: [release-pr, manual, judge-change, scheduled]\n  releaseBranches: [chore/release]\n  judgePaths: [internal/toolchain/manifest.json]\n"
	rec, err := record.Parse([]byte(data), everythingIsKnown)
	if err != nil {
		t.Fatal(err)
	}
	f := rec.FullRun
	if f.Declares(record.TriggerReleaseTag) || !f.Declares(record.TriggerReleasePR) {
		t.Errorf("declares = %q, want release-pr and not release-tag", f.EffectiveTriggers())
	}
	if !f.IsReleaseBranch("chore/release") || f.IsReleaseBranch("feature/x") {
		t.Error("IsReleaseBranch must hold for chore/release alone")
	}
	for p, want := range map[string]bool{
		"internal/toolchain/manifest.json": true,
		".github/workflows/ci.yml":         true,
		"go.sum":                           true,
		"web/package-lock.json":            true,
		"internal/cli/cli.go":              false,
		"README.md":                        false,
	} {
		if got := f.IsJudge(p); got != want {
			t.Errorf("IsJudge(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestAFullRunSectionThatLosesProtectionIsRefused(t *testing.T) {
	cases := map[string]struct {
		section string
		mention string
	}{
		"no triggers":              {"  triggers: []\n", "triggers is empty"},
		"an unknown trigger":       {"  triggers: [judge-change, scheduled, nightly]\n", `"nightly" is not one of`},
		"a trigger twice":          {"  triggers: [judge-change, scheduled, judge-change]\n", "judge-change twice"},
		"judge-change left out":    {"  triggers: [manual, scheduled]\n", "judge-change"},
		"no schedule, weak reason": {"  triggers: [judge-change]\n  unscheduledReason: not needed\n", "unscheduledReason"},
		"a reason with a schedule": {"  triggers: [judge-change, scheduled]\n  unscheduledReason: " + unscheduledReason + "\n", "unscheduledReason"},
		"release-pr, no branch":    {"  triggers: [release-pr, judge-change, scheduled]\n", "releaseBranches"},
		"a branch, no merge":       {"  releaseBranches: [chore/release]\n", "releaseBranches"},
		"a bad judge path":         {"  judgePaths: ['[z-a]']\n", "judgePaths"},
		"empty judge paths":        {"  judgePaths: []\n", "judgePaths is empty"},
	}

	for name, c := range cases {
		_, err := record.Parse([]byte("version: 1\nfullRun:\n"+c.section), everythingIsKnown)
		if !errors.Is(err, record.ErrInvalid) || !strings.Contains(err.Error(), c.mention) {
			t.Errorf("%s: error %v, want the record refused mentioning %q", name, err, c.mention)
		}
	}

	for name, section := range map[string]string{"no schedule, no reason": "  triggers: [judge-change]\n"} {
		if _, err := record.Parse([]byte("version: 1\nfullRun:\n"+section), everythingIsKnown); err != nil {
			t.Errorf("%s: %v, want it accepted: a scheduled run is optional", name, err)
		}
	}

	opted := "version: 1\nfullRun:\n  triggers: [judge-change]\n  unscheduledReason: " + unscheduledReason + "\n"
	if _, err := record.Parse([]byte(opted), everythingIsKnown); err != nil {
		t.Errorf("no schedule with a real reason: %v, want it accepted", err)
	}
}

func TestTheScopeOfAChangeComesFromTheNamedTriggersAlone(t *testing.T) {
	rec, err := record.Parse([]byte("version: 1\nfullRun:\n  triggers: [release-tag, release-pr, manual, judge-change, scheduled]\n  releaseBranches: [chore/release]\n"), everythingIsKnown)
	if err != nil {
		t.Fatal(err)
	}
	narrow, err := record.Parse([]byte("version: 1\nfullRun:\n  triggers: [judge-change]\n  unscheduledReason: "+unscheduledReason+"\n"), everythingIsKnown)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name    string
		rec     *record.Record
		change  record.Change
		scope   string
		trigger string
	}{
		{"docs alone", rec, record.Change{Event: "push", Ref: "refs/heads/main", Files: []string{"README.md", "docs/a.md"}}, record.ScopeDocs, ""},
		{"code", rec, record.Change{Event: "pull_request", HeadRef: "feature/x", Files: []string{"main.go", "README.md"}}, record.ScopeChanged, ""},
		{"a judge file", rec, record.Change{Event: "push", Ref: "refs/heads/main", Files: []string{"main.go", "go.mod"}}, record.ScopeFull, record.TriggerJudgeChange},
		{"a workflow", rec, record.Change{Event: "pull_request", HeadRef: "feature/x", Files: []string{".github/workflows/ci.yml"}}, record.ScopeFull, record.TriggerJudgeChange},
		{"a version tag", rec, record.Change{Event: "push", Ref: "refs/tags/v1.2.3", Files: []string{"main.go"}}, record.ScopeFull, record.TriggerReleaseTag},
		{"the release branch", rec, record.Change{Event: "pull_request", HeadRef: "chore/release", Files: []string{"VERSION"}}, record.ScopeFull, record.TriggerReleasePR},
		{"by hand", rec, record.Change{Event: "workflow_dispatch", Ref: "refs/heads/main"}, record.ScopeFull, record.TriggerManual},
		{"on the schedule", rec, record.Change{Event: "schedule", Ref: "refs/heads/main"}, record.ScopeFull, record.TriggerScheduled},
		{"no files known", rec, record.Change{Event: "push", Ref: "refs/heads/main"}, record.ScopeFull, record.TriggerUnknownChange},
		{"a tag not declared", narrow, record.Change{Event: "push", Ref: "refs/tags/v1.2.3", Files: []string{"main.go"}}, record.ScopeChanged, ""},
		{"a dispatch not declared", narrow, record.Change{Event: "workflow_dispatch", Ref: "refs/heads/main"}, record.ScopeFull, record.TriggerUnknownChange},
		{"a judge file, narrow", narrow, record.Change{Event: "push", Ref: "refs/heads/main", Files: []string{"go.sum"}}, record.ScopeFull, record.TriggerJudgeChange},
	}

	for _, c := range cases {
		scope, trigger := c.rec.ScopeOf(c.change)
		if scope != c.scope || trigger != c.trigger {
			t.Errorf("%s: scope %q, trigger %q; want %q, %q", c.name, scope, trigger, c.scope, c.trigger)
		}
	}
}

// The reference trigger set also fires on a pull request titled like a release, and on a push to a
// release branch, which is the release being prepared.
func TestAReleaseTitleAndAReleaseBranchPushAreFullRunTriggers(t *testing.T) {
	both, err := record.Parse([]byte("version: 1\nfullRun:\n  triggers: [release-pr, release-branch, judge-change]\n  releaseBranches: [chore/release, release/**]\n"), everythingIsKnown)
	if err != nil {
		t.Fatal(err)
	}
	prOnly, err := record.Parse([]byte("version: 1\nfullRun:\n  triggers: [release-pr, judge-change]\n  releaseBranches: [chore/release]\n  releaseTitle: '^Cut [0-9]+'\n"), everythingIsKnown)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name    string
		rec     *record.Record
		change  record.Change
		trigger string
	}{
		{"a release title", both, record.Change{Event: "pull_request", HeadRef: "feature/x", Title: "Release v1.2.3", Files: []string{"main.go"}}, record.TriggerReleasePR},
		{"a title that only mentions a release", both, record.Change{Event: "pull_request", HeadRef: "feature/x", Title: "Fix the Release notes", Files: []string{"main.go"}}, ""},
		{"a custom title", prOnly, record.Change{Event: "pull_request", HeadRef: "feature/x", Title: "Cut 12", Files: []string{"main.go"}}, record.TriggerReleasePR},
		{"the default title is replaced", prOnly, record.Change{Event: "pull_request", HeadRef: "feature/x", Title: "Release 1.2.3", Files: []string{"main.go"}}, ""},
		{"a push to a release branch", both, record.Change{Event: "push", Ref: "refs/heads/release/1.2", Files: []string{"main.go"}}, record.TriggerReleaseBranch},
		{"a push to another branch", both, record.Change{Event: "push", Ref: "refs/heads/feature/x", Files: []string{"main.go"}}, ""},
		{"a push to a release branch, not declared", prOnly, record.Change{Event: "push", Ref: "refs/heads/chore/release", Files: []string{"main.go"}}, ""},
	}
	for _, c := range cases {
		_, trigger := c.rec.ScopeOf(c.change)
		if trigger != c.trigger {
			t.Errorf("%s: trigger %q, want %q", c.name, trigger, c.trigger)
		}
	}

	for name, section := range map[string]string{
		"release-branch with no branches": "  triggers: [release-branch, judge-change, scheduled]\n",
		"a title that is no expression":   "  triggers: [release-pr, judge-change]\n  releaseBranches: [chore/release]\n  releaseTitle: '['\n",
		"a title with no release-pr":      "  triggers: [judge-change]\n  releaseTitle: '^Release'\n",
	} {
		if _, err := record.Parse([]byte("version: 1\nfullRun:\n"+section), everythingIsKnown); !errors.Is(err, record.ErrInvalid) {
			t.Errorf("%s: %v, want the record refused", name, err)
		}
	}
}

const indivisibleReason = "The install lane provisions a whole machine, and half an install proves nothing about the rest"

// A job with no partial form is declared in fullRun.indivisible, by workflow and job, with the
// reason; the record keeps where each entry is written.
func TestAFullRunSectionDeclaresIndivisibleJobsWithReasons(t *testing.T) {
	data := "version: 1\nfullRun:\n  indivisible:\n    - workflow: .github/workflows/install.yml\n      job: install\n      reason: " + indivisibleReason + "\n"
	rec, err := record.Parse([]byte(data), everythingIsKnown)
	if err != nil {
		t.Fatal(err)
	}
	got := rec.FullRun.Indivisible
	if len(got) != 1 || got[0].Workflow != ".github/workflows/install.yml" || got[0].Job != "install" || got[0].Reason != indivisibleReason || got[0].Line != 4 {
		t.Errorf("indivisible = %+v, want install.yml's install job with its reason at line 4", got)
	}
	if !rec.FullRun.IsIndivisible(".github/workflows/install.yml", "install") || rec.FullRun.IsIndivisible(".github/workflows/install.yml", "test") || rec.FullRun.IsIndivisible(".github/workflows/ci.yml", "install") {
		t.Error("IsIndivisible must hold for the named job of the named workflow and no other")
	}
	if faults := got[0].Faults(); len(faults) != 0 {
		t.Errorf("faults of a real reason: %+v, want none", faults)
	}

	weak := "version: 1\nfullRun:\n  indivisible:\n    - workflow: .github/workflows/install.yml\n      job: install\n"
	rec, err = record.Parse([]byte(weak), everythingIsKnown)
	if err != nil {
		t.Fatalf("a missing reason is a finding, not a refusal: %v", err)
	}
	if faults := rec.FullRun.Indivisible[0].Faults(); len(faults) != 1 || faults[0].Field != "reason" {
		t.Errorf("faults of an entry with no reason: %+v, want one on reason", faults)
	}
}

func TestAnIndivisibleEntryThatIsMalformedIsRefused(t *testing.T) {
	reason := "\n      reason: " + indivisibleReason + "\n"
	cases := map[string]struct{ section, mention string }{
		"no entries":         {"  indivisible: []\n", "indivisible is empty"},
		"a bare entry":       {"  indivisible:\n    -\n", "indivisible entry 1 (line 4) is empty"},
		"no workflow":        {"  indivisible:\n    - job: install" + reason, "workflow is missing"},
		"no job":             {"  indivisible:\n    - workflow: .github/workflows/install.yml" + reason, "job is missing"},
		"not a workflow":     {"  indivisible:\n    - workflow: install.yml\n      job: install" + reason, "not a workflow"},
		"a workflow glob":    {"  indivisible:\n    - workflow: '.github/workflows/*.yml'\n      job: install" + reason, "glob"},
		"an unknown key":     {"  indivisible:\n    - workflow: .github/workflows/install.yml\n      job: install\n      because: x\n", "because"},
		"the same job twice": {"  indivisible:\n    - workflow: .github/workflows/install.yml\n      job: install" + reason + "    - workflow: .github/workflows/install.yml\n      job: install" + reason, "listed twice"},
	}
	for name, c := range cases {
		_, err := record.Parse([]byte("version: 1\nfullRun:\n"+c.section), everythingIsKnown)
		if !errors.Is(err, record.ErrInvalid) || !strings.Contains(err.Error(), c.mention) {
			t.Errorf("%s: error %v, want the record refused mentioning %q", name, err, c.mention)
		}
	}

	two := "version: 1\nfullRun:\n  indivisible:\n    - workflow: .github/workflows/install.yml\n      job: install" + reason + "    - workflow: .github/workflows/install.yml\n      job: image" + reason
	if _, err := record.Parse([]byte(two), everythingIsKnown); err != nil {
		t.Errorf("two jobs of one workflow: %v, want them accepted", err)
	}
}
