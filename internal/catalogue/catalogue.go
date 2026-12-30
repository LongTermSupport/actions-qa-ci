// Package catalogue holds the rules this build ships. It is the one place a rule is added to
// the program: every command that names a rule reads the registry built here.
package catalogue

import (
	"github.com/LongTermSupport/actions-qa-ci/internal/check"
	"github.com/LongTermSupport/actions-qa-ci/internal/firstparty"
	"github.com/LongTermSupport/actions-qa-ci/internal/lanes/actionlint"
	"github.com/LongTermSupport/actions-qa-ci/internal/lanes/zizmor"
	"github.com/LongTermSupport/actions-qa-ci/internal/output"
	"github.com/LongTermSupport/actions-qa-ci/internal/record"
	"github.com/LongTermSupport/actions-qa-ci/internal/registry"
)

// Rules returns the individual rules this build ships, in no particular order. The bundled
// backends and the first-party checks add theirs here as they arrive. known says whether an
// identifier belongs to a defence of this build, for the checks that read the project record;
// current gives the registry these rules are in, for the check that lists them.
func Rules(known func(id string) bool, current func() *registry.Registry) []registry.Rule {
	rules := append(actionlint.Rules(), absorbing(zizmor.Rules(), actionlint.Duplicates())...)
	rules = append(rules, firstparty.Rules(known)...)

	return append(rules, firstparty.AgentSummaryRule(known, current))
}

// absorbing marks, on each rule that owns a hazard actionlint also reports, which of actionlint's
// reports of it the lane drops.
func absorbing(rules []registry.Rule, duplicates []actionlint.Duplicate) []registry.Rule {
	for _, duplicate := range duplicates {
		for i := range rules {
			if rules[i].ID == duplicate.Owner {
				rules[i].Absorbs = append(rules[i].Absorbs, duplicate.Report)
			}
		}
	}

	return rules
}

// Lanes returns the analyses `check` runs, in the order it runs them. The actionlint lane
// carries ShellCheck's findings on the shell in run: steps; the first-party lanes check the
// project record and what is written from it. reg is the registry of this build's rules.
func Lanes(reg *registry.Registry) []check.Lane {
	known := func(id string) bool {
		_, ok := reg.Lookup(id)

		return ok
	}
	current := func() *registry.Registry { return reg }

	return []check.Lane{
		{
			Name:     "actionlint",
			Selects:  check.IsWorkflow,
			Run:      actionlint.Lint,
			Isolated: true,
			Covers:   check.Workflows,
		},
		{
			// zizmor is an executable that runs as a process of its own, and the lane judges how
			// that process ended (a signal or the time limit is no verdict), so it is not
			// isolated again in a child of this program.
			Name: "zizmor",
			Selects: func(path string) bool {
				return check.IsWorkflow(path) || check.IsActionFile(path) || check.IsDependabotFile(path)
			},
			Run:    zizmor.Lint,
			Covers: check.Workflows | check.Actions,
			NotRun: zizmorNotRun(),
			OptIn:  zizmorOptIn(),
			Enable: zizmor.Enabling,
		},
		{
			Name:    "firstParty",
			Selects: func(path string) bool { return path == record.Path },
			Run:     firstparty.CheckRecord(known),
		},
		{
			Name:    "templateDrift",
			Selects: func(path string) bool { return path == record.Path },
			Run:     firstparty.CheckTemplateDrift(known),
		},
		{
			Name:    "requiredChecks",
			Selects: func(path string) bool { return path == record.Path },
			Run:     firstparty.CheckRequiredChecks(known),
		},
		{
			// About the project, not one file: it runs whether or not the project has a record.
			Name:    "lintCoverage",
			Subject: record.Path,
			Selects: func(path string) bool { return path == record.Path },
			Run:     firstparty.CheckLintCoverage(known),
		},
		{
			// About the project's agent files, not one file: a stale summary is stale whether or
			// not the project has a record.
			Name:    "agentSummaryCurrent",
			Subject: record.Path,
			Selects: func(path string) bool { return path == record.Path },
			Run:     firstparty.CheckAgentSummaryCurrent(known, current),
		},
		{
			// A comment that tells a tool to leave a finding out: a suppression the project
			// record cannot see.
			Name:    "inlineSuppression",
			Selects: func(path string) bool { return check.IsWorkflow(path) || check.IsActionFile(path) },
			Run:     firstparty.CheckInlineSuppression,
			Covers:  check.Workflows | check.Actions,
			Guard:   true,
		},
		{
			// What starts a workflow, and how often: the trigger-hygiene checks.
			Name:    "docsOnlyPush",
			Selects: check.IsWorkflow,
			Run:     firstparty.CheckDocsOnlyPush(known),
			Covers:  check.Workflows,
		},
		{
			// The record's docsOnly inputs and exempt entries each name something real.
			Name:    "docsOnlyRecord",
			Selects: func(path string) bool { return path == record.Path },
			Run:     firstparty.CheckDocsOnlyPush(known),
		},
		{
			// A QA workflow runs in the scope of the change, in full only on a named trigger.
			Name:    "scopedRun",
			Selects: check.IsWorkflow,
			Run:     firstparty.CheckScopedRun(known),
			Covers:  check.Workflows,
		},
		{
			// The record's fullRun.indivisible entries each name a real indivisible job.
			Name:    "scopedRunRecord",
			Selects: func(path string) bool { return path == record.Path },
			Run:     firstparty.CheckScopedRun(known),
		},
		{
			Name:    "pushConcurrency",
			Selects: check.IsWorkflow,
			Run:     firstparty.CheckPushConcurrency,
			Covers:  check.Workflows,
		},
		{
			Name:    "workflowRunFanout",
			Selects: check.IsWorkflow,
			Run:     firstparty.CheckWorkflowRunFanout,
			Covers:  check.Workflows,
		},
		{
			Name:    "scheduleBudget",
			Selects: check.IsWorkflow,
			Run:     firstparty.CheckScheduleBudget(known),
			Covers:  check.Workflows,
		},
		{
			// A workflow a code change starts builds and tests on arm64 as well.
			Name:    "arm64Runner",
			Selects: check.IsWorkflow,
			Run:     firstparty.CheckArm64Runner,
			Covers:  check.Workflows,
		},
		{
			Name:    "nativeSuppressionConfig",
			Selects: check.IsNativeSuppressionConfig,
			Run:     firstparty.CheckNativeSuppressionConfig,
			Guard:   true,
		},
	}
}

// zizmorOptIn is each audit of zizmor's that the lane runs only where the project record asks.
func zizmorOptIn() []string {
	var ids []string
	for _, audit := range zizmor.Audits() {
		if audit.OptIn() {
			ids = append(ids, zizmor.ID(audit.Name))
		}
	}

	return ids
}

// zizmorNotRun is each audit of zizmor's that this build holds, with the reason.
func zizmorNotRun() []check.NotRun {
	var held []check.NotRun
	for _, audit := range zizmor.Audits() {
		if audit.Held != "" {
			held = append(held, check.NotRun{ID: zizmor.ID(audit.Name), Reason: audit.Held})
		}
	}

	return held
}

// Extensions returns the bundled tools this build runs, with the releases they are at, for a
// SARIF log to name.
func Extensions() []output.Extension {
	return []output.Extension{
		{Name: "actionlint", Version: actionlint.Version},
		{Name: "shellcheck", Version: actionlint.ShellcheckVersion()},
		{Name: "zizmor", Version: zizmor.Version()},
	}
}

// Families returns the families of rules this build ships: sets too large to register one rule
// at a time, which share a page.
func Families() []registry.Family {
	return actionlint.Families()
}

// Registry builds the registry of the rules this build ships. The checks that read the project
// record ask it which identifiers exist, so it is handed to them after it is built.
func Registry() (*registry.Registry, error) {
	var reg *registry.Registry
	known := func(id string) bool {
		if reg == nil {
			return false
		}
		_, ok := reg.Lookup(id)

		return ok
	}

	built, err := registry.NewWithFamilies(Families(), Rules(known, func() *registry.Registry { return reg })...)
	if err != nil {
		return nil, err
	}
	reg = built

	return reg, nil
}
