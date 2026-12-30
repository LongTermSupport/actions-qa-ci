package actionlint_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/lanes/actionlint"
	"github.com/LongTermSupport/actions-qa-ci/internal/toolchain"
)

// The control for the rows below: the pinned ShellCheck, run by itself where such a file is,
// does obey it, so a row that passes does so because the lane keeps the file from it.
func TestShellcheckByItselfObeysAShellcheckrc(t *testing.T) {
	manifest, err := toolchain.Load()
	if err != nil {
		t.Fatal(err)
	}
	dirs, err := toolchain.Directories()
	if err != nil {
		t.Fatal(err)
	}
	binary, err := toolchain.Resolve(manifest, "shellcheck", toolchain.Platform(), dirs)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".shellcheckrc"), []byte("disable=SC2115\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	command := exec.Command(binary, "--shell=bash", "-")
	command.Dir, command.Stdin = dir, strings.NewReader(cdUnchecked+"\n")
	out, err := command.CombinedOutput()

	if strings.Contains(string(out), "SC2115") {
		t.Errorf("the file was not obeyed (error %v):\n%s", err, out)
	}
}

// ShellCheck also takes options from SHELLCHECK_OPTS, which a calling step's env could set.
func TestShellcheckOptsSuppressNoFinding(t *testing.T) {
	target := inProject(t, shellStep(cdUnchecked))
	t.Setenv("SHELLCHECK_OPTS", "--exclude=SC2115")

	found, err := actionlint.Lint(target)

	if err != nil || len(found) != 1 || found[0].UpstreamID != "SC2115" {
		t.Errorf("found %+v, err %v; want the SC2115 finding", found, err)
	}
}

// ShellCheck reads a .shellcheckrc from the directory it is run in, from those above it and from
// the user's own directory. A disable= there would suppress a finding that no project record
// states, so none may apply.
func TestNoShellcheckrcSuppressesAFinding(t *testing.T) {
	const disable = "disable=SC2115\n"

	for name, place := range map[string]func(t *testing.T) string{
		"at the repository root": func(*testing.T) string { return ".shellcheckrc" },
		"without the dot":        func(*testing.T) string { return "shellcheckrc" },
		"beside the workflows":   func(*testing.T) string { return ".github/workflows/.shellcheckrc" },
		"in the user's home": func(t *testing.T) string {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("XDG_CONFIG_HOME", "")

			return filepath.Join(home, ".shellcheckrc")
		},
		"in the user's configuration directory": func(t *testing.T) string {
			configuration := t.TempDir()
			t.Setenv("XDG_CONFIG_HOME", configuration)

			return filepath.Join(configuration, "shellcheckrc")
		},
	} {
		t.Run(name, func(t *testing.T) {
			target := inProject(t, shellStep(cdUnchecked))
			if err := os.WriteFile(place(t), []byte(disable), 0o600); err != nil {
				t.Fatal(err)
			}

			found, err := actionlint.Lint(target)

			if err != nil || len(found) != 1 || found[0].UpstreamID != "SC2115" {
				t.Errorf("found %+v, err %v; want the SC2115 finding", found, err)
			}
		})
	}
}
