package actionlint_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/lanes/actionlint"
)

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
