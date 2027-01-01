// Package record reads the project record, the one file in which a project states what it
// has accepted: the exceptions to the defences, each with its justification. Nothing else in
// the repository can suppress a finding.
package record

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v4"

	"github.com/LongTermSupport/actions-qa-ci/internal/finding"
)

// ErrInvalid marks a record that was read and is not a valid one, as opposed to a file that
// could not be read: the first is a mistake in the record, the second a fault of the machine.
var ErrInvalid = errors.New("the project record is not valid")

// InvalidError is a record that was read and is not a valid one, with each reason it was
// refused for. It matches ErrInvalid. The reasons can hold text from the record itself, so a
// caller that prints them escapes each one.
type InvalidError struct {
	// Path is the record file, once Load has read it; Parse knows no file.
	Path    string
	Reasons []string
}

func (e *InvalidError) Error() string {
	text := ErrInvalid.Error() + ":\n  - " + strings.Join(e.Reasons, "\n  - ")
	if e.Path != "" {
		text = e.Path + ": " + text
	}

	return text
}

// Is makes an InvalidError match ErrInvalid.
func (e *InvalidError) Is(target error) bool { return target == ErrInvalid }

func invalid(reasons ...string) *InvalidError { return &InvalidError{Reasons: reasons} }

// Unexceptable says whether an identifier belongs to a check on the record itself. Such a
// check cannot be excepted: an exception that silenced the judge of exceptions would be one
// nobody could judge.
func Unexceptable(id string) bool {
	return id == finding.ToolPrefix+".unjustifiedException" || id == finding.ToolPrefix+".staleException"
}

// Path is where a project keeps its record, relative to the repository root.
const Path = ".github/actions-qa-ci.yml"

// document is a record as the YAML decoder reads it, before its entries are checked.
type document struct {
	Version    string           `yaml:"version"`
	Analyse    analyseDocument  `yaml:"analyse"`
	Templates  []*Template      `yaml:"templates"`
	Required   []*RequiredCheck `yaml:"requiredChecks"`
	Exceptions []*Exception     `yaml:"exceptions"`

	DocsOnly       *docsOnlyDocument       `yaml:"docsOnly"`
	ScheduleBudget *scheduleBudgetDocument `yaml:"scheduleBudget"`
	FullRun        *fullRunDocument        `yaml:"fullRun"`

	ArtefactRetention []*RetentionEntry `yaml:"artefactRetention"`
}

// maxSize bounds a record: a file a person wrote is nowhere near it.
const maxSize = 1 << 20

// Record is a project's record. A field this build does not act on is not accepted, so a
// record never states something that is silently ignored.
type Record struct {
	// Version is the actions-qa-ci version the project pins.
	Version string `yaml:"version"`
	// VersionLine is where version is written in the record file.
	VersionLine int `yaml:"-"`
	// Analyse states which workflow-shaped files the project does not analyse.
	Analyse Analyse `yaml:"analyse"`
	// Templates declare the copies that have to stay byte-identical to a source.
	Templates []Template `yaml:"templates"`
	// RequiredChecks are the status check contexts the project requires before a merge.
	RequiredChecks []RequiredCheck `yaml:"requiredChecks"`
	Exceptions     []Exception     `yaml:"exceptions"`
	// DocsOnly says what a docs-only change is, for actionsqaci.docsOnlyPush.
	DocsOnly DocsOnly `yaml:"-"`
	// ScheduleBudget bounds a scheduled workflow's runs a day, for actionsqaci.scheduleBudget.
	ScheduleBudget ScheduleBudget `yaml:"-"`
	// FullRun says when a QA workflow runs its full suite, for actionsqaci.scopedRun.
	FullRun FullRun `yaml:"-"`
	// ArtefactRetention says which jobs keep artefacts longer than the standard, and why, for
	// actionsqaci.artefactRetention.
	ArtefactRetention []RetentionEntry `yaml:"-"`
}

// Template is a source file and the copies of it the project keeps, each of which has to be
// byte-identical to it.
type Template struct {
	Source string   `yaml:"source"`
	Copies []string `yaml:"copies"`

	// Line is where the entry starts in the record file.
	Line int `yaml:"-"`

	// null marks an entry written as nothing at all, which Parse reports once.
	null bool
}

// Exception is one accepted finding, or, with no path, one defence disabled everywhere.
type Exception struct {
	// ID is the identifier of the defence the exception is from.
	ID string `yaml:"id"`
	// Path is the file the exception applies to; empty for a defence disabled everywhere.
	Path string `yaml:"path"`
	// Job and Step narrow the exception to a job, and a step in it, by id or name.
	Job  string `yaml:"job"`
	Step string `yaml:"step"`
	// Jobs narrows an arm64Runner exception to several jobs of the file, each by its id, in place
	// of one entry for each.
	Jobs []string `yaml:"jobs"`
	// jobsWritten is the value of jobs as written, or nil when the key is absent: the decoder
	// reads an empty jobs as no key at all, which would excuse the whole file.
	jobsWritten *yaml.Node
	// Hazard says what the defence would report here, Scope why that is accepted only here,
	// and Decision where the acceptance was made.
	Hazard   string `yaml:"hazard"`
	Scope    string `yaml:"scope"`
	Decision string `yaml:"decision"`

	// Line is where the entry starts in the record file.
	Line int `yaml:"-"`

	// null marks an entry written as nothing at all (a bare dash, null or ~), which Parse
	// reports once and which has no fields to judge.
	null bool
}

// DisablesDefence says whether the exception turns a defence off everywhere rather than
// accepting a finding in one place.
func (e Exception) DisablesDefence() bool {
	return e.Path == ""
}

// Load reads and validates the record at path. Any problem is named by the file.
func Load(path string, known func(id string) bool) (*Record, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read the project record: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a file", path)
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read the project record: %w", err)
	}
	defer closeQuietly(file)

	data, err := io.ReadAll(io.LimitReader(file, maxSize+1))
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}

	rec, err := Parse(data, known)
	var refused *InvalidError
	if errors.As(err, &refused) {
		refused.Path = path

		return nil, refused
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	return rec, nil
}

// Parse reads a record and refuses anything that is not exactly well-formed, reporting every
// fault at once. known says whether an identifier belongs to a defence this build has. A
// refusal wraps ErrInvalid.
func Parse(data []byte, known func(id string) bool) (*Record, error) {
	if len(data) > maxSize {
		return nil, invalid(fmt.Sprintf("it is larger than %d bytes", maxSize))
	}

	// The structure is judged before anything is decoded, so what the decoder fills in is
	// exactly what this reader has seen: no alias, anchor, tag or merge key can carry a value
	// past it.
	layout, err := readLayout(data)
	if err != nil {
		return nil, err
	}

	doc := document{}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&doc); err != nil && !errors.Is(err, io.EOF) {
		return nil, invalid(err.Error())
	}
	if err := decoder.Decode(&yaml.Node{}); !errors.Is(err, io.EOF) {
		return nil, invalid("it has more than one document")
	}

	if len(layout.lines) != len(doc.Exceptions) || len(layout.templateLines) != len(doc.Templates) || len(layout.requiredLines) != len(doc.Required) || len(layout.unanalysedLines) != len(doc.Analyse.Unanalysed) || len(layout.includeLines) != len(doc.Analyse.Include) {
		return nil, invalid(fmt.Sprintf("cannot match %d exceptions, %d templates, %d required checks, %d unanalysed entries and %d included patterns to their %d, %d, %d, %d and %d lines",
			len(doc.Exceptions), len(doc.Templates), len(doc.Required), len(doc.Analyse.Unanalysed), len(doc.Analyse.Include),
			len(layout.lines), len(layout.templateLines), len(layout.requiredLines), len(layout.unanalysedLines), len(layout.includeLines)))
	}
	if len(layout.docsOnlyInputLines) != doc.DocsOnly.writtenInputs() || len(layout.docsOnlyExemptLines) != doc.DocsOnly.writtenExempt() {
		return nil, invalid(fmt.Sprintf("cannot match %d docsOnly inputs and %d exempt entries to their %d and %d lines",
			doc.DocsOnly.writtenInputs(), doc.DocsOnly.writtenExempt(), len(layout.docsOnlyInputLines), len(layout.docsOnlyExemptLines)))
	}
	if len(layout.indivisibleLines) != doc.FullRun.writtenIndivisible() {
		return nil, invalid(fmt.Sprintf("cannot match %d fullRun indivisible entries to their %d lines", doc.FullRun.writtenIndivisible(), len(layout.indivisibleLines)))
	}

	if len(layout.retentionLines) != len(doc.ArtefactRetention) {
		return nil, invalid(fmt.Sprintf("cannot match %d artefactRetention entries to their %d lines", len(doc.ArtefactRetention), len(layout.retentionLines)))
	}

	rec := &Record{
		Version:        doc.Version,
		VersionLine:    layout.versionLine,
		Exceptions:     make([]Exception, 0, len(doc.Exceptions)),
		Templates:      make([]Template, 0, len(doc.Templates)),
		RequiredChecks: make([]RequiredCheck, 0, len(doc.Required)),
		Analyse: Analyse{
			Include:    make([]Included, 0, len(doc.Analyse.Include)),
			Unanalysed: make([]Unanalysed, 0, len(doc.Analyse.Unanalysed)),
		},
	}
	budget, faults := scheduleBudgetFrom(doc.ScheduleBudget, layout.scheduleBudgetWritten)
	rec.ScheduleBudget = budget
	fullRun, nullIndivisible := fullRunFrom(doc.FullRun, layout.fullRunWritten, layout.indivisibleLines)
	rec.FullRun = fullRun
	faults = append(faults, nullIndivisible...)
	docsOnly, nullEntries := docsOnlyFrom(doc.DocsOnly, layout.docsOnlyInputLines, layout.docsOnlyExemptLines)
	rec.DocsOnly = docsOnly
	faults = append(faults, nullEntries...)
	retention, nullRetention := retentionFrom(doc.ArtefactRetention, layout.retentionLines)
	rec.ArtefactRetention = retention
	faults = append(faults, nullRetention...)
	if layout.versionTag != "" && layout.versionTag != "!!int" && layout.versionTag != "!!str" {
		faults = append(faults, fmt.Sprintf("version must be a whole number or text, not %s", layout.versionTag))
	}
	if layout.versionTag == "!!int" && !wholeNumber.MatchString(doc.Version) {
		faults = append(faults, fmt.Sprintf("version %q must be written as plain digits", doc.Version))
	}
	for i, entry := range doc.Analyse.Include {
		if entry == nil {
			faults = append(faults, fmt.Sprintf("include entry %d (line %d) is empty", i+1, layout.includeLines[i]))
			rec.Analyse.Include = append(rec.Analyse.Include, Included{Line: layout.includeLines[i], null: true})

			continue
		}
		rec.Analyse.Include = append(rec.Analyse.Include, Included{Path: *entry, Line: layout.includeLines[i]})
	}
	for i, entry := range doc.Analyse.Unanalysed {
		if entry == nil {
			faults = append(faults, fmt.Sprintf("unanalysed entry %d (line %d) is empty", i+1, layout.unanalysedLines[i]))
			rec.Analyse.Unanalysed = append(rec.Analyse.Unanalysed, Unanalysed{Line: layout.unanalysedLines[i], null: true})

			continue
		}
		entry.Line = layout.unanalysedLines[i]
		rec.Analyse.Unanalysed = append(rec.Analyse.Unanalysed, *entry)
	}
	for i, entry := range doc.Required {
		if entry == nil {
			faults = append(faults, fmt.Sprintf("required check %d (line %d) is empty", i+1, layout.requiredLines[i]))
			rec.RequiredChecks = append(rec.RequiredChecks, RequiredCheck{Line: layout.requiredLines[i], null: true})

			continue
		}
		entry.Line = layout.requiredLines[i]
		rec.RequiredChecks = append(rec.RequiredChecks, *entry)
	}
	for i, entry := range doc.Templates {
		if entry == nil {
			faults = append(faults, fmt.Sprintf("template %d (line %d) is empty", i+1, layout.templateLines[i]))
			rec.Templates = append(rec.Templates, Template{Line: layout.templateLines[i], null: true})

			continue
		}
		entry.Line = layout.templateLines[i]
		if written := layout.templateCopies[i]; written > len(entry.Copies) {
			faults = append(faults, fmt.Sprintf("template %d (line %d): copies has an empty entry", i+1, entry.Line))
		}
		rec.Templates = append(rec.Templates, *entry)
	}
	for i, entry := range doc.Exceptions {
		if entry == nil {
			faults = append(faults, fmt.Sprintf("exception %d (line %d) is empty", i+1, layout.lines[i]))
			rec.Exceptions = append(rec.Exceptions, Exception{Line: layout.lines[i], null: true})

			continue
		}
		entry.Line = layout.lines[i]
		entry.jobsWritten = layout.jobs[i]
		rec.Exceptions = append(rec.Exceptions, *entry)
	}

	faults = append(faults, rec.faults(known)...)
	if len(faults) > 0 {
		return nil, invalid(faults...)
	}

	return rec, nil
}

// layout is what the decoder does not keep: where each entry starts and what kind of scalar
// the version was written as.
type layout struct {
	lines []int
	// jobs is, for each exception, the value of its jobs key, or nil when it has none.
	jobs          []*yaml.Node
	templateLines []int
	requiredLines []int
	// unanalysedLines are the lines of the entries of analyse.unanalysed.
	unanalysedLines []int
	// includeLines are the lines of the entries of analyse.include.
	includeLines []int
	// docsOnlyInputLines and docsOnlyExemptLines are the lines of the entries of docsOnly.inputs
	// and docsOnly.exempt.
	docsOnlyInputLines, docsOnlyExemptLines []int
	// templateCopies is how many entries each template's copies list is written with, or -1
	// where it is not a list. The decoder turns a null entry into nothing, so only the node
	// tree can say that one was written.
	templateCopies []int
	versionTag     string
	versionLine    int
	// scheduleBudgetWritten says the scheduleBudget key is there, even with nothing under it.
	scheduleBudgetWritten bool
	// fullRunWritten says the fullRun key is there, even with nothing under it.
	fullRunWritten bool
	// indivisibleLines are the lines of the entries of fullRun.indivisible.
	indivisibleLines []int
	// retentionLines are the lines of the entries of artefactRetention.
	retentionLines []int
}

// writtenValue is the value a mapping gives the key, or nil when it does not have the key.
func writtenValue(mapping *yaml.Node, key string) *yaml.Node {
	if mapping.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return mapping.Content[i+1]
		}
	}

	return nil
}

// jobsFaults are what is wrong with an exception's jobs as written. A list may excuse only what
// one entry for each of its jobs would, so it is a list of literal job ids and nothing else.
func (e Exception) jobsFaults() []string {
	written := e.jobsWritten
	if written == nil {
		return nil
	}
	var faults []string
	if e.ID != finding.ToolPrefix+".arm64Runner" {
		faults = append(faults, "jobs is only for "+finding.ToolPrefix+".arm64Runner; write one entry for each job, with job")
	}
	if e.Path == "" {
		faults = append(faults, "jobs needs a path to be in")
	}
	if e.Job != "" || e.Step != "" {
		faults = append(faults, "jobs cannot be written with job or step")
	}
	if written.Kind != yaml.SequenceNode || len(written.Content) == 0 {
		return append(faults, "jobs must be a list of job ids")
	}
	listed := map[string]bool{}
	for i, item := range written.Content {
		switch {
		case item.Kind != yaml.ScalarNode || item.ShortTag() != "!!str" || !jobID.MatchString(item.Value):
			faults = append(faults, fmt.Sprintf("jobs entry %d %q is not a job id: letters, digits, - and _, not starting with a digit or -", i+1, item.Value))
		case listed[item.Value]:
			faults = append(faults, fmt.Sprintf("jobs names %s twice", item.Value))
		}
		listed[item.Value] = true
	}

	return faults
}

// writtenCopies is the number of entries in a template's copies list as written, or -1.
func writtenCopies(template *yaml.Node) int {
	if template.Kind != yaml.MappingNode {
		return -1
	}
	for i := 0; i+1 < len(template.Content); i += 2 {
		if template.Content[i].Value == "copies" && template.Content[i+1].Kind == yaml.SequenceNode {
			return len(template.Content[i+1].Content)
		}
	}

	return -1
}

func readLayout(data []byte) (layout, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return layout{}, invalid(err.Error())
	}
	if err := rejectIndirection(&root); err != nil {
		return layout{}, invalid(err.Error())
	}
	if len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return layout{}, nil
	}

	var found layout
	top := root.Content[0].Content
	for i := 0; i+1 < len(top); i += 2 {
		switch top[i].Value {
		case "version":
			found.versionLine = top[i].Line
			if top[i+1].Kind == yaml.ScalarNode {
				found.versionTag = top[i+1].ShortTag()
			}
		case "artefactRetention":
			if top[i+1].Kind != yaml.SequenceNode {
				continue
			}
			for _, item := range top[i+1].Content {
				found.retentionLines = append(found.retentionLines, item.Line)
			}
		case "scheduleBudget":
			found.scheduleBudgetWritten = true
		case "fullRun":
			found.fullRunWritten = true
			found.indivisibleLines = writtenEntries(top[i+1], "indivisible")
		case "analyse":
			found.unanalysedLines = writtenEntries(top[i+1], "unanalysed")
			found.includeLines = writtenEntries(top[i+1], "include")
		case "docsOnly":
			found.docsOnlyInputLines = writtenEntries(top[i+1], "inputs")
			found.docsOnlyExemptLines = writtenEntries(top[i+1], "exempt")
		case "exceptions":
			if top[i+1].Kind != yaml.SequenceNode {
				continue
			}
			for _, item := range top[i+1].Content {
				found.lines = append(found.lines, item.Line)
				found.jobs = append(found.jobs, writtenValue(item, "jobs"))
			}
		case "requiredChecks":
			if top[i+1].Kind != yaml.SequenceNode {
				continue
			}
			for _, item := range top[i+1].Content {
				found.requiredLines = append(found.requiredLines, item.Line)
			}
		case "templates":
			if top[i+1].Kind != yaml.SequenceNode {
				continue
			}
			for _, item := range top[i+1].Content {
				found.templateLines = append(found.templateLines, item.Line)
				found.templateCopies = append(found.templateCopies, writtenCopies(item))
			}
		}
	}

	return found, nil
}

var wholeNumber = regexp.MustCompile(`^[0-9]+$`)

// rejectIndirection refuses every part of YAML that lets a value reach the record from
// somewhere other than where it is written: aliases, anchors, merge keys, explicit tags, and
// keys that are not plain text. A hand-written record has no use for them, and each is a way
// for the decoder and this reader to disagree about what the record says.
func rejectIndirection(node *yaml.Node) error {
	switch {
	case node.Kind == yaml.AliasNode:
		return fmt.Errorf("line %d: an alias (*%s) is not supported; write the value out", node.Line, node.Value)
	case node.Anchor != "":
		return fmt.Errorf("line %d: an anchor (&%s) is not supported; write the value out", node.Line, node.Anchor)
	case node.Style&yaml.TaggedStyle != 0:
		return fmt.Errorf("line %d: an explicit tag (%s) is not supported", node.Line, node.Tag)
	}

	if node.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(node.Content); i += 2 {
			key := node.Content[i]
			if key.Kind == yaml.AliasNode {
				return fmt.Errorf("line %d: an alias (*%s) is not supported as a key; write the key out", key.Line, key.Value)
			}
			if key.Kind == yaml.ScalarNode && key.ShortTag() == "!!merge" {
				return fmt.Errorf("line %d: a merge key (<<) is not supported; write the values out", key.Line)
			}
			if key.Kind != yaml.ScalarNode || key.ShortTag() != "!!str" {
				return fmt.Errorf("line %d: a key must be plain text, not %s", key.Line, describe(key))
			}
		}
	}

	for _, child := range node.Content {
		if err := rejectIndirection(child); err != nil {
			return err
		}
	}

	return nil
}

func describe(node *yaml.Node) string {
	if node.Kind == yaml.ScalarNode {
		return node.ShortTag() + " " + node.Value
	}

	return "a collection"
}

func (r *Record) faults(known func(id string) bool) []string {
	var faults []string

	if strings.TrimSpace(r.Version) == "" {
		faults = append(faults, "version is missing: state the actions-qa-ci version the project pins")
	}

	faults = append(faults, analyseFaults(r.Analyse.Unanalysed)...)
	faults = append(faults, includeFaults(r.Analyse.Include)...)
	faults = append(faults, templateFaults(r.Templates)...)
	faults = append(faults, requiredCheckFaults(r.RequiredChecks)...)
	faults = append(faults, triggerFaults(r.DocsOnly, r.ScheduleBudget)...)
	faults = append(faults, fullRunFaults(r.FullRun)...)
	faults = append(faults, retentionFaults(r.ArtefactRetention)...)

	for i, e := range r.Exceptions {
		if e.null {
			continue // reported once, by Parse
		}
		where := fmt.Sprintf("exception %d (line %d)", i+1, e.Line)
		for _, fault := range e.shapeFaults(known) {
			faults = append(faults, where+": "+fault)
		}
	}

	return faults
}

func (e Exception) shapeFaults(known func(id string) bool) []string {
	var faults []string

	switch {
	case e.ID == "":
		faults = append(faults, "id is missing")
	default:
		if _, err := finding.ClassifyIdentifier(e.ID); err != nil {
			faults = append(faults, err.Error())
		} else if !known(e.ID) {
			faults = append(faults, fmt.Sprintf("id %q is unknown: no defence in this build has it", e.ID))
		} else if Unexceptable(e.ID) {
			faults = append(faults, fmt.Sprintf("id %q is a check on the record itself and cannot be excepted; fix the record", e.ID))
		}
	}

	if problem := pathProblem(e.Path); problem != "" {
		faults = append(faults, fmt.Sprintf("path %q %s", e.Path, problem))
	}
	if e.Path == "" && (e.Job != "" || e.Step != "") {
		faults = append(faults, "a job or step needs a path to be in")
	}

	return append(faults, e.jobsFaults()...)
}

// pathProblem says why a string cannot be a repository-relative file path, or returns "".
func pathProblem(path string) string {
	switch {
	case path == "":
		return ""
	case strings.HasPrefix(path, "/"):
		return "is absolute; use a path relative to the repository root"
	case strings.ContainsRune(path, '\\'):
		return "contains a backslash; use forward slashes"
	case strings.ContainsFunc(path, unicode.IsControl):
		return "contains a control character"
	case strings.ContainsAny(path, "*?[]{}"):
		return "contains a glob character; an exception names one file"
	}
	for _, segment := range strings.Split(path, "/") {
		if segment == ".." || segment == "." || segment == "" {
			return "is not a clean path inside the repository"
		}
	}

	return ""
}

func closeQuietly(file *os.File) {
	if err := file.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "actions-qa: cannot close %s: %v\n", file.Name(), err)
	}
}
