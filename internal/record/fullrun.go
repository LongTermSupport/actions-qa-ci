package record

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/LongTermSupport/actions-qa-ci/internal/finding"
	"github.com/LongTermSupport/actions-qa-ci/internal/ghfilter"
)

// The named triggers of a full run. A QA workflow runs its comprehensive suite only when one of
// these fires; every other change is checked in the scope of what it touches.
const (
	// TriggerReleaseTag is a push of a tag.
	TriggerReleaseTag = "release-tag"
	// TriggerReleasePR is a pull request from one of the record's release branches, or titled as a
	// release (ReleaseTitle).
	TriggerReleasePR = "release-pr"
	// TriggerReleaseBranch is a push to one of the record's release branches: the release being
	// prepared.
	TriggerReleaseBranch = "release-branch"
	// TriggerManual is a run started by hand (workflow_dispatch).
	TriggerManual = "manual"
	// TriggerJudgeChange is a change to what judges everything: workflows, QA configuration,
	// toolchain and dependency manifests. A diff cannot bound its effect.
	TriggerJudgeChange = "judge-change"
	// TriggerScheduled is a scheduled run, the safety net for drift no diff shows.
	TriggerScheduled = "scheduled"
	// TriggerUnknownChange is a run whose changed files are not known. It is not declared: a
	// gate that cannot tell what changed runs everything.
	TriggerUnknownChange = "unknown-change"
)

// The scope of a change: documentation alone, the files it touches, or the full suite.
const (
	ScopeDocs    = "docs"
	ScopeChanged = "changed"
	ScopeFull    = "full"
)

// namedTriggers are the triggers a record may declare, in the order they are listed.
var namedTriggers = []string{TriggerReleaseTag, TriggerReleasePR, TriggerReleaseBranch, TriggerManual, TriggerJudgeChange, TriggerScheduled}

// defaultTriggers are the triggers when the record states none: release-pr needs the record
// to name the release branches.
var defaultTriggers = []string{TriggerReleaseTag, TriggerManual, TriggerJudgeChange, TriggerScheduled}

// DefaultJudgePaths are the files a change to which is judge-change in every repository: the
// workflows, the project record and the other configuration under .github, the QA and lint
// configuration (a qa directory, golangci-lint's configuration), the pinned tool versions
// (tools.lock) and the common dependency manifests and lock files, each wherever it sits in the
// tree. The record's judgePaths adds the project's own.
var DefaultJudgePaths = []string{
	".github/" + dstar,
	dstar + "/qa/" + dstar,
	dstar + "/.golangci.*", dstar + "/tools.lock",
	dstar + "/go.mod", dstar + "/go.sum", dstar + "/go.work", dstar + "/go.work.sum",
	dstar + "/package.json", dstar + "/package-lock.json", dstar + "/npm-shrinkwrap.json", dstar + "/yarn.lock", dstar + "/pnpm-lock.yaml",
	dstar + "/composer.json", dstar + "/composer.lock",
	dstar + "/pyproject.toml", dstar + "/poetry.lock", dstar + "/uv.lock", dstar + "/requirements*.txt",
	dstar + "/Cargo.toml", dstar + "/Cargo.lock",
	dstar + "/Gemfile", dstar + "/Gemfile.lock",
}

// scopedRunID is the identifier of the defence the fullRun section configures.
const scopedRunID = finding.ToolPrefix + ".scopedRun"

// FullRun says when a QA workflow runs its full suite, for actionsqaci.scopedRun.
type FullRun struct {
	// Triggers are the named triggers the project uses.
	Triggers []string
	// ReleaseBranches are patterns (GitHub's filter language) of the branches a release-pr
	// pull request comes from.
	ReleaseBranches []string
	// ReleaseTitle is a regular expression (Go's syntax) for the title of a pull request that cuts
	// a release; DefaultReleaseTitle when the record gives none.
	ReleaseTitle string
	// JudgePaths are patterns (GitHub's filter language) of files that judge everything, beyond
	// DefaultJudgePaths.
	JudgePaths []string
	// UnscheduledReason says why the project has no scheduled full run; optional, and judged when given.
	UnscheduledReason string
	// Indivisible are the QA jobs that have no partial form: each skips documentation and runs in
	// full for every other change, with the reason.
	Indivisible []IndivisibleJob

	stated, triggersStated, branchesStated, judgeStated, titleStated, indivisibleStated bool
}

// IndivisibleJob is a job of a gated workflow that has no partial form, such as an install that
// proves nothing done in part: skipping documentation is the only scope it can honour. The
// reason is held to the standard of an exception's hazard.
type IndivisibleJob struct {
	Workflow string `yaml:"workflow"`
	Job      string `yaml:"job"`
	Reason   string `yaml:"reason"`

	// Line is where the entry starts in the record file.
	Line int `yaml:"-"`

	// null marks an entry written as nothing at all, which Parse reports once.
	null bool
}

// Faults lists what is wrong with the entry's reason, held to the standard of an exception's
// hazard.
func (j IndivisibleJob) Faults() []Fault {
	if reason := reasonFault(normalise(j.Reason), scopedRunID); reason != "" {
		return []Fault{{"reason", reason}}
	}

	return nil
}

// IsIndivisible says whether the record declares the job of the workflow at the
// repository-relative path indivisible.
func (f FullRun) IsIndivisible(workflow, job string) bool {
	return slices.ContainsFunc(f.Indivisible, func(j IndivisibleJob) bool { return !j.null && j.Workflow == workflow && j.Job == job })
}

// fullRunDocument is FullRun as the decoder reads it.
type fullRunDocument struct {
	Triggers          *[]string          `yaml:"triggers"`
	ReleaseBranches   *[]string          `yaml:"releaseBranches"`
	ReleaseTitle      *string            `yaml:"releaseTitle"`
	JudgePaths        *[]string          `yaml:"judgePaths"`
	UnscheduledReason *string            `yaml:"unscheduledReason"`
	Indivisible       *[]*IndivisibleJob `yaml:"indivisible"`
}

// writtenIndivisible is how many indivisible entries the decoded section holds.
func (doc *fullRunDocument) writtenIndivisible() int {
	if doc == nil || doc.Indivisible == nil {
		return 0
	}

	return len(*doc.Indivisible)
}

// fullRunFrom builds FullRun from what was decoded and the lines its indivisible entries are
// written on, with a fault for each entry written as nothing at all.
func fullRunFrom(doc *fullRunDocument, written bool, indivisibleLines []int) (FullRun, []string) {
	f := FullRun{stated: written}
	if doc == nil {
		return f, nil
	}
	if doc.Triggers != nil {
		f.Triggers, f.triggersStated = *doc.Triggers, true
	}
	if doc.ReleaseBranches != nil {
		f.ReleaseBranches, f.branchesStated = *doc.ReleaseBranches, true
	}
	if doc.ReleaseTitle != nil {
		f.ReleaseTitle, f.titleStated = *doc.ReleaseTitle, true
	}
	if doc.JudgePaths != nil {
		f.JudgePaths, f.judgeStated = *doc.JudgePaths, true
	}
	if doc.UnscheduledReason != nil {
		f.UnscheduledReason = *doc.UnscheduledReason
	}
	var faults []string
	if doc.Indivisible != nil {
		f.indivisibleStated = true
		for i, entry := range *doc.Indivisible {
			if entry == nil {
				faults = append(faults, fmt.Sprintf("fullRun: indivisible entry %d (line %d) is empty", i+1, indivisibleLines[i]))
				f.Indivisible = append(f.Indivisible, IndivisibleJob{Line: indivisibleLines[i], null: true})

				continue
			}
			entry.Line = indivisibleLines[i]
			f.Indivisible = append(f.Indivisible, *entry)
		}
	}

	return f, faults
}

// EffectiveTriggers are the stated triggers, or the default ones.
func (f FullRun) EffectiveTriggers() []string {
	if f.triggersStated {
		return f.Triggers
	}

	return defaultTriggers
}

// StatedTriggers are the triggers the record names itself, and whether it names any: a project that
// states them has chosen each, so a workflow that cannot fire one is wrong; the defaults belong to
// the project, not to every workflow.
func (f FullRun) StatedTriggers() ([]string, bool) { return f.Triggers, f.triggersStated }

// Declares says whether the project uses the named trigger.
func (f FullRun) Declares(trigger string) bool {
	return slices.Contains(f.EffectiveTriggers(), trigger)
}

// IsJudge says whether a change to the repository-relative path is judge-change.
func (f FullRun) IsJudge(p string) bool {
	for _, pattern := range append(slices.Clone(DefaultJudgePaths), f.JudgePaths...) {
		if ghfilter.Match(pattern, p) {
			return true
		}
	}

	return false
}

// DefaultReleaseTitle is the title of a pull request that cuts a release when the record names no
// other: "Release 1.2.3", with or without a v.
const DefaultReleaseTitle = `^Release v?[0-9]+\.[0-9]+\.[0-9]+`

// IsReleaseTitle says whether a pull request's title cuts a release.
func (f FullRun) IsReleaseTitle(title string) bool {
	pattern := DefaultReleaseTitle
	if f.titleStated {
		pattern = f.ReleaseTitle
	}
	re, err := regexp.Compile(pattern)

	return title != "" && err == nil && re.MatchString(title)
}

// IsReleaseBranch says whether a pull request from the branch is release-pr.
func (f FullRun) IsReleaseBranch(branch string) bool {
	return branch != "" && ghfilter.Included(f.ReleaseBranches, branch)
}

// fullRunFaults are what is wrong with the fullRun section. None may lose protection: judge-change
// is always declared, and a project with no scheduled full run says why.
func fullRunFaults(f FullRun) []string {
	var faults []string
	if f.triggersStated && len(f.Triggers) == 0 {
		faults = append(faults, "fullRun: triggers is empty; leave it out for the standard triggers, or name those the project uses")
	}
	for i, trigger := range f.Triggers {
		switch {
		case !slices.Contains(namedTriggers, trigger):
			faults = append(faults, fmt.Sprintf("fullRun: triggers entry %d %q is not one of %s", i+1, trigger, strings.Join(namedTriggers, ", ")))
		case slices.Index(f.Triggers, trigger) != i:
			faults = append(faults, fmt.Sprintf("fullRun: triggers names %s twice", trigger))
		}
	}
	triggers := f.EffectiveTriggers()
	if len(triggers) > 0 && !slices.Contains(triggers, TriggerJudgeChange) {
		faults = append(faults, "fullRun: triggers leaves out judge-change; a change to a workflow, the QA configuration or a dependency manifest can break what no diff shows, so it always runs the full suite")
	}

	scheduled := slices.Contains(triggers, TriggerScheduled)
	switch reason := reasonFault(normalise(f.UnscheduledReason), scopedRunID); {
	case scheduled && f.UnscheduledReason != "":
		faults = append(faults, "fullRun: unscheduledReason is given, but triggers names scheduled; remove one")
	case !scheduled && f.UnscheduledReason != "" && reason != "":
		faults = append(faults, "fullRun: unscheduledReason "+reason)
	}

	merges := slices.Contains(triggers, TriggerReleasePR)
	releases := merges || slices.Contains(triggers, TriggerReleaseBranch)
	switch {
	case releases && len(f.ReleaseBranches) == 0:
		faults = append(faults, "fullRun: triggers names release-pr or release-branch, so releaseBranches names the branches a release comes from")
	case !releases && f.branchesStated:
		faults = append(faults, "fullRun: releaseBranches is given, but triggers names neither release-pr nor release-branch; remove one")
	}
	switch {
	case f.titleStated && !merges:
		faults = append(faults, "fullRun: releaseTitle is given, but triggers does not name release-pr; remove one")
	case f.titleStated:
		if _, err := regexp.Compile(f.ReleaseTitle); err != nil || f.ReleaseTitle == "" {
			faults = append(faults, fmt.Sprintf("fullRun: releaseTitle %q is not a regular expression", f.ReleaseTitle))
		}
	}
	faults = append(faults, patternFaults("releaseBranches", f.ReleaseBranches)...)

	if f.judgeStated && len(f.JudgePaths) == 0 {
		faults = append(faults, "fullRun: judgePaths is empty; leave it out, or name the files beyond the defaults that judge everything")
	}
	faults = append(faults, patternFaults("judgePaths", f.JudgePaths)...)

	return append(faults, indivisibleFaults(f)...)
}

// indivisibleFaults are what is wrong with the indivisible entries as written. A reason is judged
// by Faults and reported as a finding; these are the shapes no reason can mend.
func indivisibleFaults(f FullRun) []string {
	var faults []string
	if f.indivisibleStated && len(f.Indivisible) == 0 {
		faults = append(faults, "fullRun: indivisible is empty; leave it out, or name the jobs that have no partial form")
	}
	listed := map[[2]string]bool{}
	for i, j := range f.Indivisible {
		if j.null {
			continue // reported once, by fullRunFrom
		}
		where := fmt.Sprintf("fullRun: indivisible entry %d (line %d)", i+1, j.Line)
		switch problem := pathProblem(j.Workflow); {
		case j.Workflow == "":
			faults = append(faults, where+": workflow is missing")
		case problem != "":
			faults = append(faults, fmt.Sprintf("%s: workflow %q %s", where, j.Workflow, problem))
		case !isWorkflowPath(j.Workflow):
			faults = append(faults, fmt.Sprintf("%s: %q is not a workflow; name a .yml or .yaml file directly in .github/workflows", where, j.Workflow))
		case j.Job == "":
			faults = append(faults, where+": job is missing; name the job by its id")
		case listed[[2]string{j.Workflow, j.Job}]:
			faults = append(faults, fmt.Sprintf("%s: job %s of %s is listed twice", where, j.Job, j.Workflow))
		}
		listed[[2]string{j.Workflow, j.Job}] = true
	}

	return faults
}

func patternFaults(key string, patterns []string) []string {
	var faults []string
	for i, p := range patterns {
		if p == "" || !ghfilter.Valid(p) {
			faults = append(faults, fmt.Sprintf("fullRun: %s entry %d %q is not a pattern GitHub's filter language can read", key, i+1, p))
		}
	}

	return faults
}

// Change is what a scope gate knows about the run it decides for: the event and refs GitHub
// names, and the files the change touches.
type Change struct {
	Event, Ref, HeadRef string
	// Title is the title of the pull request, empty for any other event.
	Title string
	Files []string
}

// ScopeOf decides the scope of a change, and for a full run the trigger that fired. Only the
// declared triggers fire, and unknown-change, when no changed file is known.
func (r *Record) ScopeOf(c Change) (string, string) {
	f := r.FullRun
	switch {
	case c.Event == "workflow_dispatch" && f.Declares(TriggerManual):
		return ScopeFull, TriggerManual
	case c.Event == "schedule" && f.Declares(TriggerScheduled):
		return ScopeFull, TriggerScheduled
	case c.Event == "push" && strings.HasPrefix(c.Ref, "refs/tags/") && f.Declares(TriggerReleaseTag):
		return ScopeFull, TriggerReleaseTag
	case c.Event == "pull_request" && f.Declares(TriggerReleasePR) && (f.IsReleaseBranch(c.HeadRef) || f.IsReleaseTitle(c.Title)):
		return ScopeFull, TriggerReleasePR
	case c.Event == "push" && f.Declares(TriggerReleaseBranch) && strings.HasPrefix(c.Ref, "refs/heads/") && f.IsReleaseBranch(strings.TrimPrefix(c.Ref, "refs/heads/")):
		return ScopeFull, TriggerReleaseBranch
	case len(c.Files) == 0:
		return ScopeFull, TriggerUnknownChange
	case slices.ContainsFunc(c.Files, f.IsJudge):
		return ScopeFull, TriggerJudgeChange
	case !slices.ContainsFunc(c.Files, func(p string) bool { return !r.DocsOnly.IsDocumentation(p) }):
		return ScopeDocs, ""
	}

	return ScopeChanged, ""
}
