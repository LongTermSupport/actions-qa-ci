package firstparty_test

import (
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
)

// GitHub compares an exclude or include filter leaf by leaf with its == operator, and reads
// matrix names without regard to case.
func TestArm64RunnerReadsAMatrixAsGitHubDoes(t *testing.T) {
	const arm = "ubuntu-24.04-arm"
	const both = "        runner: [ubuntu-24.04, ubuntu-24.04-arm]\n"
	const onRunner = "    runs-on: ${{ matrix.runner }}\n"
	const hidden = "    continue-on-error: ${{ matrix.experimental }}\n"
	workflowOf := func(matrix, job string) map[string]string {
		return map[string]string{workflow: "on: push\njobs:\n  test:\n    strategy:\n      matrix:\n" + matrix +
			job + "    steps:\n      - run: make test\n"}
	}
	exclude := func(entry string) string { return "        exclude:\n          - " + entry + "\n" }
	include := func(entry string) string { return "        include:\n          - " + entry + "\n" }
	objects := "        runner:\n          - {label: ubuntu-24.04, a: x, b: x}\n          - {label: " + arm + ", a: y, b: z}\n"
	onLabel := "    runs-on: ${{ matrix.runner.label }}\n"

	cases := map[string]struct {
		files    map[string]string
		findings int
	}{
		"an exclude in another case":          {workflowOf(both+exclude("runner: Ubuntu-24.04-ARM"), onRunner), 1},
		"an exclude key in another case":      {workflowOf(both+exclude("Runner: "+arm), onRunner), 1},
		"an exclude naming part of an object": {workflowOf(objects+exclude("runner: {a: y}"), onLabel), 1},
		"an exclude with the keys reordered":  {workflowOf(objects+exclude("runner: {b: z, a: y, label: "+arm+"}"), onLabel), 1},
		"an exclude naming another part":      {workflowOf(objects+exclude("runner: {a: q}"), onLabel), 0},
		"an exclude of the same number": {
			workflowOf(both+"        go: ['1.2']\n"+exclude("runner: "+arm+"\n            go: 1.20"), onRunner), 1},
		"a matrix name in another case that hides a failure": {
			workflowOf("        include:\n          - runner: "+arm+"\n            experimental: true\n",
				onRunner+"    continue-on-error: ${{ matrix.Experimental }}\n"), 1},
		"a matrix name in another case in runs-on": {workflowOf(both, "    runs-on: ${{ matrix.Runner }}\n"), 0},
		"an expression in a matrix label of a list": {
			workflowOf("        r: ['${{ vars.IMAGE }}-arm']\n", "    runs-on: ['${{ matrix.r }}']\n"), 1},
		"an include matching part of an object": {
			workflowOf("        runner: ["+arm+"]\n        target:\n          - {os: linux, v: a}\n"+
				include("target: {os: linux}\n            experimental: true"), onRunner+hidden), 1},
		"an include that an unread value may match": {
			workflowOf("        runner: ["+arm+"]\n        os: ['${{ vars.OS }}']\n"+
				include("os: linux\n            experimental: true"), onRunner+hidden), 1},
	}

	for name, c := range cases {
		got := runRule(t, firstparty.CheckArm64Runner, c.files)
		if len(got) != c.findings {
			t.Errorf("%s: findings %v, want %d", name, got, c.findings)
		}
	}
}
