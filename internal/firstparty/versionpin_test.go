package firstparty_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
	"github.com/LongTermSupport/actions-qa-ci/internal/record"
)

func TestVersionPinComparesAFullVersionWithTheRunningOne(t *testing.T) {
	cases := map[string]struct {
		pinned, running string
		findings        int
	}{
		"the same":              {"1.2.3", "1.2.3", 0},
		"the same, with a v":    {"v1.2.3", "1.2.3", 0},
		"another patch":         {"1.2.4", "1.2.3", 1},
		"another, with a v":     {"v1.2.4", "1.2.3", 1},
		"another, quoted":       {"\"0.9.0\"", "1.2.3", 1},
		"a whole number":        {"1", "1.2.3", 0},
		"two parts":             {"'0.7'", "1.2.3", 0},
		"the build states none": {"1.2.4", "", 0},
	}

	for name, c := range cases {
		inTree(t, map[string]string{record.Path: "# a comment\nversion: " + c.pinned + "\n"})
		got, err := firstparty.CheckVersionPin(everything, c.running)(record.Path)
		if err != nil {
			t.Errorf("%s: %v", name, err)

			continue
		}
		if len(got) != c.findings {
			t.Errorf("%s: findings %v, want %d", name, got, c.findings)

			continue
		}
		for _, f := range got {
			if f.ID != firstparty.VersionPin || f.Line != 2 || !strings.Contains(f.Message, c.running) {
				t.Errorf("%s: finding %+v does not sit on the version line and name the running version", name, f)
			}
		}
	}
}
