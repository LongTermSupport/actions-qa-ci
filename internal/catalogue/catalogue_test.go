package catalogue_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/catalogue"
	"github.com/LongTermSupport/actions-qa-ci/internal/pages"
)

func TestTheShippedRulesFormAValidRegistry(t *testing.T) {
	if _, err := catalogue.Registry(); err != nil {
		t.Fatalf("the rules this build ships do not form a registry: %v", err)
	}
}

// The self-audit: every shipped rule has a complete page, and every page is for a shipped
// rule. A rule added without its page, or a page left behind, fails here.
func TestEveryShippedRuleHasACompletePageAndEveryPageHasARule(t *testing.T) {
	reg, err := catalogue.Registry()
	if err != nil {
		t.Fatal(err)
	}

	for _, problem := range pages.Audit(reg, os.DirFS("../..")) {
		t.Error(problem)
	}
}

func TestTheShippedRegistryResolvesEveryShellcheckCodeThroughTheFamily(t *testing.T) {
	reg, err := catalogue.Registry()
	if err != nil {
		t.Fatal(err)
	}

	rule, known := reg.Lookup("actionsqaci.shellcheck.SC2115")
	if !known || rule.Check == nil || rule.Summary == "" {
		t.Errorf("SC2115 does not resolve to a runnable rule: %+v, %v", rule, known)
	}
	if len(reg.Families()) != 1 {
		t.Errorf("families = %+v, want the ShellCheck family alone", reg.Families())
	}
}

func TestTheJustificationCheckIsShippedAndKnowsEveryShippedIdentifier(t *testing.T) {
	reg, err := catalogue.Registry()
	if err != nil {
		t.Fatal(err)
	}

	rule, known := reg.Lookup("actionsqaci.unjustifiedException")
	if !known || rule.Check == nil {
		t.Fatalf("rule = %+v, known = %v", rule, known)
	}

	root := t.TempDir()
	record := "version: 1\nexceptions:\n" +
		"  - id: actionsqaci.shellcheck.SC2115\n    hazard: legacy\n    scope: legacy\n    decision: x\n" +
		"  - id: actionsqaci.actionlint.glob\n    hazard: legacy\n    scope: legacy\n    decision: x\n" +
		"  - id: actionsqaci.actionlint.id\n    hazard: legacy\n    scope: legacy\n    decision: x\n"
	if err := os.WriteFile(filepath.Join(root, "record.yml"), []byte(record), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)

	found, err := rule.Check("record.yml")
	if err != nil {
		t.Fatalf("an exception naming a shipped identifier was refused as unknown: %v", err)
	}
	if len(found) != 9 {
		t.Errorf("found %d findings, want 3 for each of the 3 exceptions: %+v", len(found), found)
	}

	if err := os.WriteFile(filepath.Join(root, "record.yml"), []byte("version: 1\nexceptions:\n  - id: actionsqaci.nonsense\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if found, err := rule.Check("record.yml"); err == nil {
		t.Errorf("an exception naming no shipped identifier was accepted: %+v", found)
	}
}

func TestTheShippedLanesSelectExactlyWhatTheyAnalyse(t *testing.T) {
	reg, err := catalogue.Registry()
	if err != nil {
		t.Fatal(err)
	}
	lanes := catalogue.Lanes(reg)
	selects := map[string]func(string) bool{}
	for _, lane := range lanes {
		selects[lane.Name] = lane.Selects
	}

	cases := []struct {
		lane, path string
		want       bool
	}{
		{"actionlint", ".github/workflows/ci.yml", true},
		{"actionlint", ".github/workflows/ci.yaml", true},
		{"actionlint", ".github/workflows/sub/ci.yml", false},
		{"actionlint", ".github/workflows/ciyml", false},
		{"actionlint", ".github/workflows/ci.yml.bak", false},
		{"actionlint", "other/.github/workflows/ci.yml", false},
		{"actionlint", "action.yml", false},
		{"actionlint", ".github/actions-qa-ci.yml", false},
		{"shellcheck", "action.yml", true},
		{"shellcheck", ".github/actions/a/action.yaml", true},
		{"shellcheck", ".github/workflows/ci.yml", false},
		{"firstParty", ".github/actions-qa-ci.yml", true},
		{"firstParty", ".github/workflows/ci.yml", false},
		{"firstParty", "sub/.github/actions-qa-ci.yml", false},
		{"templateDrift", ".github/actions-qa-ci.yml", true},
		{"templateDrift", ".github/workflows/ci.yml", false},
		{"templateDrift", "sub/.github/actions-qa-ci.yml", false},
		{"requiredChecks", ".github/actions-qa-ci.yml", true},
		{"requiredChecks", ".github/workflows/ci.yml", false},
		{"requiredChecks", "sub/.github/actions-qa-ci.yml", false},
		{"lintCoverage", ".github/actions-qa-ci.yml", true},
		{"lintCoverage", ".github/workflows/ci.yml", false},
		{"lintCoverage", "sub/.github/actions-qa-ci.yml", false},
		{"agentSummaryCurrent", ".github/actions-qa-ci.yml", true},
		{"agentSummaryCurrent", "CLAUDE.md", false},
		{"agentSummaryCurrent", "sub/.github/actions-qa-ci.yml", false},
		{"inlineSuppression", ".github/workflows/ci.yml", true},
		{"inlineSuppression", "action.yml", true},
		{"inlineSuppression", ".github/actions/x/action.yaml", true},
		{"inlineSuppression", "other/action.yml", false},
		{"inlineSuppression", ".github/dependabot.yml", false},
		{"inlineSuppression", ".github/actions-qa-ci.yml", false},
		{"inlineSuppression", "zizmor.yml", false},
		{"singleDocument", ".github/workflows/ci.yml", true},
		{"singleDocument", ".github/actions/x/action.yaml", true},
		{"singleDocument", ".github/dependabot.yml", false},
		{"artefactRetention", ".github/workflows/ci.yml", true},
		{"artefactRetention", "action.yml", true},
		{"artefactRetention", ".github/actions-qa-ci.yml", false},
		{"artefactRetentionRecord", ".github/actions-qa-ci.yml", true},
		{"artefactRetentionRecord", ".github/workflows/ci.yml", false},
		{"versionPin", ".github/actions-qa-ci.yml", true},
		{"versionPin", ".github/workflows/ci.yml", false},
		{"docsOnlyPush", ".github/workflows/ci.yml", true},
		{"docsOnlyPush", ".github/actions-qa-ci.yml", false},
		{"docsOnlyPush", "action.yml", false},
		{"docsOnlyRecord", ".github/actions-qa-ci.yml", true},
		{"docsOnlyRecord", ".github/workflows/ci.yml", false},
		{"docsOnlyRecord", "sub/.github/actions-qa-ci.yml", false},
		{"scopedRun", ".github/workflows/ci.yml", true},
		{"scopedRun", ".github/actions-qa-ci.yml", false},
		{"scopedRunRecord", ".github/actions-qa-ci.yml", true},
		{"scopedRunRecord", ".github/workflows/ci.yml", false},
		{"scopedRunRecord", "sub/.github/actions-qa-ci.yml", false},
		{"pushConcurrency", ".github/workflows/ci.yaml", true},
		{"pushConcurrency", ".github/workflows/sub/ci.yml", false},
		{"eventConcurrencyKey", ".github/workflows/ci.yml", true},
		{"eventConcurrencyKey", "action.yml", false},
		{"workflowRunFanout", ".github/workflows/watch.yml", true},
		{"workflowRunFanout", "other/.github/workflows/ci.yml", false},
		{"scheduleBudget", ".github/workflows/nightly.yml", true},
		{"scheduleBudget", ".github/dependabot.yml", false},
		{"arm64Runner", ".github/workflows/ci.yml", true},
		{"arm64Runner", ".github/actions-qa-ci.yml", false},
		{"arm64Runner", "action.yml", false},
		{"nativeSuppressionConfig", "zizmor.yml", true},
		{"nativeSuppressionConfig", ".github/actionlint.yaml", true},
		{"nativeSuppressionConfig", ".pinact.yaml", true},
		{"nativeSuppressionConfig", ".github/workflows/ci.yml", false},
		{"nativeSuppressionConfig", "sub/zizmor.yml", false},
	}
	for _, c := range cases {
		if got := selects[c.lane](c.path); got != c.want {
			t.Errorf("lane %s selects %s = %v, want %v", c.lane, c.path, got, c.want)
		}
	}
	if len(lanes) != 21 {
		t.Errorf("lanes = %d; a lane added here needs cases above", len(lanes))
	}
}
