package actionsqaci_test

import (
	"os"
	"reflect"
	"strings"
	"testing"

	actionsqaci "github.com/LongTermSupport/actions-qa-ci"
)

// The linker ignores a -X that names no variable, so the release build's is compared with where
// the variable really is.
func TestTheReleaseBuildStampsTheVersion(t *testing.T) {
	script, err := os.ReadFile("scripts/build-release.sh")
	if err != nil {
		t.Fatal(err)
	}
	// A type of the root package says the import path the variable is declared under.
	symbol := reflect.TypeFor[actionsqaci.Declaration]().PkgPath() + ".Version"
	if !strings.Contains(string(script), "-X "+symbol+"=$version") {
		t.Errorf("scripts/build-release.sh does not stamp %s", symbol)
	}
}
