package firstparty

import "github.com/LongTermSupport/actions-qa-ci/internal/finding"

// SingleDocument is the check that a workflow or action file holds one YAML document.
const SingleDocument = finding.ToolPrefix + ".singleDocument"

// CheckSingleDocument is not written yet: it reports nothing, so that its rows fail.
func CheckSingleDocument(string) ([]finding.Finding, error) {
	return nil, nil
}
