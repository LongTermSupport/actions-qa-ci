package actionlint

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/LongTermSupport/actions-qa-ci/internal/finding"
)

// syntaxKind is actionlint's kind for a file that is not a valid workflow.
const syntaxKind = "syntax-check"

// scriptStep is one step of a composite action that has a script, and where its run key is.
type scriptStep struct {
	Run    string `json:"run"`
	Shell  string `json:"shell,omitempty"`
	line   int
	column int
}

// LintAction runs the pinned ShellCheck over the shell in the run: steps of the composite action
// at a repository-relative path. Each step is given to actionlint as the one step of a workflow,
// so that expressions, shells and levels are read as they are for a workflow's step; only
// ShellCheck's findings are kept, at the step's run key. A file that is no composite action has
// none, and one that is not YAML is actionsqaci.singleDocument's to report.
func LintAction(path string) (found []finding.Finding, err error) {
	data, err := os.ReadFile(filepath.FromSlash(path))
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	steps := compositeScripts(data)
	if len(steps) == 0 {
		return nil, nil
	}

	run, err := newShellLinter()
	if err != nil {
		return nil, err
	}
	defer run.close()

	for _, step := range steps {
		content, err := json.Marshal(map[string]any{
			"on":   "push",
			"jobs": map[string]any{"action": map[string]any{"runs-on": "ubuntu-latest", "steps": []scriptStep{step}}},
		})
		if err != nil {
			return nil, fmt.Errorf("cannot put the step at %s:%d to ShellCheck: %w", path, step.line, err)
		}
		errs, err := run.linter.Lint(filepath.FromSlash(path), content, nil)
		if err != nil {
			return nil, fmt.Errorf("actionlint could not check %s: %w", path, err)
		}
		if err := run.shellcheckRan(); err != nil {
			return nil, err
		}
		for _, e := range errs {
			switch e.Kind {
			case syntaxKind:
				return nil, fmt.Errorf("cannot put the step at %s:%d to ShellCheck: %s", path, step.line, e.Message)
			case shellcheckKind:
				e.Line, e.Column = step.line, step.column
				f, reported, err := convertShellcheck(path, e)
				if err != nil {
					return nil, err
				}
				if reported {
					found = append(found, f)
				}
			}
		}
	}
	finding.Sort(found)

	return found, nil
}

// compositeScripts are the steps of a composite action that have a script.
func compositeScripts(data []byte) []scriptStep {
	var action struct {
		Runs struct {
			Using string      `yaml:"using"`
			Steps []yaml.Node `yaml:"steps"`
		} `yaml:"runs"`
	}
	if err := yaml.Unmarshal(data, &action); err != nil || !strings.EqualFold(action.Runs.Using, "composite") {
		return nil
	}

	var steps []scriptStep
	for _, node := range action.Runs.Steps {
		mapping := &node
		if mapping.Kind == yaml.AliasNode && mapping.Alias != nil {
			mapping = mapping.Alias
		}
		if mapping.Kind != yaml.MappingNode {
			continue
		}
		var step scriptStep
		for i := 0; i+1 < len(mapping.Content); i += 2 {
			key, value := mapping.Content[i], mapping.Content[i+1]
			if value.Kind == yaml.AliasNode && value.Alias != nil {
				value = value.Alias
			}
			if value.Kind != yaml.ScalarNode {
				continue
			}
			switch key.Value {
			case "run":
				step.Run, step.line, step.column = value.Value, key.Line, key.Column
			case "shell":
				step.Shell = value.Value
			}
		}
		if strings.TrimSpace(step.Run) != "" {
			steps = append(steps, step)
		}
	}

	return steps
}
