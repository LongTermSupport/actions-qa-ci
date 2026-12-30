package record

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/LongTermSupport/actions-qa-ci/internal/finding"
)

// artefactRetentionID is the identifier of the defence the artefactRetention section configures.
const artefactRetentionID = finding.ToolPrefix + ".artefactRetention"

// The days an artefact may be kept: up to DefaultRetentionDays with nothing recorded, and never
// more than MaxRetentionDays, the most GitHub keeps one.
const (
	DefaultRetentionDays = 2
	MaxRetentionDays     = 400
)

// jobID is the form GitHub requires of a job's id.
var jobID = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)

// RetentionEntry says why one job, or one composite action, keeps an artefact longer than
// DefaultRetentionDays, and the most days it may ask for.
type RetentionEntry struct {
	// Path is the workflow or the action file, and Job the job of a workflow, by its id.
	Path string `yaml:"path"`
	Job  string `yaml:"job"`
	Days int    `yaml:"days"`
	// Reason is held to the standard of an exception's hazard.
	Reason string `yaml:"reason"`

	// Line is where the entry starts in the record file.
	Line int `yaml:"-"`

	// null marks an entry written as nothing at all, which Parse reports once.
	null bool
}

// Faults lists what is wrong with the entry's reason.
func (e RetentionEntry) Faults() []Fault {
	if e.null {
		return nil
	}
	if reason := reasonFault(normalise(e.Reason), artefactRetentionID); reason != "" {
		return []Fault{{"reason", reason}}
	}

	return nil
}

// RetentionFor is the entry for a job of a workflow, or for an action file with an empty job.
func (r *Record) RetentionFor(file, job string) (RetentionEntry, bool) {
	for _, e := range r.ArtefactRetention {
		if !e.null && e.Path == file && e.Job == job {
			return e, true
		}
	}

	return RetentionEntry{}, false
}

// retentionFrom builds the entries from what was decoded and the lines they are written on, with
// a fault for each entry written as nothing at all.
func retentionFrom(doc []*RetentionEntry, lines []int) ([]RetentionEntry, []string) {
	var entries []RetentionEntry
	var faults []string
	for i, entry := range doc {
		if entry == nil {
			faults = append(faults, fmt.Sprintf("artefactRetention: entry %d (line %d) is empty", i+1, lines[i]))
			entries = append(entries, RetentionEntry{Line: lines[i], null: true})

			continue
		}
		entry.Line = lines[i]
		entries = append(entries, *entry)
	}

	return entries, faults
}

// retentionFaults are the shapes of an entry that no reason can mend.
func retentionFaults(entries []RetentionEntry) []string {
	var faults []string
	listed := map[[2]string]bool{}
	for i, e := range entries {
		if e.null {
			continue // reported once, by retentionFrom
		}
		where := fmt.Sprintf("artefactRetention: entry %d (line %d)", i+1, e.Line)
		// analyse.include can have a file judged wherever it is, so any path of the right name can
		// be recorded. A file in the workflows directory is a workflow whatever it is called.
		action := isActionName(e.Path) && !isWorkflowPath(e.Path)
		switch problem := pathProblem(e.Path); {
		case e.Path == "":
			faults = append(faults, where+": path is missing")
		case problem != "":
			faults = append(faults, fmt.Sprintf("%s: path %q %s", where, e.Path, problem))
		case !strings.HasSuffix(e.Path, ".yml") && !strings.HasSuffix(e.Path, ".yaml"):
			faults = append(faults, fmt.Sprintf("%s: %q is not a .yml or .yaml file, so it is neither a workflow nor an action", where, e.Path))
		case action && e.Job != "":
			faults = append(faults, where+": an action file has no job; remove job")
		case !action && e.Job == "":
			faults = append(faults, where+": job is missing; name the job by its id")
		case e.Job != "" && !jobID.MatchString(e.Job):
			faults = append(faults, fmt.Sprintf("%s: job %q is not a job id: letters, digits, - and _, not starting with a digit or -", where, e.Job))
		case strings.ContainsFunc(e.Path, finding.IsControlOrSeparator) || strings.Contains(e.Path, "<!--") || strings.Contains(e.Path, "-->"):
			// The path is written into the agent summary, one line of markdown.
			faults = append(faults, fmt.Sprintf("%s: path %q holds a line separator or an HTML comment marker", where, e.Path))
		case e.Days <= DefaultRetentionDays || e.Days > MaxRetentionDays:
			faults = append(faults, fmt.Sprintf("%s: days must be from %d to %d; up to %d needs no entry", where, DefaultRetentionDays+1, MaxRetentionDays, DefaultRetentionDays))
		case listed[[2]string{e.Path, e.Job}]:
			faults = append(faults, where+": the same path and job are listed twice")
		}
		listed[[2]string{e.Path, e.Job}] = true
	}

	return faults
}

// isActionName says whether a file is named as an action is.
func isActionName(file string) bool {
	name := path.Base(file)

	return name == "action.yml" || name == "action.yaml"
}
