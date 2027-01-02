// Package locate says which job and which step of a workflow a line of its file is in, so that
// an exception in the project record can name a place by the job and step a person sees rather
// than by a line number that drifts on every edit.
//
// It places a line only when it can do so without guessing. Jobs that share a line, steps that
// share a line, and a line inside a node that an alias repeats somewhere else cannot be told
// apart by line, and then the part it cannot tell is left unplaced: an exception that names it
// matches nothing, and the finding stays reported. So is what stands before a job's or a step's
// beginning on a line where, inside brackets, another one ends.
package locate

import (
	"slices"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"
)

// Location is the job and step a line is in. A job or step is named by its id, its name, or
// both; any part that is not there, or is not text, is empty.
type Location struct {
	Job      string
	JobName  string
	Step     string
	StepName string
}

// Workflow is a workflow file read for the extent of each of its jobs and steps. The zero
// value places nothing.
type Workflow struct {
	jobs    []job
	repeats []repeat
}

type job struct {
	id, name   string
	start, end int
	// after is the column the job begins at where another may end on its first line, else 0.
	after int
	steps []step
}

type step struct {
	id, name   string
	start, end int
	after      int
}

// sharedBefore says whether the place is on a first line that something else may end on, before
// the column begins at, or at no known column.
func sharedBefore(line, column, start, after int) bool {
	return after > 0 && line == start && column < after
}

// following is the column an entry of a collection begins at when one before it may end on its
// line, which only brackets allow, else 0.
func following(collection *yaml.Node, first bool, entry *yaml.Node) int {
	if first || collection.Style&yaml.FlowStyle == 0 {
		return 0
	}

	return entry.Column
}

// Find reads data and locates a 1-based line and column of it.
func Find(data []byte, line, column int) Location {
	return Parse(data).Find(line, column)
}

// Parse reads a workflow file as YAML. A file that is not one it can read, or that it cannot
// place without guessing, gives a Workflow that places nothing.
func Parse(data []byte) *Workflow {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil || len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return &Workflow{}
	}

	last := lineCount(data)
	top := root.Content[0]
	index := keyIndex(top, "jobs")
	if index < 0 || top.Content[index+1].Kind != yaml.MappingNode {
		return &Workflow{}
	}
	jobs := top.Content[index+1]
	jobsLimit := nextLine(top, index, last+1)

	workflow := &Workflow{repeats: repeats(top, last+1)}
	seen := map[int]bool{}
	for i := 0; i+1 < len(jobs.Content); i += 2 {
		key, body := jobs.Content[i], jobs.Content[i+1]
		if seen[key.Line] {
			return &Workflow{}
		}
		seen[key.Line] = true

		parsed := job{id: text(key), start: key.Line, end: nextLine(jobs, i, jobsLimit) - 1, after: following(jobs, i == 0, key)}
		// A job written as an alias has its name, and no lines of steps of its own.
		if body.Kind == yaml.AliasNode {
			parsed.name = text(value(followed(body), "name"))
		} else if body.Kind == yaml.MappingNode {
			parsed.name = text(value(body, "name"))
			parsed.steps = steps(body, parsed.end+1)
		}
		workflow.jobs = append(workflow.jobs, parsed)
	}

	return workflow
}

// steps reads the steps of a job whose mapping is body and which ends before jobLimit.
func steps(body *yaml.Node, jobLimit int) []step {
	index := keyIndex(body, "steps")
	if index < 0 || body.Content[index+1].Kind != yaml.SequenceNode {
		return nil
	}
	list := body.Content[index+1]
	limit := nextLine(body, index, jobLimit)

	var parsed []step
	seen := map[int]bool{}
	for i, item := range list.Content {
		if seen[item.Line] {
			return nil
		}
		seen[item.Line] = true

		end := limit - 1
		if i+1 < len(list.Content) {
			end = list.Content[i+1].Line - 1
		}
		current := step{start: item.Line, end: end, after: following(list, i == 0, item)}
		if item := followed(item); item.Kind == yaml.MappingNode {
			current.id = text(value(item, "id"))
			current.name = text(value(item, "name"))
		}
		parsed = append(parsed, current)
	}

	return parsed
}

// Find locates a 1-based line and column; a column of 0 is one that is not known. A line outside
// every job has no location, and a line in a job but in no step (or in a step that cannot be told
// from another) has the job alone.
func (w *Workflow) Find(line, column int) Location {
	j, ok := w.jobAt(line, column)
	if !ok {
		return Location{}
	}

	found := Location{Job: j.id, JobName: j.name}
	if s, ok := w.stepAt(j, line, column); ok {
		found.Step, found.StepName = s.id, s.name
	}

	return found
}

// Within says whether a line is in the job and step an exception names; either may be empty,
// meaning any. A job or step is named by its id, and only when no job (or, in the job, no step)
// has that id by its name: an id that is also somebody's name means the job it is the id of. A
// name that two jobs (or two steps of the job) share names none of them, so the locator has to
// use the id.
func (w *Workflow) Within(line, column int, jobWanted, stepWanted string) bool {
	j, ok := w.jobAt(line, column)
	if !ok || !named(jobWanted, j.id, j.name, w.jobLabels()) {
		return false
	}
	if stepWanted == "" {
		return true
	}

	s, ok := w.stepAt(j, line, column)

	return ok && named(stepWanted, s.id, s.name, j.stepLabels())
}

func (w *Workflow) jobAt(line, column int) (job, bool) {
	for _, j := range w.jobs {
		if line >= j.start && line <= j.end {
			return j, !sharedBefore(line, column, j.start, j.after) && !w.repeatedOutside(line, column, j.start, j.end)
		}
	}

	return job{}, false
}

func (w *Workflow) stepAt(j job, line, column int) (step, bool) {
	for _, s := range j.steps {
		if line >= s.start && line <= s.end {
			return s, !sharedBefore(line, column, s.start, s.after) && !w.repeatedOutside(line, column, s.start, s.end)
		}
	}

	return step{}, false
}

// repeatedOutside says whether the place is in a node that an alias repeats at a line outside
// start to end: what is found there may be about that other place.
func (w *Workflow) repeatedOutside(line, column, start, end int) bool {
	return slices.ContainsFunc(w.repeats, func(r repeat) bool {
		before := line == r.start && column > 0 && column < r.column

		return line >= r.start && line <= r.end && !before && slices.ContainsFunc(r.at, func(at int) bool { return at < start || at > end })
	})
}

// repeat is an anchored node that aliases repeat: from the anchor's line and column to its last
// line, and the lines it is repeated at.
type repeat struct {
	start, column, end int
	at                 []int
}

// repeats reads every anchored node under top, which ends before limit, that an alias repeats.
// An alias inside another repeated node is repeated wherever that node is.
func repeats(top *yaml.Node, limit int) []repeat {
	type alias struct {
		line   int
		inside []*yaml.Node
	}
	var anchored []*yaml.Node
	spans := map[*yaml.Node]repeat{}
	aliases := map[*yaml.Node][]alias{}

	var walk func(node *yaml.Node, limit int, inside []*yaml.Node)
	walk = func(node *yaml.Node, limit int, inside []*yaml.Node) {
		if node.Kind == yaml.AliasNode {
			aliases[node.Alias] = append(aliases[node.Alias], alias{node.Line, inside})

			return
		}
		if node.Anchor != "" {
			// The node's position is its anchor's: what is reported on what an alias repeats may
			// be reported there, while a key before it on the same line is not repeated.
			anchored = append(anchored, node)
			spans[node] = repeat{start: node.Line, column: node.Column, end: max(node.Line, limit-1)}
			inside = append(slices.Clone(inside), node)
		}
		// A mapping is read in pairs: a key and its value both end where the next key begins.
		width := 1
		if node.Kind == yaml.MappingNode {
			width = 2
		}
		for i, child := range node.Content {
			end := limit
			if next := i - i%width + width; next < len(node.Content) {
				end = node.Content[next].Line
				// Inside brackets the next one may begin on the line this one ends on.
				if node.Style&yaml.FlowStyle != 0 {
					end++
				}
			}
			if width == 2 && i%2 == 0 {
				end = child.Line + 1
			}
			walk(child, end, inside)
		}
	}
	walk(top, limit, nil)

	var found []repeat
	for _, node := range anchored {
		span := spans[node]
		seen := map[*yaml.Node]bool{}
		var at func(target *yaml.Node)
		at = func(target *yaml.Node) {
			if seen[target] {
				return
			}
			seen[target] = true
			for _, a := range aliases[target] {
				span.at = append(span.at, a.line)
				for _, outer := range a.inside {
					at(outer)
				}
			}
		}
		at(node)
		if len(span.at) > 0 {
			found = append(found, span)
		}
	}

	return found
}

// followed is the node an alias stands for, and any other node itself.
func followed(node *yaml.Node) *yaml.Node {
	if node != nil && node.Kind == yaml.AliasNode && node.Alias != nil {
		return node.Alias
	}

	return node
}

// label is the id and name of a job or step, for deciding what a locator names.
type label struct{ id, name string }

func (w *Workflow) jobLabels() []label {
	labels := make([]label, 0, len(w.jobs))
	for _, j := range w.jobs {
		labels = append(labels, label{j.id, j.name})
	}

	return labels
}

func (j job) stepLabels() []label {
	labels := make([]label, 0, len(j.steps))
	for _, s := range j.steps {
		labels = append(labels, label{s.id, s.name})
	}

	return labels
}

// named says whether a locator names the thing with this id and name among all of them.
func named(wanted, id, name string, all []label) bool {
	if wanted == "" {
		return true
	}

	owners := 0
	for _, other := range all {
		if other.id == wanted {
			owners++
		}
	}
	if owners > 0 {
		return owners == 1 && id == wanted
	}

	if name != wanted {
		return false
	}
	sharing := 0
	for _, other := range all {
		if other.name == wanted {
			sharing++
		}
	}

	return sharing == 1
}

// keyIndex is the index in a mapping's content of the key with this text, or -1.
func keyIndex(mapping *yaml.Node, key string) int {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Kind == yaml.ScalarNode && mapping.Content[i].Value == key {
			return i
		}
	}

	return -1
}

// nextLine is the line of the key after the one at index in a mapping, or fallback when it is
// the last: the point where what that key holds ends.
func nextLine(mapping *yaml.Node, index, fallback int) int {
	if index+2 < len(mapping.Content) {
		return mapping.Content[index+2].Line
	}

	return fallback
}

// value is the node a mapping holds under a key, or nil.
func value(mapping *yaml.Node, key string) *yaml.Node {
	index := keyIndex(mapping, key)
	if index < 0 {
		return nil
	}

	return mapping.Content[index+1]
}

// text is a scalar's text, and empty for anything else.
func text(node *yaml.Node) string {
	node = followed(node)
	if node == nil || node.Kind != yaml.ScalarNode {
		return ""
	}

	return node.Value
}

// lineCount is the number of the last line of the file, counted the way the YAML reader counts
// it: a line ending is a line feed, a carriage return, both together, or the Unicode next line,
// line separator or paragraph separator.
func lineCount(data []byte) int {
	lines := 0
	endedWithBreak := true

	for i := 0; i < len(data); {
		r, size := utf8.DecodeRune(data[i:])
		switch {
		case r == '\r' && i+1 < len(data) && data[i+1] == '\n':
			// The line feed that follows ends this line.
			endedWithBreak = false
		case r == '\n' || r == '\r' || r == 0x85 || r == 0x2028 || r == 0x2029:
			lines++
			endedWithBreak = true
		default:
			endedWithBreak = false
		}
		i += size
	}
	if len(data) > 0 && !endedWithBreak {
		lines++
	}

	return lines
}
