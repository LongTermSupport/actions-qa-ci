package firstparty_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/branchprotection"
	"github.com/LongTermSupport/actions-qa-ci/internal/check"
	"github.com/LongTermSupport/actions-qa-ci/internal/finding"
	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
)

// A pull request workflow whose test job runs on both architectures and names each check by runner.
const armMatrixWorkflow = `name: ci
on: pull_request
jobs:
  test:
    name: Test (${{ matrix.runner }})
    strategy:
      matrix:
        runner: [ubuntu-24.04, ubuntu-24.04-arm]
    runs-on: ${{ matrix.runner }}
    steps:
      - run: make test
  lint:
    runs-on: ubuntu-24.04
    steps:
      - run: make lint
`

func armProtection(t *testing.T, workflowText string, contexts ...string) []finding.Finding {
	t.Helper()
	inTree(t, map[string]string{".github/workflows/ci.yml": workflowText, recordPath: "version: 1\n"})
	read := protections{branchprotection.DefaultBranch: {Branch: "main", Contexts: contexts}}.read
	got, err := firstparty.CheckArmProtection(read)(recordPath)
	if err != nil {
		t.Fatalf("check failed: %v", err)
	}
	for _, f := range got {
		if f.ID != firstparty.ArmProtection {
			t.Errorf("finding %+v is not of %s", f, firstparty.ArmProtection)
		}
		if err := f.Validate(); err != nil {
			t.Errorf("finding %+v is not valid: %v", f, err)
		}
	}

	return got
}

func TestAProtectionThatRequiresBothLegsAndEveryProducedCheckIsClean(t *testing.T) {
	got := armProtection(t, armMatrixWorkflow, "Test (ubuntu-24.04)", "Test (ubuntu-24.04-arm)", "lint")
	if len(got) != 0 {
		t.Errorf("findings %+v, want none", got)
	}
}

func TestABranchThatRequiresNoCheckIsOneFindingAtTheRecord(t *testing.T) {
	got := armProtection(t, armMatrixWorkflow)
	if len(got) != 1 || got[0].Path != recordPath || !strings.Contains(got[0].Message, "requires no status check") {
		t.Errorf("findings %+v, want one at the record saying the branch requires no check", got)
	}
}

func TestAnAmd64LegRequiredWithoutItsArm64LegIsAFindingAtTheJob(t *testing.T) {
	got := armProtection(t, armMatrixWorkflow, "Test (ubuntu-24.04)", "lint")
	if len(got) != 1 {
		t.Fatalf("findings %+v, want one", got)
	}
	f := got[0]
	if f.Path != ".github/workflows/ci.yml" || f.Line != 4 || f.Col != 3 {
		t.Errorf("at %s:%d:%d, want the key of job test at ci.yml:4:3", f.Path, f.Line, f.Col)
	}
	for _, want := range []string{`"Test (ubuntu-24.04)"`, `"Test (ubuntu-24.04-arm)"`, "job test", "arm64"} {
		if !strings.Contains(f.Message, want) {
			t.Errorf("message %q lacks %q", f.Message, want)
		}
	}
}

func TestAGateThatStandsForBothLegsNeedsNoLegRequired(t *testing.T) {
	gated := armMatrixWorkflow + "  gate:\n    name: CI\n    needs: [test, lint]\n    if: always()\n    runs-on: ubuntu-24.04\n    steps:\n      - run: exit 0\n"
	got := armProtection(t, gated, "CI")
	if len(got) != 0 {
		t.Errorf("findings %+v, want none: only the gate is required, and no leg is", got)
	}
}

func TestARequiredNameNoJobReportsIsAFindingAtTheRecord(t *testing.T) {
	got := armProtection(t, armMatrixWorkflow, "Test (ubuntu-24.04)", "Test (ubuntu-24.04-arm)", "lint", "Legacy gate")
	if len(got) != 1 || got[0].Path != recordPath || !strings.Contains(got[0].Message, `"Legacy gate"`) || !strings.Contains(got[0].Message, "no job") {
		t.Errorf("findings %+v, want one at the record naming Legacy gate", got)
	}
}

func TestACheckOfACalledWorkflowIsTakenToBeProduced(t *testing.T) {
	called := "name: ci\non: pull_request\njobs:\n  go-qa:\n    uses: org/repo/.github/workflows/x.yml@v1\n"
	got := armProtection(t, called, "go-qa / go-qa (ubuntu-24.04)", "go-qa / go-qa (ubuntu-24.04-arm)")
	if len(got) != 0 {
		t.Errorf("findings %+v, want none: the names start with the caller job's name and a slash", got)
	}
}

func TestANameItCannotReadMakesItSayNothingOfStaleNames(t *testing.T) {
	unread := "name: ci\non: pull_request\njobs:\n  test:\n    name: test ${{ github.ref_name }}\n    strategy:\n      matrix:\n        os: [a, b]\n    runs-on: ubuntu-24.04\n    steps:\n      - run: make\n"
	got := armProtection(t, unread, "test (a)", "test (b)")
	if len(got) != 0 {
		t.Errorf("findings %+v, want none: a name with an expression other than a matrix value is not read", got)
	}
}

func TestAProtectionThatCannotBeReadIsNoVerdict(t *testing.T) {
	inTree(t, map[string]string{".github/workflows/ci.yml": armMatrixWorkflow, recordPath: "version: 1\n"})
	_, err := firstparty.CheckArmProtection(protections{}.read)(recordPath)
	if !errors.Is(err, check.ErrNotAnalysable) || !errors.Is(err, branchprotection.ErrUnreadable) {
		t.Errorf("error %v, want one wrapping ErrNotAnalysable and ErrUnreadable", err)
	}
}
