// Package exceptions applies the project record's exceptions to findings. A finding is excepted
// when an exception names its identifier and its path (or no path, which disables the defence
// everywhere) and, if it names a job or step, the place the finding is in. An excepted finding
// is kept and marked, never dropped, so the output can count it and the record can be audited.
package exceptions

import (
	"fmt"
	"slices"
	"strings"

	"github.com/LongTermSupport/actions-qa-ci/internal/finding"
	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
	"github.com/LongTermSupport/actions-qa-ci/internal/locate"
	"github.com/LongTermSupport/actions-qa-ci/internal/record"
	"github.com/LongTermSupport/actions-qa-ci/internal/registry"
)

// Result is the findings with the excepted ones marked, and, for each exception of the
// record in order, whether it matched any finding.
type Result struct {
	Findings []finding.Finding
	Matched  []bool
	// Idle are the jobs of the exceptions that list several which matched no finding, in the
	// order written.
	Idle []IdleJob
}

// IdleJob is one job an exception lists that excused nothing.
type IdleJob struct {
	// Exception is the index of the exception in the record.
	Exception int
	Job       string
}

// Apply marks the findings an exception covers. read returns the content of a repository file;
// it is asked for a file only when an exception that names a job or a step has to place a
// finding in it, and a failure to read it is an error: a finding that could not be judged is not
// passed on as if it had been. When several exceptions cover a finding, the first is the one it
// names, and all of them count as matched.
func Apply(rec *record.Record, findings []finding.Finding, read func(path string) ([]byte, error)) (Result, error) {
	result := Result{Findings: make([]finding.Finding, 0, len(findings)), Matched: make([]bool, len(rec.Exceptions))}
	workflows := map[string]*locate.Workflow{}
	used := map[IdleJob]bool{}

	workflow := func(path string) (*locate.Workflow, error) {
		parsed, cached := workflows[path]
		if !cached {
			content, err := read(path)
			if err != nil {
				return nil, fmt.Errorf("cannot read %s to place a finding in it: %w", path, err)
			}
			parsed = locate.Parse(content)
			workflows[path] = parsed
		}

		return parsed, nil
	}

	for _, f := range findings {
		for i, e := range rec.Exceptions {
			if e.ID != f.ID || (e.Path != "" && e.Path != f.Path) {
				continue
			}
			if e.Job != "" || e.Step != "" || len(e.Jobs) > 0 {
				placed, err := workflow(f.Path)
				if err != nil {
					return Result{}, err
				}
				if len(e.Jobs) > 0 {
					job := placed.Find(f.Line, f.Col).Job
					if !slices.Contains(e.Jobs, job) {
						continue
					}
					used[IdleJob{i, job}] = true
				} else if !placed.Within(f.Line, f.Col, e.Job, e.Step) {
					continue
				}
			}

			if !f.Excepted {
				f.Excepted = true
				f.ExceptionKey = fmt.Sprintf("%s:%d", record.Path, e.Line)
			}
			result.Matched[i] = true
		}
		result.Findings = append(result.Findings, f)
	}
	for i, e := range rec.Exceptions {
		for _, job := range e.Jobs {
			if !used[IdleJob{i, job}] {
				result.Idle = append(result.Idle, IdleJob{i, job})
			}
		}
	}

	return result, nil
}

// StaleJobs is a finding for each job an exception lists that excused nothing.
func StaleJobs(rec *record.Record, idle []IdleJob) []finding.Finding {
	var stale []finding.Finding
	for _, one := range idle {
		e := rec.Exceptions[one.Exception]
		stale = append(stale, staleFinding(e, fmt.Sprintf("exception %d (%s, in %s, job %s of its jobs) matched no finding; remove the job from the list", one.Exception+1, e.ID, e.Path, one.Job)))
	}

	return stale
}

func staleFinding(e record.Exception, message string) finding.Finding {
	return finding.Finding{
		ID:       firstparty.StaleException,
		Tool:     firstparty.Tool,
		Path:     record.Path,
		Line:     max(e.Line, 1),
		Col:      1,
		Severity: finding.SeverityError,
		Message:  message,
		DocPath:  registry.DocPath(firstparty.StaleException),
	}
}

// Stale is a finding for each exception that matched nothing, so that the record cannot
// outlive the code it was written for. matched has one entry per exception of the record.
func Stale(rec *record.Record, matched []bool) []finding.Finding {
	var stale []finding.Finding

	for i, e := range rec.Exceptions {
		// An exception that lists jobs is judged job by job (StaleJobs).
		if i < len(matched) && matched[i] || len(e.Jobs) > 0 {
			continue
		}
		stale = append(stale, staleFinding(e, fmt.Sprintf("exception %d (%s) matched no finding; remove it", i+1, describe(e))))
	}

	return stale
}

// describe says where an exception applies, for a message about it.
func describe(e record.Exception) string {
	if e.Path == "" {
		return e.ID + ", everywhere"
	}

	parts := []string{e.ID, "in " + e.Path}
	if e.Job != "" {
		parts = append(parts, "job "+e.Job)
	}
	if e.Step != "" {
		parts = append(parts, "step "+e.Step)
	}

	return strings.Join(parts, ", ")
}
