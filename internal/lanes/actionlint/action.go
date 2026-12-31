package actionlint

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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
// none, and one that is not YAML is actionsqaci.singleDocument's to report. One whose steps
// cannot be read is an error.
func LintAction(path string) (found []finding.Finding, err error) {
	data, err := os.ReadFile(filepath.FromSlash(path))
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	steps, err := compositeScripts(data)
	if err != nil {
		return nil, fmt.Errorf("cannot read the steps of the action %s: %w", path, err)
	}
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

// ChecksShell says whether the file at a repository-relative path is a composite action with a
// script ShellCheck reads. A file whose steps cannot be read has none: the lane reports that.
func ChecksShell(path string) bool {
	data, err := os.ReadFile(filepath.FromSlash(path))
	if err != nil {
		return false
	}
	steps, err := compositeScripts(data)

	return err == nil && slices.ContainsFunc(steps, func(s scriptStep) bool { return isPosixShell(s.Shell) })
}

// isPosixShell says whether actionlint hands a step of this shell to ShellCheck; a step that
// states none runs under bash on the runner the lane gives it.
func isPosixShell(shell string) bool {
	return shell == "" || shell == "bash" || shell == "sh" || strings.HasPrefix(shell, "bash ") || strings.HasPrefix(shell, "sh ")
}

// compositeScripts are the steps of a composite action that have a script. Data that is not
// YAML has none here (actionsqaci.singleDocument reports it); an action whose runs, steps or
// script cannot be read is an error, never one with nothing to check.
func compositeScripts(data []byte) ([]scriptStep, error) {
	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil || len(document.Content) == 0 {
		return nil, nil
	}
	var action struct {
		Runs struct {
			Using string      `yaml:"using"`
			Steps []yaml.Node `yaml:"steps"`
		} `yaml:"runs"`
	}
	if err := document.Decode(&action); err != nil {
		return nil, err
	}
	if !strings.EqualFold(action.Runs.Using, "composite") {
		return nil, nil
	}

	var steps []scriptStep
	for _, node := range action.Runs.Steps {
		mapping := &node
		if mapping.Kind == yaml.AliasNode && mapping.Alias != nil {
			mapping = mapping.Alias
		}
		if mapping.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("the step at line %d is not a mapping", node.Line)
		}
		var step scriptStep
		for i := 0; i+1 < len(mapping.Content); i += 2 {
			key, value := mapping.Content[i], mapping.Content[i+1]
			if value.Kind == yaml.AliasNode && value.Alias != nil {
				value = value.Alias
			}
			if key.Value != "run" && key.Value != "shell" {
				continue
			}
			if value.Kind != yaml.ScalarNode {
				return nil, fmt.Errorf("the %s of the step at line %d is not a string", key.Value, key.Line)
			}
			if key.Value == "shell" {
				step.Shell = value.Value
			} else if value.ShortTag() != "!!null" {
				step.Run, step.line, step.column = value.Value, key.Line, key.Column
			}
		}
		if strings.TrimSpace(step.Run) != "" {
			steps = append(steps, step)
		}
	}

	return steps, nil
}
