package actionlint

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/LongTermSupport/actions-qa-ci/internal/finding"
)

// withOtherCaseGithubScripts adds, to actionlint's findings on a workflow, what it leaves in the
// scripts handed to actions/github-script where the action's name is written in another case:
// GitHub reads the name in any case, and actionlint judges the script only where it is written in
// lower case. A script that is not a string is reported too, unless actionlint already has a
// syntax finding on its line. A file that cannot be read as a workflow's jobs and steps is
// actionlint's to report.
func withOtherCaseGithubScripts(path string, found []finding.Finding) ([]finding.Finding, error) {
	data, err := os.ReadFile(filepath.FromSlash(path))
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil || len(document.Content) == 0 {
		return found, nil
	}
	jobs := member(followed(document.Content[0]), "jobs")
	if jobs == nil || jobs.Kind != yaml.MappingNode {
		return found, nil
	}

	seen := map[*yaml.Node]bool{} // a step an alias repeats is judged once
	for i := 1; i < len(jobs.Content); i += 2 {
		steps := member(followed(jobs.Content[i]), "steps")
		if steps == nil || steps.Kind != yaml.SequenceNode {
			continue
		}
		for _, node := range steps.Content {
			step := followed(node)
			if seen[step] {
				continue
			}
			seen[step] = true
			if uses := member(step, "uses"); uses == nil || strings.HasPrefix(uses.Value, githubScriptAction) {
				continue
			}
			script, faults := githubScriptOf(step)
			for _, unread := range faults {
				// actionlint places its own at the value, which may begin below the key.
				if slices.ContainsFunc(found, func(f finding.Finding) bool {
					return f.ID == ID(syntaxKind) && (f.Line == unread.line || f.Line == unread.valueLine)
				}) {
					continue
				}
				f, err := unread.finding(path)
				if err != nil {
					return nil, err
				}
				found = append(found, f)
			}
			if script == nil {
				continue
			}
			written, err := untrustedInScript(path, scriptStep{script: followed(script.value).Value, line: script.key.Line, column: script.key.Column})
			if err != nil {
				return nil, err
			}
			found = append(found, written...)
		}
	}
	finding.Sort(found)

	return found, nil
}

// member is the value of a mapping's key, aliases followed, or nil.
func member(mapping *yaml.Node, key string) *yaml.Node {
	if mapping.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if followed(mapping.Content[i]).Value == key {
			return followed(mapping.Content[i+1])
		}
	}

	return nil
}
