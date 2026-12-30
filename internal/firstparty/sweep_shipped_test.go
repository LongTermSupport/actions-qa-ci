package firstparty_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/branchprotection"
	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
	"github.com/LongTermSupport/actions-qa-ci/internal/gitindex/gitindextest"
	"github.com/LongTermSupport/actions-qa-ci/internal/record"
)

// Rows that prove what a check passes while it has read nothing, or reads another way than
// GitHub. Each is filed as an issue; the rows go green with its fix.

// A job with a matrix and no name of its own reports "test (<values>)".
func TestSweepArmProtectionOfAMatrixWithoutAName(t *testing.T) {
	inTree(t, map[string]string{
		workflow: "on: pull_request\njobs:\n  test:\n    strategy:\n      matrix:\n        runner: [ubuntu-24.04, ubuntu-24.04-arm]\n" +
			"    runs-on: ${{ matrix.runner }}\n    steps:\n      - run: make test\n",
		record.Path: "version: 1\n",
	})
	read := protections{branchprotection.DefaultBranch: {Branch: "main", Contexts: []string{"test (ubuntu-24.04)"}}}.read
	got, err := firstparty.CheckArmProtection(read)(record.Path)
	if err != nil || len(got) != 1 {
		t.Errorf("findings %v, error %v, want one for the arm64 leg that is not required", got, err)
	}
}

// GitHub reads a context name without regard to case.
func TestSweepPushConcurrencyReadsAContextInAnyCase(t *testing.T) {
	got := runRule(t, firstparty.CheckPushConcurrency, map[string]string{
		workflow: "on: push\nconcurrency:\n  group: ci-${{ github.RUN_ID }}\njobs:\n  test:\n    runs-on: ubuntu-24.04\n    steps:\n      - run: make test\n",
	})
	if len(got) != 1 {
		t.Errorf("findings %v, want one", got)
	}
}

// A negated comparison runs the job for documentation only, and skips nothing.
func TestSweepDocsOnlyPushReadsANegation(t *testing.T) {
	got := runRule(t, firstparty.CheckDocsOnlyPush(everything), map[string]string{
		workflow: "on: push\njobs:\n  scope:\n    runs-on: ubuntu-24.04\n    outputs:\n      scope: ${{ steps.s.outputs.scope }}\n" +
			"    steps:\n      - id: s\n        run: actions-qa scope\n  test:\n    needs: scope\n" +
			"    if: ${{ !cancelled() && !(needs.scope.outputs.scope != 'docs') }}\n    runs-on: ubuntu-24.04\n    steps:\n      - run: make test\n",
	})
	if len(got) == 0 {
		t.Error("no finding, want one for the job that runs for documentation")
	}
}

// A workflow-shaped file too large to be read is not one that was examined.
func TestSweepLintCoverageOfAFileTooLargeToRead(t *testing.T) {
	const big = "tools/big.yml"
	inTree(t, map[string]string{big: "on: push\njobs: {}\n# " + strings.Repeat("x", 1<<20) + "\n"})
	gitindextest.Write(t, ".", gitindextest.Files(big)...)
	got, err := firstparty.CheckLintCoverage(everything)(record.Path)
	if err == nil && len(got) == 0 {
		t.Error("no finding and no error: the file passes unexamined")
	}
}
