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
		Summary: "Every job that runs steps, in every workflow whatever starts it, runs on arm64, unless the project record opts that job out with a reason",
		Check:   CheckArm64Runner,
	}
}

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

// armLabels says whether a runner's labels name an arm64 runner. A self-hosted runner names its
// architecture with arm64 or aarch64 and nothing else counts for it; a GitHub-hosted label counts
// when it ends in -arm or is an Apple-silicon macOS label.
func armLabels(labels []string) bool {
	lower := make([]string, len(labels))
	for i, label := range labels {
		lower[i] = strings.ToLower(strings.TrimSpace(label))
	}
	hosted := !slices.Contains(lower, "self-hosted")

	return slices.ContainsFunc(lower, func(label string) bool {
		return slices.Contains(armArchLabels, label) || (hosted && (strings.HasSuffix(label, "-arm") ||
			slices.Contains(armHostedMacOS, label) || armHostedMacOSXLarge.MatchString(label)))
	})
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

// leg is one combination of a job's matrix, as GitHub expands it: each key's value, nil for a
// value that is an expression and so not known.
type leg map[string]*yaml.Node

// legs are the combinations a job runs as. complete says every key of every combination is known,
// so a key missing from a combination is truly absent there. includesKnown is false when an
// include is an expression, which may add combinations that are not among these.
type legs struct {
	combinations  []leg
	complete      bool
	includesKnown bool
	// entries are the include entries that made the last combinations, one for each, in order.
	entries []*yaml.Node
}

// lookup is the value a matrix reference takes in a leg, or nil when the leg has no such key or
// field, or the value is not known.
func (l leg) lookup(path []string) *yaml.Node {
	value := l[l.name(path[0])]
	for _, name := range path[1:] {
		value = field(value, name)
	}

	return resolve(value)
}

// name is the name a leg holds a matrix key under, which GitHub reads without regard to case, or
// the key itself when the leg does not have it.
func (l leg) name(key string) string {
	if _, exact := l[key]; exact {
		return key
	}
	for _, name := range slices.Sorted(maps.Keys(l)) {
		if strings.EqualFold(name, key) {
			return name
		}
	}

	return key
}

// get is the value of a matrix key, and whether the leg has the key.
func (l leg) get(key string) (*yaml.Node, bool) {
	value, present := l[l.name(key)]

	return value, present
}

// CheckArm64Runner is the check on one workflow that a push, a pull request or a merge queue
// starts: a finding at its jobs key when it has a job that runs steps (a run: or a uses: step)
// and none of those jobs runs on an arm64 runner with its failure visible. A combination of the
// matrix that runs on arm64 does not count when continue-on-error, on the job or on every step
// that runs code, may hide its failure. A job that calls a workflow of this repository that only
// a call starts is judged by that workflow's jobs (calledJobs).
func CheckArm64Runner(file string) ([]finding.Finding, error) {
	top, err := readWorkflow(file)
	if err != nil || top == nil {
		return nil, err
	}
	on := triggers(top)
	// A workflow only another workflow calls takes its runner from the caller's inputs, so it is
	// judged from the workflows of this repository that call it (calledJobs), not by itself.
	if len(on) == 0 {
		return nil, nil
	}
	if _, called := on["workflow_call"]; called && len(on) == 1 {
		return nil, nil
	}
	_, jobs := entry(top, "jobs")
	if jobs == nil || jobs.Kind != yaml.MappingNode {
		return nil, nil
	}

	var found []finding.Finding
	for i := 0; i+1 < len(jobs.Content); i += 2 {
		idKey, id, body := jobs.Content[i], jobs.Content[i].Value, resolve(jobs.Content[i+1])
		var judged []calledJob
		switch {
		case written(body, "uses"):
			if judged, err = calledJobs(body, nil); err != nil {
				return nil, err
			}
		case runsCode(body):
			judged = []calledJob{judgeJob(body)}
		}
		for _, one := range judged {
			if one.counted {
				continue
			}
			subject := fmt.Sprintf("job %s runs steps and does not run on arm64", id)
			if one.file != "" {
				through := ""
				if one.via != "" {
					through = " through " + strings.TrimSuffix(one.via, "/")
				}
				subject = fmt.Sprintf("job %s calls %s%s, whose job %s runs steps and does not run on arm64 as called", id, one.file, through, one.id)
			}
			message := subject + ", so what it builds or tests is never tried there. Run it on arm64 as well, for example strategy: {matrix: {runner: [ubuntu-24.04, ubuntu-24.04-arm]}} with runs-on: ${{ matrix.runner }}"
			switch {
			case one.arm:
				message += ". It does run on arm64, but its failure there is hidden: the job has continue-on-error, or no step of it beyond preparation (checkout, setup, cache, artifacts) runs code without continue-on-error, so it does not count"
			case one.mayBeExcluded:
				message += ". A matrix exclude compares an expression this check does not resolve and may drop its arm64 combination, so it is not taken to run there"
			case !one.readable:
				message += ". Its runner could not be read (an expression this check does not resolve), so it is not taken to be arm64"
			}
			message += fmt.Sprintf(". A job that builds and tests nothing, or must not run on arm64, takes an exception for %s in %s with this path and this job, stating why, as `actions-qa rule-doc %s` shows", Arm64Runner, record.Path, Arm64Runner)
			f, err := newFinding(Arm64Runner, file, idKey.Line, idKey.Column, message)
			if err != nil {
				return nil, err
			}
			found = append(found, f)
		}
	}

	return found, nil
}

// judgeJob reads a job leg by leg. counted says some leg runs on arm64 and fails visibly; arm says
// some leg runs on arm64 at all; readable is false when the runner of some leg could not be read,
// or an include is an expression and so may add legs that are not read; mayBeExcluded says a leg
// that would run on arm64 may be dropped by an exclude, and so is not taken to run.
func judgeJob(job *yaml.Node) calledJob {
	expanded := matrixLegs(job)
	judged := calledJob{readable: expanded.includesKnown}
	for _, l := range expanded.combinations {
		onArm, ok := legOnArm(job, l)
		judged.readable = judged.readable && ok
		if _, maybe := l[maybeExcluded]; maybe && onArm {
			judged.mayBeExcluded = true

			continue
		}
		if !onArm {
			continue
		}
		judged.arm = true
		if !mayFailUnseen(job, l, expanded.complete) {
			return calledJob{counted: true, arm: true, readable: true}
		}
	}

	return judged
}

// runsCode says whether a job has a step that runs a script or an action.
func runsCode(job *yaml.Node) bool {
	return len(codeSteps(job)) > 0
}

// codeSteps are the steps of a job that run a script or an action.
func codeSteps(job *yaml.Node) []*yaml.Node {
	_, steps := entry(job, "steps")
	if steps == nil || steps.Kind != yaml.SequenceNode {
		return nil
	}

	var code []*yaml.Node
	for _, step := range steps.Content {
		if written(step, "run") || written(step, "uses") {
			code = append(code, step)
		}
	}

	return code
}

// preparationActions are the actions that only prepare a job (fetch the code, install a toolchain,
// restore a cache, move artifacts), by their name before the @, lower-cased; a name ending in /
// stands for every action under it, and actions/setup- for every setup action.
var preparationActions = []string{"actions/checkout", "actions/cache", "actions/cache/", "actions/upload-artifact", "actions/download-artifact"}

// preparation says whether a step only prepares the job: it uses one of preparationActions or an
// actions/setup-* action.
func preparation(step *yaml.Node) bool {
	_, uses := entry(step, "uses")
	if uses == nil || uses.Kind != yaml.ScalarNode {
		return false
	}
	name := strings.ToLower(strings.TrimSpace(uses.Value))
	if at := strings.IndexByte(name, '@'); at >= 0 {
		name = name[:at]
	}

	return strings.HasPrefix(name, "actions/setup-") || slices.ContainsFunc(preparationActions, func(action string) bool {
		return name == action || (strings.HasSuffix(action, "/") && strings.HasPrefix(name, action))
	})
}

// mayFailUnseen says whether a leg of a job may fail without failing the run: the job's
// continue-on-error may be true in that leg, or no step that runs code, beyond preparation, has
// one that is not.
func mayFailUnseen(job *yaml.Node, l leg, complete bool) bool {
	if continues(job, l, complete) {
		return true
	}

	return !slices.ContainsFunc(codeSteps(job), func(step *yaml.Node) bool { return !preparation(step) && !continues(step, l, complete) })
}

// continues says whether a job's or a step's continue-on-error may be true in a leg. Absent or
// plainly false, it is not; a reference to a matrix value is read in the leg, and is not when the
// value there is false, or when the key is absent and the matrix is complete; any other value may
// be true.
func continues(node *yaml.Node, l leg, complete bool) bool {
	key, value := entry(node, "continue-on-error")
	if key == nil {
		return false
	}
	if value == nil || value.Kind != yaml.ScalarNode {
		return true
	}
	text := strings.TrimSpace(value.Value)
	if text == "false" {
		return false
	}
	path := matrixPath(text)
	if path == nil {
		return true
	}
	if _, present := l.get(path[0]); !present && len(path) == 1 {
		return !complete
	}
	resolved := l.lookup(path)

	return resolved == nil || resolved.Kind != yaml.ScalarNode || strings.TrimSpace(resolved.Value) != "false"
}

// legOnArm says whether a leg of a job runs on an arm64 runner. The second result is false when
// its runner could not be read: an expression other than a matrix reference, a reference the leg
// has no known value for, or a runs-on that is missing.
func legOnArm(job *yaml.Node, l leg) (bool, bool) {
	_, runsOn := entry(job, "runs-on")
	if runsOn == nil {
		return false, false
	}
	if runsOn.Kind == yaml.ScalarNode && strings.Contains(runsOn.Value, "${{") {
		path := matrixPath(runsOn.Value)
		if path == nil {
			return false, false
		}
		runsOn = l.lookup(path)
		if runsOn == nil {
			return false, false
		}
	}
	labels, readable := runnerLabels(runsOn, l)

	return readable && armLabels(labels), readable
}

// runnerLabels are the labels one runs-on value selects a runner by: a label, a list of labels, or
// a group with its labels. The second result is false when a label could not be read.
func runnerLabels(value *yaml.Node, l leg) ([]string, bool) {
	value = resolve(value)
	switch value.Kind {
	case yaml.ScalarNode:
		if strings.Contains(value.Value, "${{") {
			return nil, false
		}

		return []string{value.Value}, true
	case yaml.SequenceNode:
		return listLabels(value.Content, l)
	case yaml.MappingNode:
		_, labels := entry(value, "labels")
		switch {
		case labels == nil:
			return nil, true
		case labels.Kind == yaml.ScalarNode:
			return listLabels([]*yaml.Node{labels}, l)
		case labels.Kind == yaml.SequenceNode:
			return listLabels(labels.Content, l)
		}
	}

	return nil, false
}

// listLabels are the labels of a list of runner labels. A label that is a matrix reference stands
// for its value in the leg: a label, or a list of labels. The second result is false when a label
// could not be read.
func listLabels(items []*yaml.Node, l leg) ([]string, bool) {
	var labels []string
	for _, item := range items {
		item = resolve(item)
		if item.Kind != yaml.ScalarNode {
			return nil, false
		}
		if !strings.Contains(item.Value, "${{") {
			labels = append(labels, item.Value)

			continue
		}
		path := matrixPath(item.Value)
		if path == nil {
			return nil, false
		}
		value := l.lookup(path)
		switch {
		case value == nil:
			return nil, false
		case value.Kind == yaml.ScalarNode && !unread(value):
			labels = append(labels, value.Value)
		case value.Kind == yaml.SequenceNode:
			for _, inner := range value.Content {
				if inner = resolve(inner); inner.Kind != yaml.ScalarNode || unread(inner) {
					return nil, false
				}
				labels = append(labels, inner.Value)
			}
		default:
			return nil, false
		}
	}

	return labels, true
}

// matrixLegs are the combinations a job runs as, as GitHub expands its matrix: every combination
// of the matrix's keys, less those an exclude entry matches in every key it names; then each
// include entry is added to every combination whose original values it does not change (and may
// change a value an earlier include added), or becomes a combination of its own when it fits
// none. A job with no matrix runs as one leg with no values. A matrix that cannot be expanded
// (itself an expression, an exclude that is or that compares a value not known, more combinations
// than maxCombinations) is one leg with no values, so any reference to it cannot be read.
func matrixLegs(job *yaml.Node) legs {
	opaque := legs{combinations: []leg{{}}, includesKnown: true}
	_, strategy := entry(job, "strategy")
	_, matrix := entry(strategy, "matrix")
	if matrix == nil {
		return legs{combinations: []leg{{}}, complete: true, includesKnown: true}
	}
	if matrix.Kind != yaml.MappingNode {
		return opaque
	}

	combinations := []leg{{}}
	var original []string
	var excludes, includes *yaml.Node
	for i := 0; i+1 < len(matrix.Content); i += 2 {
		name, values := matrix.Content[i].Value, resolve(matrix.Content[i+1])
		switch name {
		case "exclude":
			excludes = values
		case "include":
			includes = values
		default:
			// A key whose values are an expression takes one value that is not known (nil).
			options := []*yaml.Node{nil}
			if values.Kind == yaml.SequenceNode {
				options = values.Content
			}
			original = append(original, name)
			if len(combinations)*len(options) > maxCombinations {
				return opaque
			}
			var grown []leg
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
	if len(original) == 0 {
		combinations = nil
	}

	combinations, ok := excluded(combinations, excludes)
	if !ok {
		return opaque
	}
	if includes == nil {
		return legs{combinations: combinations, complete: true, includesKnown: true}
	}
	if includes.Kind != yaml.SequenceNode {
		return legs{combinations: combinations}
	}
	complete := true
	var standalone []leg
	var entries []*yaml.Node
	// unsure are the standalone legs of entries that may instead have joined a combination, where
	// a later entry may overwrite them.
	var unsure []leg
	for _, include := range includes.Content {
		include = resolve(include)
		if include.Kind != yaml.MappingNode {
			return legs{combinations: append(combinations, standalone...)}
		}
		added, certain := included(combinations, include, original)
		complete = complete && certain
		if added || !certain {
			for _, own := range unsure {
				if !contradicts(own, include, original) {
					unsettle(own, include, original)
				}
			}
		}
		if !added {
			own := ownLeg(include)
			standalone = append(standalone, own)
			entries = append(entries, include)
			if !certain {
				unsure = append(unsure, own)
			}
		}
	}

	return legs{combinations: append(combinations, standalone...), complete: complete, includesKnown: true, entries: entries}
}

// included adds one include entry to the original combinations (the product less its excludes):
// to each whose original values it leaves as they are, overwriting a value an earlier include
// added. The first result says it was added to any; one that was not becomes a combination of its
// own, which no later include is added to. The second result is false when the entry was compared
// with a value that is not known, so where it went is not certain.
func included(combinations []leg, include *yaml.Node, original []string) (bool, bool) {
	added, certain := false, true
	for _, combination := range combinations {
		fits := matches
		for i := 0; i+1 < len(include.Content); i += 2 {
			key := include.Content[i].Value
			if !isOriginal(original, key) {
				continue
			}
			value, present := combination.get(key)
			switch {
			case !present:
				fits = differs
			case value == nil:
				fits = min(fits, doubtful)
			default:
				fits = min(fits, filterMatch(value, include.Content[i+1]))
			}
		}
		certain = certain && fits != doubtful
		if fits == doubtful {
			unsettle(combination, include, original)
		}
		if fits != matches {
			continue
		}
		// An entry that fits adds the keys the matrix does not have; it changes no original one.
		for i := 0; i+1 < len(include.Content); i += 2 {
			if key := include.Content[i].Value; !isOriginal(original, key) {
				combination[combination.name(key)] = include.Content[i+1]
			}
		}
		added = true
	}

	return added, certain
}

// isOriginal says whether a key is one of the matrix's own.
func isOriginal(original []string, key string) bool {
	return slices.ContainsFunc(original, func(name string) bool { return strings.EqualFold(name, key) })
}

// unsettle makes unknown each value of a leg that an include entry may overwrite: one of a key
// the matrix does not have, which the entry would give another value.
func unsettle(combination leg, include *yaml.Node, original []string) {
	for i := 0; i+1 < len(include.Content); i += 2 {
		key, given := include.Content[i].Value, resolve(include.Content[i+1])
		value, present := combination.get(key)
		if !present || value == nil || isOriginal(original, key) {
			continue
		}
		if !identical(value, given) {
			combination[combination.name(key)] = nil
		}
	}
}

// identical says whether two values are written alike: the same text, or the same items or
// entries in the same order.
func identical(a, b *yaml.Node) bool {
	a, b = resolve(a), resolve(b)

	return a.Kind == b.Kind && (a.Kind != yaml.ScalarNode || a.Value == b.Value) && slices.EqualFunc(a.Content, b.Content, identical)
}

// contradicts says whether an include entry certainly does not apply where a leg's original
// values hold.
func contradicts(own leg, include *yaml.Node, original []string) bool {
	for i := 0; i+1 < len(include.Content); i += 2 {
		key := include.Content[i].Value
		value, present := own.get(key)
		if present && value != nil && isOriginal(original, key) && clashes(value, include.Content[i+1]) {
			return true
		}
	}

	return false
}

// clashes says whether a value known only in part differs from a filter at a leaf it does hold.
// What it lacks may be there in the combination it joined, so that settles nothing.
func clashes(partial, filter *yaml.Node) bool {
	partial, filter = resolve(partial), resolve(filter)
	if partial.Kind == yaml.ScalarNode && unread(partial) {
		return false
	}
	switch {
	case filter.Kind == yaml.ScalarNode:
		return filterMatch(partial, filter) == differs
	case filter.Kind != partial.Kind:
		return true
	case filter.Kind == yaml.MappingNode:
		for i := 0; i+1 < len(filter.Content); i += 2 {
			if held := field(partial, filter.Content[i].Value); held != nil && clashes(held, filter.Content[i+1]) {
				return true
			}
		}

		return false
	}
	for i := range min(len(filter.Content), len(partial.Content)) {
		if clashes(partial.Content[i], filter.Content[i]) {
			return true
		}
	}

	return false
}

// ownLeg is the combination an include entry makes by itself.
func ownLeg(include *yaml.Node) leg {
	own := leg{}
	for i := 0; i+1 < len(include.Content); i += 2 {
		own[include.Content[i].Value] = include.Content[i+1]
	}

	return own
}

// excluded is the combinations an exclude list leaves. The second result is false when the list,
// or a value an entry is compared with, is not known.
func excluded(combinations []leg, excludes *yaml.Node) ([]leg, bool) {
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
		var kept []leg
		for _, combination := range combinations {
			matches, certain, doubtful := excludeMatches(exclude, combination)
			if !certain {
				return nil, false
			}
			if doubtful {
				combination[maybeExcluded] = &yaml.Node{}
			}
			if !matches {
				kept = append(kept, combination)
			}
		}
		combinations = kept
	}

	return combinations, true
}

// maybeExcluded is the key that marks a combination an exclude may drop, because it compares an
// expression this check has not read. No matrix key is empty. Such a combination is kept, so its
// job is still judged, and is never taken to run on arm64.
const maybeExcluded = ""

// excludeMatches says whether an exclude entry matches a combination (filterMatch, over every key
// it names). The second result is false when a value is not known. The third is true when the
// entry may match, an unread expression deciding it.
func excludeMatches(exclude *yaml.Node, combination leg) (bool, bool, bool) {
	result, known := matches, true
	for i := 0; i+1 < len(exclude.Content); i += 2 {
		value, present := combination.get(exclude.Content[i].Value)
		switch {
		case !present:
			return false, true, false
		case value == nil:
			known = false
		default:
			result = min(result, filterMatch(value, exclude.Content[i+1]))
		}
	}
	// A key that certainly differs settles it, whatever a key not read holds.
	if result == differs {
		return false, true, false
	}

	return known && result == matches, known, known && result == doubtful
}

// unread says whether a value holds an expression, so that what it compares equal to is not
// known.
func unread(node *yaml.Node) bool {
	node = resolve(node)
	if node.Kind == yaml.ScalarNode {
		return strings.Contains(node.Value, "${{")
	}

	return slices.ContainsFunc(node.Content, unread)
}
