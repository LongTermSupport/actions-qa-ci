package firstparty

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v4"

	"github.com/LongTermSupport/actions-qa-ci/internal/finding"
)

// SingleDocument is the check that a workflow or action file holds one YAML document.
const SingleDocument = finding.ToolPrefix + ".singleDocument"

const singleDocumentFix = "the checks of a workflow or action read its first document only, so nothing after it is analysed; keep one document in the file, moving a second workflow to a file of its own"

// CheckSingleDocument is the check on one workflow or action file: a finding when it holds
// anything after its first YAML document, at the first document that holds something. A file
// whose first document is not YAML is actionsqaci.actionlint.syntax-check's to report. A file
// that cannot be read is an error.
func CheckSingleDocument(file string) ([]finding.Finding, error) {
	data, err := os.ReadFile(filepath.FromSlash(file))
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", file, err)
	}

	decoder := yaml.NewDecoder(bytes.NewReader(data))
	for index := 0; ; index++ {
		var document yaml.Node
		err := decoder.Decode(&document)
		switch {
		case errors.Is(err, io.EOF):
			return nil, nil
		case err != nil && index == 0:
			return nil, nil
		case err != nil:
			return singleDocumentFinding(file, 1, 1, fmt.Sprintf("what follows the first document is not YAML (%v)", err))
		case index > 0 && holdsSomething(&document):
			content := document.Content[0]

			return singleDocumentFinding(file, content.Line, content.Column, "a second YAML document starts here")
		}
	}
}

// holdsSomething says whether a document has content: a marker followed by nothing, a comment or
// a null holds none.
func holdsSomething(document *yaml.Node) bool {
	return len(document.Content) > 0 && document.Content[0].ShortTag() != "!!null"
}

func singleDocumentFinding(file string, line, col int, what string) ([]finding.Finding, error) {
	f, err := newFinding(SingleDocument, file, line, col, what+"; "+singleDocumentFix)
	if err != nil {
		return nil, err
	}

	return []finding.Finding{f}, nil
}
