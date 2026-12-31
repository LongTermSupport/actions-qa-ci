package firstparty_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/finding"
	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
)

// GitHub reads a property written as an index, takes space around a dot, and lets a context be
// read whole or through a computed index: none of these hides what a text is built from.
func TestAContextIsReadInItsOtherSpellings(t *testing.T) {
	gated := func(condition string) string {
		return strings.Replace(greenScoped, "    if: needs.scope.outputs.scope != 'docs' && !cancelled()\n", "    if: needs.scope.outputs.scope != 'docs' && !cancelled() && "+condition+"\n", 1)
	}
	group := func(value string) string {
		return "on: [push, pull_request]\nconcurrency:\n  group: " + value + "\n  cancel-in-progress: true\n" + oneJob
	}
	fanout := "on:\n  workflow_run:\n    workflows: [CI]\n    types: [completed]\njobs:\n  a:\n    if: \"github.event['workflow_run']['conclusion'] != 'success'\"\n    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n"

	const indexedEvent = "${{ github['event_name'] == 'pull_request' }}"
	indexedGroup := "ci-${{ github['event_name'] == 'pull_request' && github['ref'] || github['run_id'] }}"
	shape := func(group, cancel string) string {
		return "on: push\nconcurrency:\n  group: " + group + "\n  cancel-in-progress: " + cancel + "\n" + oneJob
	}
	oneEventJob := "on: [push, pull_request]\njobs:\n  a:\n    if: github['event_name'] == 'push'\n    concurrency:\n      group: d-${{ github.ref }}\n      cancel-in-progress: true\n    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n"

	cases := map[string]struct {
		check    func(string) ([]finding.Finding, error)
		text     string
		findings int
	}{
		"scopedRun, an input ending in github":   {firstparty.CheckScopedRun(everything), gated("!(inputs.skip-github)"), 0},
		"scopedRun, a matrix key named github":   {firstparty.CheckScopedRun(everything), gated("contains(matrix.github, 'x')"), 0},
		"scopedRun, such a name then an index":   {firstparty.CheckScopedRun(everything), gated("env.use_github[0] == 'x'"), 0},
		"pushConcurrency, indexed group":         {firstparty.CheckPushConcurrency, shape(indexedGroup, prCancel), 0},
		"pushConcurrency, indexed cancel":        {firstparty.CheckPushConcurrency, shape(prGroup, indexedEvent), 0},
		"eventConcurrencyKey, one indexed event": {firstparty.CheckEventConcurrencyKey, oneEventJob, 0},
		"scopedRun, space around a dot":          {firstparty.CheckScopedRun(everything), gated("github . ref == 'refs/heads/main'"), 1},
		"scopedRun, the whole context":           {firstparty.CheckScopedRun(everything), gated("contains(toJSON(github), 'push')"), 1},
		"scopedRun, the whole event":             {firstparty.CheckScopedRun(everything), gated("contains( toJSON( github.event ), 'full')"), 1},
		"scopedRun, a computed index":            {firstparty.CheckScopedRun(everything), gated("github[format('{0}', 'ref')] == 'refs/heads/main'"), 1},
		"scopedRun, a computed event index":      {firstparty.CheckScopedRun(everything), gated("github.event[matrix.key] == 'full'"), 1},
		"eventConcurrencyKey, an indexed ref":    {firstparty.CheckEventConcurrencyKey, group("ci-${{ github['ref'] }}"), 1},
		"eventConcurrencyKey, indexed branch":    {firstparty.CheckEventConcurrencyKey, group("ci-${{ github['head_ref'] || github['ref_name'] }}"), 0},
		"pushConcurrency, an indexed sha":        {firstparty.CheckPushConcurrency, "on: push\nconcurrency: ci-${{ github['sha'] }}\n" + oneJob, 1},
		"workflowRunFanout, indexed denylist":    {firstparty.CheckWorkflowRunFanout, fanout, 1},
	}

	for name, c := range cases {
		if got := runRule(t, c.check, map[string]string{workflow: c.text}); len(got) != c.findings {
			t.Errorf("%s: findings %v, want %d", name, got, c.findings)
		}
	}
}
