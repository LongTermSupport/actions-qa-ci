package pages_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The project record holds exceptions in every build, so no page may tell a reader it cannot.
func TestNoRulePageSaysAnExceptionCannotBeRecorded(t *testing.T) {
	names, err := filepath.Glob("../../docs/rules/*.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(names) == 0 {
		t.Fatal("no rule pages found")
	}
	for _, name := range names {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.Join(strings.Fields(string(data)), " ")
		for _, stale := range []string{"no exception can be recorded", "record is not part of this build"} {
			if strings.Contains(text, stale) {
				t.Errorf("%s says %q", filepath.Base(name), stale)
			}
		}
	}
}
