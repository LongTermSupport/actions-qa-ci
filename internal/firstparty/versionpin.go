package firstparty

import "github.com/LongTermSupport/actions-qa-ci/internal/finding"

// VersionPin is the check that the version the project record pins is the version that runs.
const VersionPin = finding.ToolPrefix + ".versionPin"

// CheckVersionPin is not written yet: it reports nothing, so that its rows fail.
func CheckVersionPin(func(id string) bool, string) func(file string) ([]finding.Finding, error) {
	return func(string) ([]finding.Finding, error) {
		return nil, nil
	}
}
