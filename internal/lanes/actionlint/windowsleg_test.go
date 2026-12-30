package actionlint_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/lanes/actionlint"
)

// A step on a runner that is Windows on every leg runs in PowerShell, which ShellCheck does not
// read. Anything less certain is checked as bash.
func TestShellcheckIsLeftOutOnlyWhereEveryLegIsCertainlyWindows(t *testing.T) {
	const step = "    steps:\n      - run: x = 1\n" // bash reads this as an error
	job := func(id, strategy, runsOn string) string {
		return "  " + id + ":\n" + strategy + "    runs-on: " + runsOn + "\n" + step
	}
	matrix := func(body string) string { return "    strategy:\n      matrix:\n" + body }
	windows := matrix("        os: [windows-latest, windows-2022]\n")
	const byOS = "${{ matrix.os }}"
	head := "name: x\non: push\njobs:\n"

	cases := map[string]struct {
		text     string
		reported int
	}{
		"every leg windows":         {head + job("a", windows, byOS), 0},
		"windows by include alone":  {head + job("a", matrix("        include:\n          - os: windows-latest\n"), byOS), 0},
		"the rest excluded":         {head + job("a", matrix("        os: [windows-latest, ubuntu-latest]\n        exclude:\n          - os: ubuntu-latest\n"), byOS), 0},
		"a label list":              {head + job("a", windows, "[self-hosted, \"${{ matrix.os }}\"]"), 0},
		"a mixed matrix":            {head + job("a", matrix("        os: [windows-latest, ubuntu-latest]\n"), byOS), 1},
		"a shell on the step":       {head + job("a", windows, byOS) + "        shell: bash\n", 1},
		"a shell on the job":        {head + job("a", windows+"    defaults:\n      run:\n        shell: bash\n", byOS), 1},
		"a shell on the workflow":   {"name: x\non: push\ndefaults:\n  run:\n    shell: bash\njobs:\n" + job("a", windows, byOS), 1},
		"a runner not read":         {head + job("a", "", "${{ vars.RUNNER }}"), 1},
		"an include not read":       {head + job("a", matrix("        os: [windows-latest]\n        include: ${{ fromJSON(vars.LEGS) }}\n"), byOS), 1},
		"a value not read":          {head + job("a", matrix("        os: ${{ fromJSON(vars.OSES) }}\n"), byOS), 1},
		"a leg without the key":     {head + job("a", matrix("        os: [windows-latest]\n        include:\n          - other: y\n            os2: z\n"), "${{ matrix.os2 }}"), 1},
		"one windows job, one not":  {head + job("a", windows, byOS) + job("b", "", "ubuntu-latest"), 1},
		"one step shared with both": {head + "  a:\n" + windows + "    runs-on: " + byOS + "\n    steps:\n      - &s\n        run: x = 1\n  b:\n    runs-on: ubuntu-latest\n    steps:\n      - *s\n", 1},
	}

	for name, c := range cases {
		target := inProject(t, fixture{target: workflowPath, files: map[string]string{workflowPath: c.text}})

		found, err := actionlint.Lint(target)
		if err != nil {
			t.Errorf("%s: %v", name, err)

			continue
		}
		reported := 0
		for _, f := range found {
			if strings.Contains(f.ID, ".shellcheck.") {
				reported++
			}
		}
		if (reported > 0) != (c.reported > 0) {
			t.Errorf("%s: findings %+v, want shellcheck findings = %v", name, found, c.reported > 0)
		}
	}
}
