package firstparty

import (
	"fmt"

	"github.com/LongTermSupport/actions-qa-ci/internal/finding"
	"github.com/LongTermSupport/actions-qa-ci/internal/record"
)

// VersionPin is the check that the version the project record pins is the version that runs.
const VersionPin = finding.ToolPrefix + ".versionPin"

// CheckVersionPin is the check on the project record: a finding where its version is a full
// X.Y.Z that is not running, the release this program was built as. A build that states no
// release compares nothing, which `check` says on its diagnostic stream.
func CheckVersionPin(known func(id string) bool, running string) func(file string) ([]finding.Finding, error) {
	return func(file string) ([]finding.Finding, error) {
		rec, err := record.Load(file, known)
		if err != nil {
			return nil, err
		}
		pinned, full := record.FullVersion(rec.Version)
		if !full || running == "" || pinned == running {
			return nil, nil
		}
		message := fmt.Sprintf("the record pins actions-qa-ci %s and this run is %s; run the pinned release (the action's version input, or its VERSION file, names the release it installs), or change version to %s", pinned, running, running)
		f, err := newFinding(VersionPin, file, max(rec.VersionLine, 1), 1, message)
		if err != nil {
			return nil, err
		}

		return []finding.Finding{f}, nil
	}
}
