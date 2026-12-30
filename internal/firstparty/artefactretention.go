package firstparty

import "github.com/LongTermSupport/actions-qa-ci/internal/finding"

// ArtefactRetention is the check that an uploaded build artefact is not kept longer than it is
// needed.
const ArtefactRetention = finding.ToolPrefix + ".artefactRetention"

// CheckArtefactRetention is not written yet: it reports nothing, so that its rows fail.
func CheckArtefactRetention(func(id string) bool) func(file string) ([]finding.Finding, error) {
	return func(string) ([]finding.Finding, error) {
		return nil, nil
	}
}
