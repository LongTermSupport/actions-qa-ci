package firstparty

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"

	"go.yaml.in/yaml/v4"

	"github.com/LongTermSupport/actions-qa-ci/internal/finding"
)

// SingleDocument is the check that a workflow or action file holds one YAML document.
const SingleDocument = finding.ToolPrefix + ".singleDocument"

const singleDocumentFix = "the checks of a workflow or action read its first document only, so nothing after it is analysed; keep one document in the file, moving a second workflow to a file of its own"

// CheckSingleDocument is the check on one workflow or action file: a finding when it holds
// anything after its first YAML document, at the first document that holds something. The parser
// can give up on what follows the first document before it has handed that one over, so a file it
// cannot read at all is reported too, unless it is a workflow, which
// actionsqaci.actionlint.syntax-check reports. A file that cannot be read from disk is an error.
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
		case err != nil && index == 0 && isWorkflowPath(file):
			return nil, nil
		case err != nil:
			return singleDocumentFinding(file, 1, 1, fmt.Sprintf("the first document or what follows it is not YAML (%v)", err))
		case index > 0 && holdsSomething(&document):
			content := document.Content[0]

			return singleDocumentFinding(file, content.Line, content.Column, "a second YAML document starts here")
		}
	}
}

// holdsSomething says whether a document has content: a marker followed by nothing, a comment or
// a null holds none. A mapping or a list tagged as null still holds its entries.
func holdsSomething(document *yaml.Node) bool {
	if len(document.Content) == 0 {
		return false
	}
	content := document.Content[0]

	return content.Kind != yaml.ScalarNode || content.ShortTag() != "!!null"
}

// isWorkflowPath says whether a file is one of the repository's workflows.
func isWorkflowPath(file string) bool {
	return path.Dir(file) == ".github/workflows"
}

func singleDocumentFinding(file string, line, col int, what string) ([]finding.Finding, error) {
	f, err := newFinding(SingleDocument, file, line, col, what+"; "+singleDocumentFix)
	if err != nil {
		return nil, err
	}

	return []finding.Finding{f}, nil
}
