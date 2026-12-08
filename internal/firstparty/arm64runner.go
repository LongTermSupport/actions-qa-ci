package firstparty

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/LongTermSupport/actions-qa-ci/internal/finding"
	"github.com/LongTermSupport/actions-qa-ci/internal/record"
	"github.com/LongTermSupport/actions-qa-ci/internal/registry"
)

// Arm64Runner is the identifier of the check that a workflow building or testing code runs it on
// arm64 as well.
const Arm64Runner = finding.ToolPrefix + ".arm64Runner"

// arm64RunnerRule is the check that a code change is built and tested on arm64.
func arm64RunnerRule() registry.Rule {
	return registry.Rule{
		ID:      Arm64Runner,
		Summary: "A workflow that a push, pull request or merge group starts, and that has a job running steps, runs at least one such job on arm64, unless the project record opts out with a reason",
		Check:   CheckArm64Runner,
	}
}

// codeEvents are the triggers that start a workflow for a change to the code: a workflow started
// by any of them is judged.
var codeEvents = []string{"push", "pull_request", "pull_request_target", "merge_group"}

// armHostedMacOS are the GitHub-hosted standard macOS labels that run on Apple silicon. A -large
// or -intel label runs on Intel and is not among them; an -xlarge label is Apple silicon
// (armHostedMacOSXLarge).
var armHostedMacOS = []string{"macos-14", "macos-15", "macos-26", "macos-latest"}

// armHostedMacOSXLarge matches the GitHub-hosted larger macOS labels that run on Apple silicon.
var armHostedMacOSXLarge = regexp.MustCompile(`^macos-[a-z0-9.]+-xlarge$`)

// armArchLabels are the labels a self-hosted runner, or a runner group, names its architecture with.
var armArchLabels = []string{"arm64", "aarch64"}

// matrixReference matches a runs-on, or one label of it, that is a single matrix value or a field
// of one: matrix.<key>, matrix['<key>'], and further .<field> or ['<field>'] after it.
var matrixReference = regexp.MustCompile(`^\$\{\{\s*matrix((?:\s*\.\s*[A-Za-z_][A-Za-z0-9_-]*|\s*\[\s*'[^']*'\s*\])+)\s*\}\}$`)

// matrixSegment is one .<name> or ['<name>'] of a matrix reference.
var matrixSegment = regexp.MustCompile(`\.\s*([A-Za-z_][A-Za-z0-9_-]*)|\[\s*'([^']*)'\s*\]`)

// maxCombinations bounds the matrix a runner is resolved from; GitHub itself runs at most 256 jobs
// of one matrix, so a matrix larger than this is not read.
const maxCombinations = 4096

// armLabel says whether one runner label names an arm64 runner.
func armLabel(label string) bool {
	label = strings.ToLower(strings.TrimSpace(label))

	return strings.HasSuffix(label, "-arm") || slices.Contains(armHostedMacOS, label) ||
		armHostedMacOSXLarge.MatchString(label) || slices.Contains(armArchLabels, label)
}

// matrixPath is the key and the fields a matrix reference names, or nil when the text is not one.
func matrixPath(text string) []string {
	reference := matrixReference.FindStringSubmatch(strings.TrimSpace(text))
	if reference == nil {
		return nil
	}
	var path []string
	for _, segment := range matrixSegment.FindAllStringSubmatch(reference[1], -1) {
		path = append(path, segment[1]+segment[2])
	}

	return path
}

// mayFailUnseen says whether a job's failure is hidden from the run: it has a continue-on-error
// that is not plainly false (true, or an expression that may be true).
func mayFailUnseen(job *yaml.Node) bool {
	key, value := entry(job, "continue-on-error")
	if key == nil {
		return false
	}

	return value == nil || value.Kind != yaml.ScalarNode || strings.TrimSpace(value.Value) != "false"
}

// CheckArm64Runner is the check on one workflow that a push, a pull request or a merge queue
// starts: a finding at its jobs key when it has a job that runs steps (a run: or a uses: step)
// and none of those jobs runs on an arm64 runner. An arm64 job that may fail unseen
// (continue-on-error) does not count. A job that calls a reusable workflow is not judged, because
// its runner is chosen in the called workflow.
func CheckArm64Runner(file string) ([]finding.Finding, error) {
	top, err := readWorkflow(file)
	if err != nil || top == nil {
		return nil, err
	}
	on := triggers(top)
	if !slices.ContainsFunc(codeEvents, func(event string) bool { _, ok := on[event]; return ok }) {
		return nil, nil
	}
	jobsKey, jobs := entry(top, "jobs")
	if jobs == nil || jobs.Kind != yaml.MappingNode {
		return nil, nil
	}

	var stepping, unread, continuing []string
	for i := 0; i+1 < len(jobs.Content); i += 2 {
		id, body := jobs.Content[i].Value, resolve(jobs.Content[i+1])
		if written(body, "uses") || !runsCode(body) {
			continue
		}
		stepping = append(stepping, id)
		arm, readable := runsOnArm(body)
		switch {
		case arm && !mayFailUnseen(body):
			return nil, nil
		case arm:
			continuing = append(continuing, "job "+id+" runs on arm64 but has continue-on-error")
		case !readable:
			unread = append(unread, "job "+id)
		}
	}
	if len(stepping) == 0 {
		return nil, nil
	}

	name := file
	if _, named := entry(top, "name"); named != nil && named.Kind == yaml.ScalarNode && named.Value != "" {
		name = fmt.Sprintf("%s (%s)", named.Value, file)
	}
	message := fmt.Sprintf("workflow %s runs steps in jobs %s and runs none of them on arm64, so what it builds or tests is never tried there. Run one of them on arm64 as well, for example strategy: {matrix: {runner: [ubuntu-24.04, ubuntu-24.04-arm]}} with runs-on: ${{ matrix.runner }}", name, strings.Join(stepping, ", "))
	if len(continuing) > 0 {
		message += fmt.Sprintf(". %s, so its failure would be hidden and it does not count", strings.Join(continuing, "; "))
	}
	if len(unread) > 0 {
		message += fmt.Sprintf(". The runner of %s could not be read (an expression this check does not resolve), so it is not taken to be arm64", strings.Join(unread, ", "))
	}
	message += fmt.Sprintf(". A workflow that builds and tests nothing, or must not run on arm64, takes an exception for %s in %s with this path and no job or step, stating why, as `actions-qa rule-doc %s` shows", Arm64Runner, record.Path, Arm64Runner)
	f, err := newFinding(Arm64Runner, file, jobsKey.Line, jobsKey.Column, message)
	if err != nil {
		return nil, err
	}

	return []finding.Finding{f}, nil
}

// runsCode says whether a job has a step that runs a script or an action.
func runsCode(job *yaml.Node) bool {
	_, steps := entry(job, "steps")
	if steps == nil || steps.Kind != yaml.SequenceNode {
		return false
	}

	return slices.ContainsFunc(steps.Content, func(step *yaml.Node) bool {
		return written(step, "run") || written(step, "uses")
	})
}

// runsOnArm says whether some run of a job is on an arm64 runner. The second result is false when
// some runner of the job could not be read: an expression other than a matrix value, a matrix
// that is an expression, or a runs-on that is missing.
func runsOnArm(job *yaml.Node) (bool, bool) {
	_, runsOn := entry(job, "runs-on")
	if runsOn == nil {
		return false, false
	}
	values, readable := []*yaml.Node{runsOn}, true
	if runsOn.Kind == yaml.ScalarNode && strings.Contains(runsOn.Value, "${{") {
		path := matrixPath(runsOn.Value)
		if path == nil {
			return false, false
		}
		values, readable = resolveMatrix(job, path)
	}

	for _, value := range values {
		sets, ok := labelSets(job, value)
		readable = readable && ok
		if slices.ContainsFunc(sets, func(set []string) bool { return slices.ContainsFunc(set, armLabel) }) {
			return true, true
		}
	}

	return false, readable
}

// labelSets are the sets of labels one runs-on value selects a runner by: a label, a list of
// labels, or a group with its labels. A label that is a matrix value gives one set for each of
// its values. The second result is false when a label could not be read.
func labelSets(job, value *yaml.Node) ([][]string, bool) {
	value = resolve(value)
	switch value.Kind {
	case yaml.ScalarNode:
		if strings.Contains(value.Value, "${{") {
			return nil, false
		}

		return [][]string{{value.Value}}, true
	case yaml.SequenceNode:
		return listLabelSets(job, value.Content)
	case yaml.MappingNode:
		_, labels := entry(value, "labels")
		switch {
		case labels == nil:
			return [][]string{nil}, true
		case labels.Kind == yaml.ScalarNode:
			return listLabelSets(job, []*yaml.Node{labels})
		case labels.Kind == yaml.SequenceNode:
			return listLabelSets(job, labels.Content)
		}
	}

	return nil, false
}

// resolveMatrix is the values a matrix reference takes: the values of its key, and of each the
// field its further segments name. The second result is false when some value could not be read,
// including a value that is not a mapping holding the field.
func resolveMatrix(job *yaml.Node, path []string) ([]*yaml.Node, bool) {
	values, readable := matrixValues(job, path[0])
	for _, field := range path[1:] {
		var next []*yaml.Node
		for _, value := range values {
			if _, inner := entry(value, field); inner != nil {
				next = append(next, inner)
			} else {
				readable = false
			}
		}
		values = next
	}

	return values, readable
}

// listLabelSets are the label sets of a list of runner labels, one for each value of a label that
// is a matrix reference.
func listLabelSets(job *yaml.Node, items []*yaml.Node) ([][]string, bool) {
	sets, readable := [][]string{{}}, true
	for _, item := range items {
		item = resolve(item)
		if item.Kind != yaml.ScalarNode {
			return nil, false
		}
		choices := []string{item.Value}
		if path := matrixPath(item.Value); path != nil {
			nodes, ok := resolveMatrix(job, path)
			readable = readable && ok
			choices = nil
			for _, node := range nodes {
				if node = resolve(node); node != nil && node.Kind == yaml.ScalarNode {
					choices = append(choices, node.Value)
				}
			}
		} else if strings.Contains(item.Value, "${{") {
			return nil, false
		}
		var grown [][]string
		for _, set := range sets {
			for _, choice := range choices {
				grown = append(grown, append(slices.Clone(set), choice))
			}
		}
		sets = grown
	}

	return sets, readable
}

// matrixValues are the values a key of a job's matrix takes, as GitHub expands the matrix: every
// combination of the matrix's keys, less those an exclude entry matches in every key it names,
// with the value of the key in each include entry added. The second result is false when the
// values could not all be read: the matrix, the key, or the excludes are an expression, or the
// key is in neither the matrix nor an include. An include that is an expression adds values that
// are not known, but cannot remove those that are.
func matrixValues(job *yaml.Node, key string) ([]*yaml.Node, bool) {
	_, strategy := entry(job, "strategy")
	_, matrix := entry(strategy, "matrix")
	if matrix == nil || matrix.Kind != yaml.MappingNode {
		return nil, false
	}

	combinations := []map[string]*yaml.Node{{}}
	known := false
	var excludes, includes *yaml.Node
	for i := 0; i+1 < len(matrix.Content); i += 2 {
		name, values := matrix.Content[i].Value, resolve(matrix.Content[i+1])
		switch {
		case name == "exclude":
			excludes = values
		case name == "include":
			includes = values
		case values.Kind != yaml.SequenceNode && name == key:
			return nil, false
		default:
			// A key whose values are an expression takes one value that is not known (nil).
			options := []*yaml.Node{nil}
			if values.Kind == yaml.SequenceNode {
				options = values.Content
			}
			known = known || name == key
			if len(combinations)*len(options) > maxCombinations {
				return nil, false
			}
			var grown []map[string]*yaml.Node
			for _, combination := range combinations {
				for _, option := range options {
					next := maps.Clone(combination)
					next[name] = option
					grown = append(grown, next)
				}
			}
			combinations = grown
		}
	}

	combinations, ok := excluded(combinations, excludes)
	if !ok {
		return nil, false
	}
	var values []*yaml.Node
	if known {
		for _, combination := range combinations {
			values = append(values, combination[key])
		}
	}
	readable := true
	if includes != nil && includes.Kind != yaml.SequenceNode {
		readable = false
	} else if includes != nil {
		for _, include := range includes.Content {
			if _, value := entry(include, key); value != nil {
				values, known = append(values, value), true
			}
		}
	}

	return values, known && readable
}

// excluded is the combinations an exclude list leaves. The second result is false when the list,
// or a value an entry is compared with, is not known.
func excluded(combinations []map[string]*yaml.Node, excludes *yaml.Node) ([]map[string]*yaml.Node, bool) {
	if excludes == nil {
		return combinations, true
	}
	if excludes.Kind != yaml.SequenceNode {
		return nil, false
	}
	for _, exclude := range excludes.Content {
		exclude = resolve(exclude)
		if exclude.Kind != yaml.MappingNode {
			return nil, false
		}
		var kept []map[string]*yaml.Node
		for _, combination := range combinations {
			matches, certain := excludeMatches(exclude, combination)
			if !certain {
				return nil, false
			}
			if !matches {
				kept = append(kept, combination)
			}
		}
		combinations = kept
	}

	return combinations, true
}

// excludeMatches says whether an exclude entry matches a combination: every key it names has the
// same value there. The second result is false when a value compared is not known.
func excludeMatches(exclude *yaml.Node, combination map[string]*yaml.Node) (bool, bool) {
	for i := 0; i+1 < len(exclude.Content); i += 2 {
		value, present := combination[exclude.Content[i].Value]
		switch {
		case !present:
			return false, true
		case value == nil:
			return false, false
		case !sameNode(value, exclude.Content[i+1]):
			return false, true
		}
	}

	return true, true
}

// sameNode says whether two YAML values are equal: the same scalar text, or the same items or
// entries in the same order.
func sameNode(a, b *yaml.Node) bool {
	a, b = resolve(a), resolve(b)
	if a.Kind != b.Kind || len(a.Content) != len(b.Content) {
		return false
	}
	if a.Kind == yaml.ScalarNode {
		return a.Value == b.Value
	}
	for i := range a.Content {
		if !sameNode(a.Content[i], b.Content[i]) {
			return false
		}
	}

	return true
}
