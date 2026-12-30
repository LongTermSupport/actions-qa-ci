package cli_test

import (
	"testing"
)

// git diff --name-only writes a name with a byte outside ASCII quoted and escaped, which is what
// the gate is then given; a judge's change must still be one.
func TestSweepScopeReadsAQuotedJudgePath(t *testing.T) {
	withRecord(t, "version: 1\nfullRun:\n  triggers: [judge-change, scheduled]\n  judgePaths: ['ci/**']\n")

	got := scope(t, "\"ci/caf\\303\\251.sh\"\n", onPush...)

	if got.stdout != "scope=full\nfull-trigger=judge-change\n" {
		t.Errorf("exit %d, stdout %q, stderr %q", got.code, got.stdout, got.stderr)
	}
}
