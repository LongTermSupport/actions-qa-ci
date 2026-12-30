package firstparty_test

import "testing"

// GitHub names each leg of a matrix job whose name holds no expression "<name or id> (<values>)":
// the matrix's own values in the order of its keys, a mapping's leaf by leaf, and not what an
// include added; a leg an include entry makes by itself is named from that entry.
func TestArmProtectionNamesAMatrixJobAsGitHubDoes(t *testing.T) {
	job := func(name, matrix, runsOn string) string {
		return "on: pull_request\njobs:\n  test:\n" + name + "    strategy:\n      matrix:\n" + matrix +
			"    runs-on: " + runsOn + "\n    steps:\n      - run: make test\n"
	}
	const both = "        runner: [ubuntu-24.04, ubuntu-24.04-arm]\n"
	const onRunner = "${{ matrix.runner }}"
	added := both + "        include:\n          - {runner: ubuntu-24.04, extra: x}\n          - {runner: windows-11-arm, flag: true}\n"
	objects := "        cfg:\n          - {os: ubuntu-24.04, v: 010}\n          - {os: ubuntu-24.04-arm, v: 010}\n"

	cases := map[string]struct {
		workflow string
		contexts []string
		findings int
	}{
		"no name, the arm64 leg not required": {job("", both, onRunner), []string{"test (ubuntu-24.04)"}, 1},
		"a literal name":                      {job("    name: Test\n", both, onRunner), []string{"Test (ubuntu-24.04)"}, 1},
		"a literal name, every leg required": {
			job("    name: Test\n", both, onRunner), []string{"Test (ubuntu-24.04)", "Test (ubuntu-24.04-arm)"}, 0},
		"what an include adds is not in the name": {
			job("", added, onRunner), []string{"test (ubuntu-24.04)", "test (ubuntu-24.04-arm)", "test (windows-11-arm, true)"}, 0},
		"an include's own leg is named from all of it": {
			job("", added, onRunner), []string{"test (ubuntu-24.04)", "test (ubuntu-24.04-arm)", "test (windows-11-arm, true)", "test (windows-11-arm)"}, 1},
		"a mapping's leaves and a number": {job("", objects, "${{ matrix.cfg.os }}"), []string{"test (ubuntu-24.04, 10)"}, 1},
	}

	for name, c := range cases {
		got := armProtection(t, c.workflow, c.contexts...)
		if len(got) != c.findings {
			t.Errorf("%s: findings %+v, want %d", name, got, c.findings)
		}
	}
}
