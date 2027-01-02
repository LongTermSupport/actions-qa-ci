package actionlint

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	upstream "github.com/rhysd/actionlint"
	"go.yaml.in/yaml/v4"

	"github.com/LongTermSupport/actions-qa-ci/internal/finding"
	"github.com/LongTermSupport/actions-qa-ci/internal/registry"
)

// syntaxKind is actionlint's kind for a file that is not a valid workflow.
const syntaxKind = "syntax-check"

// expressionKind is actionlint's kind for a ${{ }} expression, and untrusted is how its message
// says that the expression writes input anyone can choose into a script.
const (
	expressionKind = "expression"
	untrusted      = "potentially untrusted"
)

// scriptStep is one step of a composite action that has a script, and where its run key is.
type scriptStep struct {
	Run    string `json:"run"`
	Shell  string `json:"shell,omitempty"`
	line   int
	column int
}

// LintAction checks the scripts in the run: steps of the composite action at a
// repository-relative path. Each step is given to actionlint as the one step of a workflow, so
// that expressions, shells and levels are read as they are for a workflow's step; ShellCheck's
// findings and untrusted input written into a script are kept, at the step's run key. A file that is no composite action has
// none, and one that is not YAML is actionsqaci.singleDocument's to report. What cannot be read
// as runs, steps or a script is a syntax-check finding where it is.
func LintAction(path string) (found []finding.Finding, err error) {
	data, err := os.ReadFile(filepath.FromSlash(path))
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	steps, faults := compositeScripts(data)
	for _, fault := range faults {
		f, err := fault.finding(path)
		if err != nil {
			return nil, err
		}
		found = append(found, f)
	}
	if len(steps) == 0 {
		finding.Sort(found)

		return found, nil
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
			case expressionKind:
				// Only untrusted input: what else actionlint says of an expression here is about
				// the workflow the step was put into, which has none of the action's inputs or
				// other steps.
				if !strings.Contains(e.Message, untrusted) {
					continue
				}
				e.Line, e.Column = step.line, step.column
				converted, err := Convert(path, []*upstream.Error{e})
				if err != nil {
					return nil, err
				}
				found = append(found, converted...)
			}
		}
	}
	finding.Sort(found)

	return found, nil
}

// ChecksShell says whether the lane has something to say about the file at a repository-relative
// path: a composite action with a script ShellCheck reads or one that holds an expression, or with
// a part that cannot be read. A file that cannot be opened has neither: the lane reports that.
func ChecksShell(path string) bool {
	data, err := os.ReadFile(filepath.FromSlash(path))
	if err != nil {
		return false
	}
	steps, faults := compositeScripts(data)

	return len(faults) > 0 || slices.ContainsFunc(steps, func(s scriptStep) bool {
		// A script of another shell is still read for the expressions written into it.
		return isPosixShell(s.Shell) || strings.Contains(s.Run, "${{")
	})
}

// isPosixShell says whether actionlint hands a step of this shell to ShellCheck; a step that
// states none runs under bash on the runner the lane gives it.
func isPosixShell(shell string) bool {
	return shell == "" || shell == "bash" || shell == "sh" || strings.HasPrefix(shell, "bash ") || strings.HasPrefix(shell, "sh ")
}

// fault is a part of an action that cannot be read, and where it is.
type fault struct {
	line, column int
	message      string
}

func faultAt(node *yaml.Node, message string) fault {
	return fault{node.Line, node.Column, message}
}

// finding is the fault in the file at path as a syntax-check finding.
func (x fault) finding(path string) (finding.Finding, error) {
	f := finding.Finding{
		ID:         ID(syntaxKind),
		Tool:       Tool,
		UpstreamID: syntaxKind,
		Path:       path,
		Line:       max(x.line, 1),
		Col:        max(x.column, 1),
		Severity:   finding.SeverityError,
		Message:    x.message,
		DocPath:    registry.DocPath(ID(syntaxKind)),
	}
	if err := f.Validate(); err != nil {
		return finding.Finding{}, fmt.Errorf("the fault in %s cannot be reported: %w", path, err)
	}

	return f, nil
}

// compositeScripts are the steps of a composite action that have a script, and the parts of the
// action that cannot be read: none of those is ever an action with nothing to check. Data that
// is not YAML has neither here (actionsqaci.singleDocument reports it).
func compositeScripts(data []byte) ([]scriptStep, []fault) {
	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil || len(document.Content) == 0 {
		return nil, nil
	}
	var action struct {
		Runs yaml.Node `yaml:"runs"`
	}
	if top := followed(document.Content[0]); top.Kind != yaml.MappingNode && !isNull(top) {
		return nil, []fault{faultAt(document.Content[0], "the action is not a mapping")}
	}
	if err := document.Decode(&action); err != nil {
		return nil, []fault{faultAt(document.Content[0], "the action cannot be read: "+err.Error())}
	}
	if action.Runs.Kind == 0 || isNull(followed(&action.Runs)) {
		return nil, nil
	}
	var runs struct {
		Using yaml.Node `yaml:"using"`
		Steps yaml.Node `yaml:"steps"`
	}
	if followed(&action.Runs).Kind != yaml.MappingNode {
		return nil, []fault{faultAt(&action.Runs, "runs is not a mapping")}
	}
	if err := action.Runs.Decode(&runs); err != nil {
		return nil, []fault{faultAt(&action.Runs, "runs cannot be read: "+err.Error())}
	}
	using := followed(&runs.Using)
	if using.Kind != 0 && using.Kind != yaml.ScalarNode {
		return nil, []fault{faultAt(&runs.Using, "using is not a string")}
	}
	list := followed(&runs.Steps)
	if list.Kind != 0 && !isNull(list) && list.Kind != yaml.SequenceNode {
		return nil, []fault{faultAt(&runs.Steps, "steps is not a sequence")}
	}
	if !strings.EqualFold(using.Value, "composite") {
		return nil, nil
	}

	var steps []scriptStep
	var faults []fault
	for _, node := range list.Content {
		step, bad := readStep(node)
		faults = append(faults, bad...)
		if strings.TrimSpace(step.Run) != "" {
			steps = append(steps, step)
		}
	}

	return steps, faults
}

// readStep is one step of a composite action, and what in it cannot be read. A part that cannot
// be read does not leave the rest unread.
func readStep(node *yaml.Node) (scriptStep, []fault) {
	var step scriptStep
	var faults []fault
	mapping := followed(node)
	if mapping.Kind != yaml.MappingNode {
		return step, []fault{faultAt(node, "the step is not a mapping")}
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		key, value := mapping.Content[i], followed(mapping.Content[i+1])
		if key.Value != "run" && key.Value != "shell" {
			continue
		}
		if value.Kind != yaml.ScalarNode {
			faults = append(faults, faultAt(key, fmt.Sprintf("the %s of the step is not a string", key.Value)))

			continue
		}
		if key.Value == "shell" {
			step.Shell = value.Value
		} else if value.ShortTag() != "!!null" {
			step.Run, step.line, step.column = value.Value, key.Line, key.Column
		}
	}

	return step, faults
}

// isNull says whether a node is nothing. A null tag on a collection does not empty it.
func isNull(node *yaml.Node) bool {
	return node.Kind == yaml.ScalarNode && node.ShortTag() == "!!null"
}

// followed is the node an alias stands for, and any other node itself.
func followed(node *yaml.Node) *yaml.Node {
	if node.Kind == yaml.AliasNode && node.Alias != nil {
		return node.Alias
	}

	return node
}
