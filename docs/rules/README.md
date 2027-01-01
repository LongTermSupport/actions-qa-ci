# Rule identifiers

Generated from the registry; do not edit. Regenerate it with
`go test . -run TestTheIdentifierIndexIsCurrent -update`.

| Identifier | Standing instruction | Page |
| --- | --- | --- |
| `actionsqaci.actionlint.action` | uses: names a well-formed action reference with a version and valid inputs | [page](actionsqaci.actionlint.action.md) |
| `actionsqaci.actionlint.credentials` | Container and service credentials come from secrets, never as literals | [page](actionsqaci.actionlint.credentials.md) |
| `actionsqaci.actionlint.deprecated-commands` | No set-output, save-state, set-env or add-path workflow command | [page](actionsqaci.actionlint.deprecated-commands.md) |
| `actionsqaci.actionlint.env-var` | Environment variable names contain no space, = or & | [page](actionsqaci.actionlint.env-var.md) |
| `actionsqaci.actionlint.events` | on: names real webhook events with valid event configuration | [page](actionsqaci.actionlint.events.md) |
| `actionsqaci.actionlint.expression` | Every ${{ }} expression parses and type-checks, and none puts untrusted input into a script | [page](actionsqaci.actionlint.expression.md) |
| `actionsqaci.actionlint.glob` | Branch, tag and path filters are valid glob patterns | [page](actionsqaci.actionlint.glob.md) |
| `actionsqaci.actionlint.id` | Job and step IDs are unique and well formed | [page](actionsqaci.actionlint.id.md) |
| `actionsqaci.actionlint.if-cond` | An if: condition is not always true or always false | [page](actionsqaci.actionlint.if-cond.md) |
| `actionsqaci.actionlint.job-needs` | needs: names jobs that exist and form no cycle | [page](actionsqaci.actionlint.job-needs.md) |
| `actionsqaci.actionlint.matrix` | A matrix has no duplicate values and no combination that matches nothing | [page](actionsqaci.actionlint.matrix.md) |
| `actionsqaci.actionlint.permissions` | permissions: uses real scopes with read, write or none | [page](actionsqaci.actionlint.permissions.md) |
| `actionsqaci.actionlint.runner-label` | runs-on names a runner label that exists | [page](actionsqaci.actionlint.runner-label.md) |
| `actionsqaci.actionlint.shell-name` | A step's shell is one GitHub provides | [page](actionsqaci.actionlint.shell-name.md) |
| `actionsqaci.actionlint.syntax-check` | A workflow file is valid GitHub Actions workflow syntax | [page](actionsqaci.actionlint.syntax-check.md) |
| `actionsqaci.actionlint.workflow-call` | A reusable-workflow call passes the inputs and secrets the callee declares | [page](actionsqaci.actionlint.workflow-call.md) |
| `actionsqaci.agentSummaryCurrent` | The generated region of CLAUDE.md or AGENTS.md lists the defences this build has and what the project record narrows | [page](actionsqaci.agentSummaryCurrent.md) |
| `actionsqaci.arm64Runner` | Every job that runs steps, in every workflow whatever starts it, runs on arm64, unless the project record opts that job out with a reason | [page](actionsqaci.arm64Runner.md) |
| `actionsqaci.armProtection` | Under --online: the default branch is protected with required status checks, each job that has an arm64 leg has it required whenever another leg of it is, and every required check is one some job produces | [page](actionsqaci.armProtection.md) |
| `actionsqaci.artefactRetention` | An uploaded build artefact is kept for one or two days, written on the step, unless the project record says why longer | [page](actionsqaci.artefactRetention.md) |
| `actionsqaci.docsOnlyPush` | A push that changes only documentation runs nothing: every push-triggered workflow has a paths or paths-ignore filter that leaves docs out, or a first job running actions-qa scope that every other job skips on | [page](actionsqaci.docsOnlyPush.md) |
| `actionsqaci.eventConcurrencyKey` | A workflow that a branch push and a pull request both start, and that can cancel a run in progress, gives the two one concurrency group for a branch, and none where a job skips pushes off the default branch | [page](actionsqaci.eventConcurrencyKey.md) |
| `actionsqaci.inlineSuppression` | No comment tells zizmor, ratchet or ShellCheck to leave a finding out | [page](actionsqaci.inlineSuppression.md) |
| `actionsqaci.lintCoverage` | Every git-tracked file that is workflow-shaped or action-shaped is analysed, or declared unanalysed with a justification | [page](actionsqaci.lintCoverage.md) |
| `actionsqaci.nativeSuppressionConfig` | No tool's own configuration file suppresses a finding: zizmor's file, an actionlint ignore, a pinact ignore_actions | [page](actionsqaci.nativeSuppressionConfig.md) |
| `actionsqaci.pushConcurrency` | A workflow triggered by a push to the default branch has a concurrency group keyed so that runs on it collapse | [page](actionsqaci.pushConcurrency.md) |
| `actionsqaci.requiredChecks` | Every status check the project record requires is the name of a job in a workflow triggered on pull_request | [page](actionsqaci.requiredChecks.md) |
| `actionsqaci.scheduleBudget` | A workflow's cron schedules start no more runs a day than the budget, hourly unless the project record states less | [page](actionsqaci.scheduleBudget.md) |
| `actionsqaci.scopedRun` | A QA workflow has an actions-qa scope gate, runs in the scope of the change, and runs its full suite only on a named trigger the project declares | [page](actionsqaci.scopedRun.md) |
| `actionsqaci.shellcheck.SC<nnnn>` | Shell in a run: step has no ShellCheck error or warning | [page](actionsqaci.shellcheck.md) |
| `actionsqaci.singleDocument` | A workflow or action file holds one YAML document, so that nothing in it is left unanalysed | [page](actionsqaci.singleDocument.md) |
| `actionsqaci.staleException` | Every exception in the project record matches a finding in a full run | [page](actionsqaci.staleException.md) |
| `actionsqaci.templateDrift` | Each declared copy of a template is byte-identical to its source, and a missing source or copy is a finding | [page](actionsqaci.templateDrift.md) |
| `actionsqaci.unjustifiedException` | Every exception in the project record states a hazard, a scope and a decision, every unanalysed file a hazard and a scope, and every docsOnly input and exempt workflow and every indivisible job and long artefact retention a reason, none of them generic | [page](actionsqaci.unjustifiedException.md) |
| `actionsqaci.versionPin` | A full X.Y.Z version in the project record is the version of the program that checks it | [page](actionsqaci.versionPin.md) |
| `actionsqaci.workflowRunFanout` | A job started by workflow_run gates on an allowlist of the watched run's conclusions, so a cancelled run starts nothing | [page](actionsqaci.workflowRunFanout.md) |
