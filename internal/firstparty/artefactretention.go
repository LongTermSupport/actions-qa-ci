package firstparty

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/LongTermSupport/actions-qa-ci/internal/check"
	"github.com/LongTermSupport/actions-qa-ci/internal/finding"
	"github.com/LongTermSupport/actions-qa-ci/internal/gitindex"
	"github.com/LongTermSupport/actions-qa-ci/internal/glob"
	"github.com/LongTermSupport/actions-qa-ci/internal/record"
)

// ArtefactRetention is the check that an uploaded build artefact is not kept longer than it is
// needed.
const ArtefactRetention = finding.ToolPrefix + ".artefactRetention"

// uploadAction is one of the actions that upload an artefact, by its name before the @ in lower
// case. shortByDefault says it keeps the artefact for a day when the step says nothing.
type uploadAction struct {
	name           string
	shortByDefault bool
}

var uploadActions = []uploadAction{
	{name: "actions/upload-artifact"},
	{name: "actions/upload-artifact/merge"},
	{name: "actions/upload-pages-artifact", shortByDefault: true},
}

// uploadStep is one step that uploads an artefact.
type uploadStep struct {
	job          string // empty in an action file
	line, column int
	// days is what retention-days asks for; written says it is there, and readable that it is a
	// number the file states.
	days              int
	written, readable bool
	shortByDefault    bool
}

// CheckArtefactRetention is the check on one workflow or action file: a finding at each step
// that uploads an artefact without saying it is kept for at most record.DefaultRetentionDays,
// or for at most what the record lets its job keep it. Given the project record itself, it is
// the check that each artefactRetention entry is one a step needs.
func CheckArtefactRetention(known func(id string) bool) func(file string) ([]finding.Finding, error) {
	return func(file string) ([]finding.Finding, error) {
		if file == record.Path {
			return checkRetentionRecord(known, file)
		}

		rec, err := loadRecord(known)
		if err != nil {
			return nil, err
		}
		steps, err := uploadSteps(file)
		if err != nil {
			return nil, err
		}

		var found []finding.Finding
		for _, step := range steps {
			allowance, recorded := rec.RetentionFor(filepath.ToSlash(file), step.job)
			problem := retentionProblem(step, allowance, recorded)
			if problem == "" {
				continue
			}
			f, err := newFinding(ArtefactRetention, file, step.line, step.column, problem+"; "+retentionFix(file, step))
			if err != nil {
				return nil, err
			}
			found = append(found, f)
		}
		finding.Sort(found)

		return found, nil
	}
}

// retentionProblem is what is wrong with how long a step keeps its artefact, or empty.
func retentionProblem(step uploadStep, allowance record.RetentionEntry, recorded bool) string {
	allowed := record.DefaultRetentionDays
	if recorded {
		allowed = allowance.Days
	}
	switch {
	case !step.written && step.shortByDefault:
		return ""
	case !step.written:
		return "this upload does not say retention-days, so the artefact is kept for the repository's setting, 90 days unless that was changed"
	case !step.readable:
		return "the retention-days of this upload is not a number written here, so how long the artefact is kept cannot be read"
	case step.days == 0:
		return "retention-days: 0 keeps the artefact for the repository's setting, 90 days unless that was changed"
	case step.days > allowed && recorded:
		return fmt.Sprintf("this upload keeps its artefact %d days, more than the %d the record allows it", step.days, allowed)
	case step.days > allowed:
		return fmt.Sprintf("this upload keeps its artefact %d days, more than %d", step.days, allowed)
	}

	return ""
}

// retentionFix says how to mend a step, and how to keep its artefact longer where the record
// can allow what it asks.
func retentionFix(file string, step uploadStep) string {
	fix := "add retention-days: 1 (or 2) under the step's with:"
	if step.written {
		fix = "set retention-days: 1 (or 2)"
	}
	if step.readable && step.days > record.MaxRetentionDays {
		return fmt.Sprintf("%s; an artefactRetention entry in %s allows at most %d days", fix, record.Path, record.MaxRetentionDays)
	}
	of := "path: " + filepath.ToSlash(file)
	if step.job != "" {
		of += ", job: " + step.job
	}

	return fmt.Sprintf("%s. To keep it longer, write the number of days there and record why in %s under artefactRetention: an entry with %s, days: <that number> and reason: \"<why>\", as `actions-qa rule-doc %s` shows", fix, record.Path, of, ArtefactRetention)
}

// uploadSteps are the steps of a workflow or an action file that upload an artefact. A file that
// is not a YAML mapping has none here; a file that cannot be read is an error.
func uploadSteps(file string) ([]uploadStep, error) {
	top, err := readWorkflow(file)
	if err != nil || top == nil {
		return nil, err
	}

	var found []uploadStep
	add := func(job string, owner *yaml.Node) {
		key, steps := entry(owner, "steps")
		if key == nil || steps.Kind != yaml.SequenceNode {
			return
		}
		for _, step := range steps.Content {
			if upload, ok := uploadStepOf(resolve(step)); ok {
				upload.job = job
				found = append(found, upload)
			}
		}
	}

	if key, jobs := entry(top, "jobs"); key != nil && jobs.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(jobs.Content); i += 2 {
			add(jobs.Content[i].Value, resolve(jobs.Content[i+1]))
		}
	}
	if key, runs := entry(top, "runs"); key != nil {
		add("", runs)
	}

	return found, nil
}

// uploadStepOf reads a step that uses one of uploadActions.
func uploadStepOf(step *yaml.Node) (uploadStep, bool) {
	key, uses := entry(step, "uses")
	if key == nil || uses.Kind != yaml.ScalarNode {
		return uploadStep{}, false
	}
	name := strings.Split(strings.ToLower(strings.TrimSpace(uses.Value)), "@")[0]
	at := slices.IndexFunc(uploadActions, func(a uploadAction) bool { return a.name == name })
	if at < 0 {
		return uploadStep{}, false
	}
	found := uploadStep{line: key.Line, column: key.Column, shortByDefault: uploadActions[at].shortByDefault}

	withKey, with := entry(step, "with")
	if withKey == nil || with.Kind != yaml.MappingNode {
		return found, true
	}
	for i := 0; i+1 < len(with.Content); i += 2 {
		// GitHub reads an input's name without regard to case.
		if !strings.EqualFold(with.Content[i].Value, "retention-days") {
			continue
		}
		value := resolve(with.Content[i+1])
		days, err := strconv.Atoi(strings.TrimSpace(value.Value))
		found.written = true
		found.readable = err == nil && days >= 0
		found.days = days
		found.line, found.column = with.Content[i].Line, with.Content[i].Column
	}

	return found, true
}

// judged says whether a lane reads the file: one of the default set, or a tracked one that
// analyse.include names.
func judged(rec *record.Record, file string) (bool, error) {
	if check.IsWorkflow(file) || check.IsActionFile(file) {
		return true, nil
	}
	// Another file of the default set is not widened into by analyse.include (scope.Resolve).
	if check.IsDefaultFile(file) || !slices.ContainsFunc(rec.Analyse.Include, func(i record.Included) bool { return i.Path != "" && glob.Match(i.Path, file) }) {
		return false, nil
	}
	root, err := workingRoot()
	if err != nil {
		return false, err
	}
	tracked, err := gitindex.Read(root)
	if err != nil {
		return false, err
	}

	return slices.ContainsFunc(tracked, func(e gitindex.Entry) bool { return e.IsRegular() && e.Path == file }), nil
}

// checkRetentionRecord reports each artefactRetention entry that no step needs.
func checkRetentionRecord(known func(id string) bool, recordFile string) ([]finding.Finding, error) {
	rec, err := record.Load(recordFile, known)
	if err != nil {
		return nil, err
	}

	var found []finding.Finding
	for i, e := range rec.ArtefactRetention {
		steps, err := uploadSteps(e.Path)
		missing := errors.Is(err, fs.ErrNotExist)
		if err != nil && !missing {
			return nil, err
		}
		read, err := judged(rec, e.Path)
		if err != nil {
			return nil, err
		}
		needed := slices.ContainsFunc(steps, func(s uploadStep) bool {
			return s.job == e.Job && s.written && s.readable && s.days > record.DefaultRetentionDays
		})
		if needed && read {
			continue
		}
		of := e.Path
		if e.Job != "" {
			of = "job " + e.Job + " of " + e.Path
		}
		message := fmt.Sprintf("artefactRetention entry %d (%s) is not needed: no upload there asks for more than %d days; remove it", i+1, of, record.DefaultRetentionDays)
		if missing {
			message = fmt.Sprintf("artefactRetention entry %d (%s) allows nothing: there is no such file; remove the entry, or name the file the upload is in", i+1, of)
		} else if !read && check.IsDefaultFile(e.Path) {
			// A file of the default set is not one analyse.include can add.
			message = fmt.Sprintf("artefactRetention entry %d (%s) allows nothing: no lane reads uploads in that file; remove the entry", i+1, of)
		} else if !read {
			message = fmt.Sprintf("artefactRetention entry %d (%s) allows nothing: no lane reads that file; track it and name it under analyse.include to have it judged, or remove the entry", i+1, of)
		} else if slices.ContainsFunc(steps, func(s uploadStep) bool {
			return s.job == e.Job && (!s.written && !s.shortByDefault || s.written && (!s.readable || s.days == 0))
		}) {
			message = fmt.Sprintf("artefactRetention entry %d (%s) is not used: the upload there does not write its days as a number from 1 up; write them on the step's retention-days (at most %d), or remove the entry", i+1, of, e.Days)
		}
		f, err := newFinding(ArtefactRetention, recordFile, max(e.Line, 1), 1, message)
		if err != nil {
			return nil, err
		}
		found = append(found, f)
	}
	finding.Sort(found)

	return found, nil
}
