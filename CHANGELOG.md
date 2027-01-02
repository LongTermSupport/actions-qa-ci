# Changelog

## Unreleased

### Changed

- `zizmor` moves from 1.33.1 to 1.34.0.

## 0.8.11 — 2027-01-02

### Changed

- Breaking: a composite action whose `uses`, `with`, `script`, `run` or `shell` key is written as a
  YAML alias is now read through it, so what was passed over can be a finding. So are such keys, and
  `jobs` and `steps`, in a workflow step that names `actions/github-script` in another case.
- Breaking: `actionsqaci.scopedRun` now closes a `case` at an `esac` that follows `in`, `}`, `fi`,
  `done` or another `esac`, so a variable set outside the substitution that holds
  `actions-qa scope` is no longer taken for its answer.

### Fixed

- `actionsqaci.scopedRun` no longer ends a command substitution early at a `case` inside a subshell.
- A `${{` inside a string literal of an expression in a composite action is no longer judged as an
  expression of its own.
- The script column in an untrusted-input message counts characters, not bytes.

## 0.8.10 — 2027-01-02

### Changed

- Breaking: a workflow that writes input anyone can choose into the `script` of
  `actions/github-script` written in another case (`Actions/GitHub-Script@…`) is now a finding,
  `actionsqaci.actionlint.expression`, as it is where the name is in lower case.

### Fixed

- A composite action with no `run:` step no longer needs ShellCheck.
- A composite action whose `actions/github-script` script holds no expression is no longer named as
  analysed by no lane.

## 0.8.9 — 2027-01-02

### Changed

- Breaking: a composite action that hands `actions/github-script` a `script` with input anyone can
  choose written into it through `${{ }}` is now a finding, `actionsqaci.actionlint.expression`, as
  a workflow's step is. Pass the value through `env:` instead. A `script` that is not a string is an
  `actionsqaci.actionlint.syntax-check` finding.
- The note on standard error about a partly checked composite action now reads `only the scripts are
  checked in`.

## 0.8.8 — 2027-01-02

### Fixed

- `actionsqaci.scopedRun` reads a script past the line where it chooses work by the scope answer, so
  an output written after that is seen: such a workflow is no longer wrongly reported, and one whose
  output the jobs needing the gate ignore can newly be.
- `actionsqaci.scopedRun` no longer takes a quoted `)`, or the `)` of a pattern of a `case` written
  on one line with a one-word subject where a command starts, for the end of the substitution that
  runs `actions-qa scope`, nor a quoted `(` for one that keeps it open. Other ways of writing a
  `case` there, a multi-line one or `if case` among them, can still be reported.
- A composite action whose `using` is written as `!!binary` is now reported as unreadable instead of
  being passed over.
- The rule pages of the actionlint and ShellCheck findings no longer say that no exception can be
  recorded.

## 0.8.7 — 2027-01-02

### Changed

- Breaking: a composite action whose `run:` script writes input anyone can choose (an issue's title,
  a branch name) into itself through `${{ }}` is now a finding,
  `actionsqaci.actionlint.expression`, one for each place it is written. Pass the value through
  `env:` instead.

## 0.8.6 — 2027-01-02

### Fixed

- `actionsqaci.scopedRun` no longer takes a variable captured before the `actions-qa scope` call,
  in a substitution already closed, for its answer; such a workflow can newly be reported.
- `actionsqaci.eventConcurrencyKey` reads the two ways of writing a branch's name that give one
  value as one job group, so a job that shares it with a job of the other run can newly be reported.
- A composite action's `using` that is not a string is said to be so.

## 0.8.5 — 2027-01-02

### Changed

- Breaking: `actionsqaci.scopedRun` can newly fail. Each scope step of a job is judged by itself; a
  reading before the step, or in a step with `if: false`, is none; an answer carried to a job output
  through `$GITHUB_ENV` or a captured variable must be read by the jobs that need the gate; and only
  the `NAME=value` words that expand it carry it.

### Fixed

- `actionsqaci.scopedRun` counts a reading of the answer by index (`outputs['scope']`) and by a job
  that also runs `actions-qa scope`, and follows an answer the calling script captured into a job
  output that other jobs read.
- An exception naming a job or step no longer covers what stands before that job's or step's name on
  a line where another one ends, as brackets allow; such a finding can newly be reported.

## 0.8.4 — 2027-01-02

### Changed

- A composite action step whose `shell` cannot be read still has its script checked, so it can newly
  report a ShellCheck finding; every unreadable part of a step is reported, not only the first. An
  action or a `runs` that is not a mapping is said to be so.
- Breaking: `actionsqaci.eventConcurrencyKey` can newly fail. A group that can cancel a run in
  progress and writes `github.workflow_ref`, `github.workflow_sha`, `github.event.action`,
  `github.event.compare` or `github.event.pusher` as the whole of a `${{ }}` is now a finding: the
  push run and the pull request run get different groups.

### Fixed

- `actionsqaci.eventConcurrencyKey` no longer reports the group of a job that cannot run both for a
  pull request and for a push off the default branch (one that needs a skipped job, or whose `if:`
  rules one of the two out: `!= 'pull_request'`, a tag, another event, `main` or `master`), unless
  another job writes the same group and runs for the other. Nor does it read a group as shared where
  one of the five contexts above keeps the two apart.

## 0.8.3 — 2027-01-01

### Changed

- `actionsqaci.eventConcurrencyKey` can newly fail. Where a push and a pull request both start a
  workflow and a job skips pushes off the default branch, a concurrency group the two share is now a
  finding, whatever `cancel-in-progress` says: the run that skips can cancel or displace the one
  that does the check. The fix is to list only the default branch under `push: branches`, which is
  also what the rule now says, in place of one shared group, where such a workflow keys them apart.
  Only `main` and `master` are taken to be the default branch: a repository with another needs an
  exception for the workflow.

## 0.8.2 — 2027-01-01

### Fixed

- A composite action whose `runs`, `steps`, step, `run` or `shell` is of the wrong type is now an
  `actionsqaci.actionlint.syntax-check` finding (exit 1) where it is wrong, and its other steps are
  still checked. Before, the whole run ended with exit 3 as though the toolchain had failed. As a
  finding it can be excepted: a `syntax-check` exception covering an `action.yml` now silences what
  exit 3 could not.

## 0.8.1 — 2027-01-01

### Fixed

- An exception naming a `job`, `jobs` or `step` now works in a workflow that holds a YAML alias.
  Before, nothing in such a workflow was placed, so the findings stayed open and the exception was
  reported stale. A line inside an anchored node that an alias repeats elsewhere is still placed in
  neither, so a finding there can only be excepted by `path`.

## 0.8.0 — 2027-01-01

### Added

- An `actionsqaci.arm64Runner` exception may list the jobs it excuses, `jobs: [a, b]`, in place of
  one entry for each. Each id that excuses nothing is reported as stale.

### Fixed

- `actionsqaci.scopedRun` now judges each job that calls `actions-qa scope` by itself, and reports
  one whose answer nothing reads to choose work. A workflow can newly fail when such a job has a
  step with no `id`, an output nothing reads (even beside another call that is read), a step that
  only skips documentation by the answer, or an answer captured by the calling script or written
  only to `$GITHUB_ENV`. Give the step an `id` and let `steps.<id>.outputs.scope` choose the work.
  An output written again by a later step, or read as `outputs['scope']`, now counts. A gate job
  with an answer output that other jobs need is still reported when none of them chooses by it,
  whatever its own steps read.

## 0.7.14 — 2026-12-31

### Fixed

- The shell in the `run:` steps of a composite action is now checked by ShellCheck, as a
  workflow's steps are (lane `shellcheck`). A repository with a composite action can newly fail.

## 0.7.13 — 2026-12-31

### Fixed

- `actionsqaci.workflowRunFanout` no longer takes a `contains` of the conclusion compared with
  another call for a gate. Such a repository can newly fail.

## 0.7.12 — 2026-12-31

### Fixed

- `actionsqaci.scopedRun` reports an event condition written with space around a dot, or that reads
  `github` or `github.event` whole or through a computed index.
- `actionsqaci.pushConcurrency` and `actionsqaci.eventConcurrencyKey` read a property written as
  an index, such as `github['sha']`. Such a repository can newly fail.
- The same two rules accept the per-run-on-push shape, and a job's one-event condition, written
  that way or in another case.

## 0.7.11 — 2026-12-31

### Fixed

- `actionsqaci.scopedRun` reads an event condition without regard to case and with a property
  written as an index, such as `GitHub.Event_Name` or `github['ref']`. Such a repository can newly
  fail.
- The one-line summary of `actionsqaci.pushConcurrency` says the default branch, not `main`. A
  repository that keeps a generated agent summary fails `actionsqaci.agentSummaryCurrent` until it
  runs `actions-qa rules --write-agent-summary CLAUDE.md` (or `AGENTS.md`) again.

## 0.7.10 — 2026-12-31

### Fixed

- `actionsqaci.eventConcurrencyKey` judges a job's per-run concurrency group under a workflow's
  `concurrency`, which no rule reported. Such a repository can newly fail.
- `actionsqaci.eventConcurrencyKey` no longer reports the per-run-on-push shape that
  `actionsqaci.pushConcurrency` accepts where `master` stands for the default branch.

## 0.7.9 — 2026-12-31

### Fixed

- `actionsqaci.pushConcurrency` judges a push trigger whose `branches` filter names `master`, not
  only `main`. Such a repository can newly fail.
- `actionsqaci.armProtection` (`check --online`) reports a required check that only a workflow
  reports whose `pull_request` trigger does not start for every pull request to the branch. Such a
  repository can newly fail.
- A job that `needs` another is no longer taken to inherit its skip when its `if:` replaces the
  implied `success()`, as `!failure()` or `!success()` do (`actionsqaci.workflowRunFanout` and the
  documentation-skip checks). Such a repository can newly fail.
- `actionsqaci.workflowRunFanout` no longer takes a conclusion test that is compared again, such
  as `false == contains(…)` or `conclusion == 'success' == false`, for a gate. Such a repository
  can newly fail.
- `actionsqaci.workflowRunFanout` reads the conclusion test without regard to case, as GitHub
  does, so `== 'Failure'` is a gate.

## 0.7.8 — 2026-12-31

### Fixed

- `actionsqaci.workflowRunFanout` no longer takes a negated or compared test of the watched run's
  conclusion, such as `!(conclusion == 'success')`, for a gate. Such a repository can newly fail.
- `actionsqaci.workflowRunFanout` no longer passes a condition with an `||` arm that admits a
  watched run without testing its conclusion, such as a conclusion test `||` a test of the ref.
  Such a repository can newly fail. A `github.event_name` comparison is read either way round.
- `actionsqaci.scheduleBudget` counts a single cron value with a step, `0/1` included, from that
  value to the end of the field. Such a repository can newly fail.
- `actionsqaci.eventConcurrencyKey` reports a group built from `github.sha`, `run_id`,
  `run_number` or the pushed commit where `push` does not start on `main`: it differs between the
  push and the pull request of one branch. Such a repository can newly fail.

## 0.7.7 — 2026-12-30

### Fixed

- `actionsqaci.requiredChecks` no longer passes a `branches` filter that leaves `main` out only
  because a pattern also admits `master` (every branch, then `!main`). For an entry naming no
  branch, `master` now counts only when the filter names it; such a repository can newly fail.
- `actionsqaci.inlineSuppression` also judges a `run` key written as a YAML alias.

## 0.7.6 — 2026-12-30

### Fixed

- `actionsqaci.inlineSuppression` finds a ShellCheck directive that a `run:` value holds only
  once YAML decodes it (an escape, or two folded lines), which ShellCheck obeyed unreported.
  Such a repository can newly fail.
- `actionsqaci.agentSummaryCurrent` no longer takes a file whose markers are indented, or have
  space or a byte order mark around them, for one with no generated region; such a repository can
  newly fail, and `rules --write-agent-summary` refuses the file instead of adding a second region.
- `actionsqaci.requiredChecks` no longer passes a required check whose workflow's `pull_request`
  trigger does not start for every pull request to the branch (a `branches`, `branches-ignore`,
  `paths`, `paths-ignore` or `types` filter). Such a repository can newly fail. A default branch
  other than `main` or `master` has to be named in the record's entry. The pair of workflows that
  give one job name a `paths` and a `paths-ignore` filter now fails too: neither starts for every
  pull request.
- `scope` reads the names `git diff --name-only` writes in quotes (a byte outside ASCII, a quote),
  so a change to such a judge path is a full run. A line that opens a quote and is not a quoted
  name is an error. A documentation file with a quoted name is now recognised, so a change of it
  alone is `scope=docs`.

## 0.7.5 — 2026-12-30

### Fixed

- `check` no longer discards every finding when one lane fails: the other lanes run and their
  findings are printed, marked as from an incomplete run. The exit code is unchanged (3 or 4).

## 0.7.4 — 2026-12-30

### Fixed

- `actions-qa rule` exits 4, not 3, when a rule cannot reach a verdict, as `check` does.
- The action passes every line of its `args` input to `actions-qa`. Before, only the first line was
  read, so a flag or a file on a later line was silently left out; such a step may newly fail, or
  check less than before.
- `actionsqaci.docsOnlyPush`, and `actionsqaci.scopedRun` where it judges whether a job skips
  documentation, no longer read a negated group as the
  comparison inside it: `!(scope != 'docs')` runs for documentation and is now reported. A negated
  group holding the gate's answer is taken to skip documentation only when it is one comparison
  that documentation fails, and a group that is compared is not. So a condition that does skip
  documentation beside such a group, say `scope != 'docs' && !(x && scope == 'full')`, is newly
  reported.
- `actionsqaci.pushConcurrency` reads a context name in any case, as GitHub does, so a group built
  from `github.RUN_ID` is now reported.
- `actionsqaci.lintCoverage` reads a tracked YAML file up to 16 MiB (was 1 MiB), so a larger
  workflow-shaped file is now reported. A file over that, or one that cannot be opened, is now no
  verdict (exit 4) where it passed, unless `analyse.unanalysed` names it.
- `actionsqaci.armProtection` (under `--online`) now judges a matrix job with no name, or a name
  without an expression, by the check names GitHub gives it. Before, it skipped the first and
  read the second without its values, so a job may newly be reported, or newly pass.
- `actionsqaci.arm64Runner` converts a string compared with a number as a GitHub expression does:
  `'Infinity'` is infinity and `'.inf'` is no number. A job may newly be reported, or newly pass.
- It reads `0x` and `0o` numbers in 32 bits with a sign, and a decimal too large to hold as
  infinity, as GitHub does. A job may newly be reported, or newly pass.

## 0.7.3 — 2026-12-30

### Fixed

- `actionsqaci.arm64Runner` reads numbers in `exclude` and `include` comparisons as GitHub does:
  `010` is ten, and `1_000` is a string. A job may newly be reported, or newly pass.
- It no longer rules a later `include` out because an earlier, unread one gave only part of a value,
  so a job 0.7.2 passed may now be reported. A mapping or list an `include` may set to what it
  already holds stays known, so a job 0.7.2 reported may now pass for that reason.

## 0.7.2 — 2026-12-30

### Fixed

- **A job 0.7.1 passed may now be reported:** `actionsqaci.arm64Runner` matches a matrix
  `exclude` or `include` entry as GitHub does (part of a mapping or list, keys in any order,
  without regard to case, `1.2` equal to `1.20`). Before, it kept an arm64 combination that GitHub
  drops. Matrix names are read without regard to case, and a label that is still an expression is
  no longer read as a runner. An `include` that an unread value may match is no longer taken as
  unmatched, so what it would add or overwrite is treated as unknown.
- **Some jobs now pass that 0.7.1 reported:** `matrix.Runner` reads the key `runner`; an `include`
  naming part of a value, or in another case, joins the combination it matches; and an `exclude`
  that certainly differs in one key no longer depends on another key that is not read. An `include`
  with an equal number written otherwise now joins too, and a quoted `'true'` or `'false'` in an
  `exclude` no longer matches a boolean, so the combination is kept.
- `actionsqaci.arm64Runner` no longer reports a job because of a matrix `exclude` that a literal
  field already rules out, though another field beside it holds an expression.
- Its finding says when a matrix `exclude`, not the runner, is why a job is not taken to run on
  arm64.

## 0.7.1 — 2026-12-30

### Fixed

- **Some jobs now pass that 0.7.0 reported:** in a called workflow, a runner read with `fromJSON`
  through an input's default. And for an input with no default that the call does not pass,
  GitHub's empty value for its type (`false`, `0` or `''`) is now read, both as a whole value (for
  example one label of a `runs-on` list) and inside `fromJSON`.
- `actionsqaci.arm64Runner` no longer counts a combination that a matrix `exclude` may drop
  because it compares an expression the check has not read, so such a job is now reported.
- `actionsqaci.arm64Runner` reads `fromJSON(…)` over the inputs of a called workflow, with what
  the call passes, else the default, else GitHub's empty value for the input's type, so a job that runs on arm64 that way is no longer reported
  ([issue 120](https://github.com/LongTermSupport/actions-qa-ci/issues/120)). An exception
  recorded for such a finding is now stale: remove it.
- An `artefactRetention` entry for a file no lane reads is now a finding, and one whose `job` is
  not a job id, or whose `path` cannot be written on a line of the agent summary, makes the record
  invalid ([issue 118](https://github.com/LongTermSupport/actions-qa-ci/issues/118)).

## 0.7.0 — 2026-12-30

### Added

- `actionsqaci.versionPin`: where the project record's `version` is a full `X.Y.Z`, it is the
  release that runs, or that is a finding
  ([issue 110](https://github.com/LongTermSupport/actions-qa-ci/issues/110)). A whole number
  such as `version: 1` is not compared. A build with no release version says on standard error
  that it did not compare. **Upgrading turns a stale pin red:** a record that still names an
  earlier `X.Y.Z` is a finding until it names the release that runs, or says `version: 1`.
- `actionsqaci.artefactRetention`: a step that uploads a build artefact says it is kept for one
  or two days, or the project record says why longer
  ([issue 113](https://github.com/LongTermSupport/actions-qa-ci/issues/113)). **Upgrading brings
  this finding on existing steps:** every `actions/upload-artifact` step is reported whose
  `retention-days` is unset, `0`, more than 2 or an expression, and so is an
  `actions/upload-pages-artifact` step that writes `0`, more than 2 or an expression. The one-line fix is `retention-days: 1` under the step's `with:`. To keep an
  artefact longer, add an `artefactRetention` entry to `.github/actions-qa-ci.yml` with its
  `path`, `job`, `days` and `reason`.
- `actionsqaci.eventConcurrencyKey`: a workflow that a push to a branch and a `pull_request` both
  start, and that can cancel a run in progress, gives the two one concurrency group for a branch
  ([issue 98](https://github.com/LongTermSupport/actions-qa-ci/issues/98)). Expect new findings
  where the group uses `github.ref`; write `github.head_ref || github.ref_name`.
- `actionsqaci.singleDocument`: content after the first YAML document of a workflow or action
  file is reported, because no other check reads it
  ([issue 106](https://github.com/LongTermSupport/actions-qa-ci/issues/106)).

### Changed

- `actionsqaci.arm64Runner` judges a call to a `workflow_call`-only workflow of the same
  repository, with the inputs the call gives it
  ([issue 107](https://github.com/LongTermSupport/actions-qa-ci/issues/107)). Expect new findings
  where the called jobs do not run on arm64.
- `shellcheck` moves from v0.11.0 to v0.12.0.
- `zizmor` moves from 1.32.0 to 1.33.1.

### Fixed

- ShellCheck no longer judges a PowerShell script as bash where the job's runner is a matrix value
  that is Windows in every combination and no shell is named
  ([issue 111](https://github.com/LongTermSupport/actions-qa-ci/issues/111)). An exception recorded
  for such a finding is now stale: remove it.
- `actionsqaci.actionlint.expression` no longer reports `job.workflow_ref`, `job.workflow_sha`,
  `job.workflow_repository` or `job.workflow_file_path`, which GitHub documents
  ([issue 45](https://github.com/LongTermSupport/actions-qa-ci/issues/45)). An exception recorded
  for such a finding is now stale: remove it. Each is typed as a string, so a property read from
  one is reported ([issue 102](https://github.com/LongTermSupport/actions-qa-ci/issues/102)).

- **`actionsqaci.docsOnlyPush` judges the scope gate on `pull_request` too**
  ([issue 71](https://github.com/LongTermSupport/actions-qa-ci/issues/71)): a workflow with a scope
  gate and a `pull_request` trigger that documentation starts was not judged at all unless its `push`
  trigger did (a filter that leaves documentation out, or tags only) or the record's `docsOnly.events`
  named `pull_request`, so a skipped matrix job (one that reports no check of its own) went
  unreported and a documentation-only pull request could not merge once that check was required.
  The gate is now judged on `pull_request` by default; a workflow without a gate, and one whose
  `pull_request` filter leaves documentation out, gets no new finding. Expect new findings in a
  gated workflow whose jobs skip on the gate without `!cancelled()`, or that do not skip on it at
  all, or that skip a matrix job. `pull_request_target` is not judged.

## 0.6.1 — 2026-12-08

### Fixed

- **The release and update-tools pull requests say how to start their checks**
  ([issue 81](https://github.com/LongTermSupport/actions-qa-ci/issues/81), still open): the dispatch of
  `ci.yml` that 0.6.0 added did not unblock a pull request (its check runs sit on the head, but the pull
  request stays blocked until a `pull_request` run exists), so it is removed. A pull request opened with
  the workflow token starts no CI; close and reopen it to start the required checks. Starting them
  automatically needs a token that starts workflows (a GitHub App token or fine-grained PAT as a
  secret), which is the owner's decision.

## 0.6.0 — 2026-12-08

### Changed

- **`actionsqaci.arm64Runner` asks every job to run on arm64, not one job per workflow**
  ([issue 82](https://github.com/LongTermSupport/actions-qa-ci/issues/82)). Arm64 is the default and
  leaving it out is a decision: a job that runs steps and does not run on arm64 is a finding at the
  job's own key, in every workflow whatever starts it (a schedule, a manual run, a release,
  `workflow_run` as well as a push or pull request). A job that must not run on arm64, or builds and
  tests nothing, takes an exception in `.github/actions-qa-ci.yml` that names the workflow's `path`
  and the `job`, with its reason. A workflow only another workflow calls (`workflow_call` alone) is
  still not judged, and the gap is declared in `dbf.json`. A project that adopts this release adds
  an exception for each job it keeps off arm64, or moves the job to a matrix.

### Added

- **`actionsqaci.armProtection`, under `check --online`, with no record entry needed**
  ([issue 83](https://github.com/LongTermSupport/actions-qa-ci/issues/83)): the default branch
  requires at least one status check; a job with an arm64 leg has that leg required whenever another
  leg of it is; and every required check is one some job of a pull request workflow reports (a
  stale name is a finding). It runs as a second online lane, `armProtection`, beside
  `requiredChecksOnline`. An unreadable protection is no verdict, never clean.

### Fixed

- **`update-tools.yml` and `release.yml` commit through the API, so the commit is signed**
  ([issue 88](https://github.com/LongTermSupport/actions-qa-ci/issues/88)): a main that requires signed
  commits refused the unsigned commit git pushed as the bot. The branch is reset with the git refs API
  and the commit made with `createCommitOnBranch`, which GitHub signs.
- **The `actionsqaci.scopedRun` missing-gate finding names the section for a workflow that narrows its
  own work** ([issue 77](https://github.com/LongTermSupport/actions-qa-ci/issues/77), second fault):
  a repository with its own scope decision is pointed to "A repository with a scope gate of its own"
  on the rule page, not only to `docsOnly.exempt`, which is wrong for it.
- **`update-tools.yml` and `release.yml` start CI on the branch they open**
  ([issue 81](https://github.com/LongTermSupport/actions-qa-ci/issues/81)): a pull request opened
  with the workflow token starts no run, so the required checks never reported on it. Each now
  dispatches `ci.yml` on its branch.

## 0.5.0 — 2026-12-08

### Added

- **`actionsqaci.scopedRun` has an honest form for work no change scope can narrow**, declared
  in `.github/actions-qa-ci.yml` with a reason (judged by `actionsqaci.unjustifiedException`):
  - A workflow listed under `docsOnly.exempt` (one that must run for documentation too) runs in
    full on every change by design and is asked for no scope gate: a pull-request title check, a
    leak scan. A listed workflow that has a gate anyway is judged as before. An exempt entry now
    excuses nothing only when neither `actionsqaci.docsOnlyPush` nor the missing gate would be
    reported.
  - `fullRun.indivisible` names a job with no partial form by `workflow` and `job`, with its
    `reason`: a long install that may skip documentation but cannot run only what changed. A gate
    whose answer no job reads passes when every job it scopes is declared there. An entry that
    names no tracked workflow, a workflow with no gate, no job of it, a job that does not need the
    gate and skip documentation by it, or a job that reads the scope is reported at the entry, by
    a new `scopedRunRecord` lane on the record.
  - The rule page gives guidance for a repository whose QA tool has its own full or diff
    decision: feed it the gate's answer, move its full-run reasons into the record, and require a
    check that reports in every scope.

### Changed

- **`actionsqaci.scopedRun` reports a nominal read of the scope**: upgrading may turn a green run
  red. The scope must choose work: a print or a no-op of it (`echo`, `printf`, `:`, `true`,
  `false`, `sleep`, `cat`, `tee`, `break`, `continue`, `return`), a comment, a test of presence or of `docs` alone, a test whose
  answer a `;` discards, a test whose branches only print, and a step or job that runs on `'full'`
  and only prepares (checkout, setup, cache, artifacts) and prints are no read. A `case` counts
  only through an arm that names `full` or `changed`. An `if:` counts only when it compares the
  scope itself with `==` or `!=` with `'full'` or `'changed'` in every branch of an `||`. An action
  given the scope in its step's `env` now counts, as one given it through `with` did. Assignments, `$GITHUB_ENV` and `$GITHUB_OUTPUT` carry the scope to
  later lines and steps of the job. The script is read line by line, not as a shell would
  (`dbf.json`, `scoped-run-scripts-read-by-line`).

## 0.4.0 — 2026-12-08

### Added

- **`actionsqaci.arm64Runner`**, on by default: upgrading may turn a green run red. A workflow
  that a push, a pull request or a merge group starts (`push`, tag pushes included,
  `pull_request`, `pull_request_target`, `merge_group`), and that has a job running steps (a
  `run:` or `uses:` step), must run at least one such job on an arm64 runner. The check does not
  tell whether the steps build or test anything, so a labeler, a Pages deploy or an upload-only
  release is judged too.
  - arm64 runners: a label `arm64` or `aarch64`, the only way a `self-hosted` runner counts; and,
    for a runner without `self-hosted`, a GitHub-hosted label ending in `-arm`, or `macos-14`,
    `macos-15`, `macos-26`, `macos-latest` or a `macos-*-xlarge` label (`-large` and `-intel` are
    Intel).
  - The matrix is expanded into its combinations as GitHub documents it: the product less its
    `exclude` entries, each `include` added to every original combination it changes no original
    value of, or kept as a combination of its own. Each combination is judged by itself. A matrix reference in `runs-on`, a `runs-on`
    list or a group's `labels` (`matrix.<key>`, `matrix['<key>']`, or a field such as
    `matrix.platform.runner`) is read in the combination; a list value written as one label stands
    for its labels. A runner that cannot be read is not arm64, and the finding says so.
  - An arm64 combination counts only when its failure is visible: the job's `continue-on-error`
    is not true in it, and some step that runs code beyond preparation (`actions/checkout`,
    `actions/setup-*`, `actions/cache`, `actions/upload-artifact`, `actions/download-artifact`)
    has none either.
    `${{ matrix.<key> }}` is read in the combination, so an amd64-only experimental leg does not
    stop the arm64 legs counting.
  - A workflow that builds and tests nothing, or must not run on arm64, takes an exception for the
    identifier in `.github/actions-qa-ci.yml` stating why, by `path` or for the whole repository.
    The exception names no `job` or `step`: one that does matches nothing and is reported stale.
  - A job that calls a reusable workflow is not judged, and a job's `if:` is not read (both
    declared in `dbf.json`).

## 0.3.0 — 2026-12-05

### Added

- **The release triggers of the reference.** `fullRun.triggers` may name `release-branch`, a push to
  one of `releaseBranches`, which runs the full suite (the release being prepared); `release-pr`
  also fires on a pull request whose title matches `fullRun.releaseTitle` (default `^Release
  v?[0-9]+\.[0-9]+\.[0-9]+`, a Go regular expression). `actions-qa scope` takes the title as
  `--title`. `releaseBranches` is needed by either trigger and `releaseTitle` needs `release-pr`.

### Fixed

- A push to a branch other than the default is measured from its merge base with the default branch,
  not from the last push (`github.event.before`): a documentation-only commit pushed to a feature
  branch could hide an earlier red code commit of the same branch. The `scopedRun` example and this
  repository's own CI gate do so, and `actionsqaci.docsOnlyPush` reports a gate that reads
  `github.event.before` and takes no `git merge-base`.

- `actionsqaci.docsOnlyPush` reports a scope gate that lists the changed files with `git diff
  --name-only` or `--name-status` and no `--no-renames`. Without it a rename of `main.go` to
  `docs/main.go` lists only `docs/main.go`, which counts as documentation, so the removal of code was
  judged docs-only. The examples (the `scopedRun` page, the README) and this repository's own CI
  gate now pass `--no-renames`.

- `actionsqaci.docsOnlyPush` and `actionsqaci.scopedRun` read the scope gate by what it does, not by
  words. A job's skip condition must skip documentation (`!= 'docs'`, or `== 'changed'` or
  `'full'`): `== 'docs'`, a bare answer and `... || true` are reported. A job that skips on the gate
  must also run when the gate fails (`!cancelled()` or `always()` in its `if:`); before, a failed
  gate skipped it and it reported success. `echo actions-qa scope` is no gate. And the scope is
  read only when the work uses it: an `env` nothing reads and a step `if:` that only compares with
  `'docs'` no longer satisfy `scopedRun`. A gate job may be run as `go run ./cmd/actions-qa scope`,
  by a path or with a leading `VAR=value`.

- The default `judge-change` paths now cover what judges everything: `qa/**`, `.golangci.*` and
  `tools.lock`, at the root and nested (`**/qa/**`, `**/.golangci.*`, `**/tools.lock`), beside
  `.github/**`, `go.mod`, `go.sum`, `go.work` and the other manifests. Before, a project had to list
  its lint configuration and pinned tools in `fullRun.judgePaths`, and one that did not ran a
  scoped (changed-only) lint after editing the lint configuration. The scope page no longer says
  `.github/**` covers linter configuration. A repository that keeps such a file outside these
  paths still adds it to `judgePaths`.

- `actionsqaci.scopedRun` no longer reports three things that are not defects. A workflow whose
  every job calls a reusable workflow (`uses:`) is not asked for a scope gate: the called workflow
  has its own. A record that states no `fullRun.triggers` demands nothing of a workflow's `on:`
  (the defaults are the project's, and another workflow may fire them); one that states them is
  still held to each. `scheduled` is optional: leaving it out needs no `unscheduledReason`. And an
  `if:` is a full-run condition outside the named set only when it reads the event, the refs, the
  manual inputs or the schedule; a guard on `github.event.pull_request.draft` or `.head.repo.fork`
  is allowed.

- `actionsqaci.docsOnlyPush` and the `actionsqaci.scopedRun` standard no longer require a docs-only
  change to run "the gate alone". A job that reads the gate's answer in its own `env`, script,
  `with:` or step `if:` decides for itself what runs, and need not skip, so the repository-wide
  defences (record, suppression, summary, docs, ci) can run on documentation. A workflow in which no
  job reads the answer itself (the gate alone runs on documentation), in a repository that tracks `docs/defences/*.md` pages, is now reported: those
  pages are judged by defences the skip hides, and a broken page merged green.

- `actionsqaci.docsOnlyPush` reports a job that calls a reusable workflow (`uses:`), or a matrix job
  (unnamed, or named from its matrix), when it skips on the scope gate: a skipped caller reports no check of its own,
  so its nested required checks stay Expected and a docs-only change cannot merge. The job must run,
  pass the answer as an input (`with:`) and let the called workflow skip its steps; a caller that does
  is accepted without an `if:` of its own.

### Added

- The project record's `docsOnly.inputs` and `docsOnly.exempt` lists for
  `actionsqaci.docsOnlyPush`, each entry with a `reason`. An input (`path`, a path or pattern)
  names a documentation file the build or the tests read: it is no longer treated as
  documentation, so a workflow's filter may take it back in. An exempt entry (`workflow`, a file
  directly in `.github/workflows`) opts one workflow out of the check. A missing or generic reason
  is an `actionsqaci.unjustifiedException` finding. An input that matches no tracked file, and an
  exempt entry naming no tracked workflow or one a docs-only change does not start, is an
  `actionsqaci.docsOnlyPush` finding at the record. An empty list, a duplicate, an input that
  names a `docsOnly.paths` file or leaves nothing to probe, and an exempt entry outside
  `.github/workflows` are refused.
- `actions-qa scope --event E [--ref R] [--head-ref H]` reads the files a change touches, one a
  line on standard input, and prints `scope=docs|changed|full` and `full-trigger=<name>` for
  `$GITHUB_OUTPUT`. Documentation is what `actionsqaci.docsOnlyPush` defines (the record's
  `docsOnly.paths` and `docsOnly.inputs` included). A full run comes only from a named trigger the
  record declares (`release-tag`, `release-pr`, `manual`, `judge-change`, `scheduled`), or from
  `unknown-change` when no changed file is given.
- The project record's `fullRun` section: `triggers` (default `release-tag`, `manual`,
  `judge-change`, `scheduled`), `releaseBranches`, `judgePaths` and `unscheduledReason`.
  `judge-change` cannot be left out, leaving out `scheduled` needs a reason, and `release-pr`
  and `releaseBranches` need each other.
- `actionsqaci.docsOnlyPush` accepts a workflow that starts on every push, as one whose jobs are
  required checks must, when a first job runs `actions-qa scope` and exports the answer, and
  every other job needs it with an `if:` that reads the answer, or needs a job that does without
  `always()` or `cancelled()`. A skipped job reports success, so a docs-only commit passes at once.
  A gate whose answer is no job output, or is never consulted, is reported at the gate, and a job
  that does not skip at the job.
- `actionsqaci.scopedRun` holds every QA workflow (one triggered on `pull_request`, or with a
  scope gate) to one standard, written on its page: it has a scope gate, some job's work reads
  the scope, no QA job (one that needs the gate) or its steps has an `if:` that decides on what
  started the run, and every declared full-run trigger can fire. A publish job that does not
  need the gate is not judged. A pull-request workflow with no gate is now a finding.
  `release-pr` is a pull request whose head is a release branch; a push to the default branch
  is never a full run by itself.

## 0.2.0 — 2026-11-18

### Added

- `check --file <path>` checks one file from any working directory. The path is absolute or
  relative to the working directory, and the repository is the nearest directory above the file
  holding `.git` (a directory, or a worktree's or submodule's `.git` file). The run uses that
  repository's project record and `.github/actionlint.yaml` runner labels, and reports the file
  by its path there. `--format json` gives `id`, `path`, `line`, `col`, `severity`, `message`,
  `excepted` and `exceptionKey` for each finding. A file in no repository is refused with exit 2.

## 0.1.2 — 2026-11-18

### Changed

- `actionsqaci.pushConcurrency` accepts a run per push beside a shared group per pull request:
  a group whose per-run value sits only in the second arm of
  `github.event_name == 'pull_request' && <shared value> || <per-run value>`, with
  `cancel-in-progress: ${{ github.event_name == 'pull_request' }}`. A per-run group in any other
  form, or with any other `cancel-in-progress`, is still reported, and the finding now names the
  accepted shape. The expression is matched as text, not evaluated (a new known gap in
  `dbf.json`).

## 0.1.1 — 2026-11-18

### Changed

- `actionsqaci.actionlint.runner-label` accepts the custom self-hosted runner labels the project
  declares under `self-hosted-runner: labels:` in `.github/actionlint.yaml` (or `.yml`). A project
  on a self-hosted pool declares its labels once instead of seeing every job reported. The file's
  ignores and configuration variables are still not applied.

## 0.1.0 — 2026-11-18

### Added

- The repository floor: the Go module, the `actions-qa` command with `version [--json]` and
  `help`, the documented exit codes, the `dbf.json` conformance declaration and a continuous
  integration workflow.
- The `rules [--json]` and `rule-doc <id>` commands, the rule registry, and the generated
  identifier index under `docs/rules/` with a self-audit that every rule has a complete page.
- The actionlint backend, compiled in as a library: sixteen rules,
  `actionsqaci.actionlint.<kind>`, each with a page stating the correct construction and a red
  and a green fixture. The project's own actionlint configuration is deliberately not applied.
- ShellCheck on the `bash` and `sh` scripts in `run:` steps, through actionlint:
  findings are `actionsqaci.shellcheck.SC<nnnn>`, all codes sharing one page, at `warning` and
  above by default. The binary is pinned by sha256 in a manifest, verified before every run, and
  never taken from `PATH`; `actions-qa-dev fetch <dir>` downloads it for development.
- The project record, `.github/actions-qa-ci.yml`: a strict loader for its `version` and
  `exceptions`, and `actionsqaci.unjustifiedException`, which refuses an exception whose hazard,
  scope or decision is missing, generic, too short or points elsewhere. The record is read and
  checked; applying an exception to a finding comes with the `check` command.
- The `check` command: validates the project record, then runs the actionlint (with ShellCheck)
  and first-party lanes over the workflows, actions, Dependabot file and record the project has,
  or over the files named. `-t` picks lanes, `--format` and `ACTIONS_QA_FORMAT` pick the output.
  A failing lane stops the run with exit 3 and no findings; a file that cannot be read as a plain
  file is exit 4; a directory that is not the repository root is refused. A discovered file no
  lane analyses is named on standard error.
- Exceptions are applied. `check` marks a finding covered by an exception of the project record
  (same identifier and path, and the job and step if named) as excepted: counted, not listed. In
  a full run an exception that covers nothing is `actionsqaci.staleException`, at its line in the
  record. `rules` shows beside a defence the record turns off everywhere: a `narrowed:` line in
  the text format and a `narrowedBy` array on the entry in `--json`, absent when nothing narrows
  it; it reads the record in the working directory and refuses an invalid one. The two checks on
  the record itself cannot be excepted.
- `check` runs the actionlint lane on each file in a process of its own, with a two-minute time
  limit and a cap on its output. A workflow that crashes actionlint's parser or makes it run
  without end is exit 4, naming the lane and the file, and is never reported as clean; a lane
  that fails on its own account is exit 3. The `rule` harness still runs actionlint in its own
  process, which `dbf.json` declares.
- Two guards against suppression outside the project record. `actionsqaci.inlineSuppression`
  refuses a comment that tells a tool to leave a finding out (`# zizmor: ignore`,
  `# ratchet:exclude`, `# shellcheck disable=`) in a workflow or action, which closes the declared
  gap that a ShellCheck directive in a `run:` script went unreported.
  `actionsqaci.nativeSuppressionConfig` refuses a zizmor configuration file, an actionlint
  configuration with an `ignore` key and a pinact configuration with `ignore_actions`; `check`
  now looks for those files by default. The guards read files and do not lint them, so a
  composite action is still named as one no lane lints.
- `actionsqaci.templateDrift` and the record's `templates` section (a `source` and its `copies`):
  a copy that differs from its source in any byte is a finding at the copy, naming the first
  differing line, and a source or copy that is missing, not a plain file or over 1 MiB is a
  finding at the record, so renaming a copy cannot silence the check. Files are opened without
  blocking and without following a link, so a pipe in place of a copy is reported and never read.
  Whole-file comparison only; the design's `identical-except` mode is declared as a gap.
- `actionsqaci.requiredChecks` and the record's `requiredChecks` section (a `context` and an
  optional `branch`): a required status check that no job of a workflow triggered on
  `pull_request` produces is a finding at its entry in the record, saying why when a job nearly
  does (the workflow is not a pull request one, the job name holds an expression, or the job
  runs a matrix). A job's check run is its `name:` or else its id; a job that calls a reusable
  workflow produces contexts under `<name> / `. A workflow that cannot be read is a finding at
  that workflow. Comparing with the repository's real branch protection is declared as a gap.
- `actionsqaci.lintCoverage` and the record's `analyse.unanalysed` section: a tracked file that
  is workflow-shaped (top-level `on` and `jobs`) or action-shaped (`action.yml` with `runs`) and is
  neither in the default set nor declared with a justification is a finding at the file, and a
  declaration that excuses no file is a finding at its entry. The tracked files come from the
  repository's own index (versions 2 to 4, checked against its checksum; a split or sparse index is
  refused), so no `git` is run. `check` runs this lane once for the project, with or without a
  record.
- `check --online`: compares the record's `requiredChecks` with the branch protection and
  rulesets the repository really has (the lane `requiredChecksOnline`, reporting as
  `actionsqaci.requiredChecks`). A context the record requires and the protection does not, and
  one the protection requires and the record does not list, are findings. The token comes from
  `GITHUB_TOKEN` or `GH_TOKEN`, the repository from `GITHUB_REPOSITORY` and the API from
  `GITHUB_API_URL` (https only; the token is sent nowhere else, no redirect is followed, and it is
  never printed). A protection that cannot be read is exit 4. Without `--online` nothing reaches
  the network, and a run with required checks in its record says on standard error that the
  protection was not compared.
- `actions-qa rules --write-agent-summary <file>`: writes the active defences, and what the
  project record narrows, into a generated region of `CLAUDE.md` or `AGENTS.md` (between
  `<!-- actions-qa-ci:begin -->` and `<!-- actions-qa-ci:end -->`), keeping the rest of the file
  byte for byte. A file whose markers do not form one region is refused and left alone.
- `actionsqaci.agentSummaryCurrent`: the generated region of `CLAUDE.md` or `AGENTS.md` at the
  repository root has to be the one `rules --write-agent-summary` would write now (the defences
  of the build, and what the project record narrows); a stale region is a finding at its begin
  marker, markers that do not form one region a finding at the file. A file with no region is
  left alone. `check` runs the lane once for the project, with or without a record.
- The files `--sarif` and `--write-agent-summary` write are now replaced whole (written beside the
  file and moved into place, permissions kept) instead of truncated and rewritten, so a write
  that fails leaves the old file, and another name hard-linked to it keeps the old content.
- The record's `analyse.include` section: patterns of tracked `.yml` or `.yaml` files outside the
  default set that the project wants analysed (a shipped template, say). An included workflow is
  linted by actionlint and guarded against inline suppression; an included `action.yml` is
  guarded against inline suppression and named on standard error as linted by no lane, like a
  default-set action. Such a file can be named on the command line like any other. A pattern that
  names no such file is an `actionsqaci.lintCoverage` finding at its entry; a file asked for that
  is a link, is missing or has an unprintable name is exit 4.
- The `github` output format (`--format github`, or `ACTIONS_QA_FORMAT=github`): workflow
  annotations for the findings, ten of each level at most, then the full list as the `agent`
  format prints it. Every format now prints a path that starts `::` or `##[` quoted, so a file
  name cannot be read by the Actions runner as a workflow command.
- `check --sarif <file>`: writes the findings as one SARIF 2.1.0 log with a single run (driver
  `actions-qa-ci`, actionlint and ShellCheck as extensions with their versions, the upstream
  identifier in each result's properties). A finding covered by an exception stays in the log with
  an external suppression. The file is never written through a symbolic link or to a pipe, and a
  link in the repository cannot send it outside; a log that is asked for and cannot be written is
  exit 3. The `github` format says "1 warning annotation was left out" in the singular.
- The `rule <id> <path>` harness: runs one rule on one file and prints only that rule's
  findings, exiting 1 when it fires.
- The `text`, `agent` and `json` output formats, and the finding model with its identifier
  scheme.
- Four trigger-hygiene checks on every workflow, each reported at the workflow with the fix:
  - `actionsqaci.docsOnlyPush`: a push that changes only documentation starts no run. The push
    trigger's `paths` or `paths-ignore` filter is read as GitHub reads it (in order, `!`
    negation, last match wins) and must leave out each file of a docs-only change; re-including
    instruction Markdown such as `CLAUDE.md` is fine. The files are `README.md`, nested Markdown
    and anything under `docs/`, and the events `push`; the record's `docsOnly` section can add
    files (`paths`) and `pull_request` (`events`) but never remove a default.
  - `actionsqaci.pushConcurrency`: a workflow a push to `main` starts has a concurrency group, at
    the top or on every job, not built from a per-run value such as `github.sha`;
    `cancel-in-progress` stays the repository's choice.
  - `actionsqaci.workflowRunFanout`: a job started by `workflow_run` on a completed run gates on
    an allowlist of the watched run's conclusions, or inherits a gated job's skip, so a cancelled
    run starts nothing. A job that must see every conclusion takes an exception in the record.
  - `actionsqaci.scheduleBudget`: a workflow's crons start no more runs a day than the record's
    `scheduleBudget.maxRunsPerDay` (hourly unless stated; it cannot be raised above hourly, so a
    faster schedule takes an exception with its reason), and a cron that cannot be read is a
    finding.
- This repository's own CI no longer runs on a push to `main` that changes only documentation.
- Releases, and a one-step way to adopt one. A release publishes a bundle for `linux_amd64` and
  `linux_arm64` (`actions-qa`, the pinned tools and their licences, with ShellCheck's source
  named), `checksums.txt` and an `install.sh` that verifies the bundle before installing it.
  The composite action at the repository root (`uses: LongTermSupport/actions-qa-ci@<commit of a
  release tag>`) installs the release its `VERSION` file names, or the `version` input, and runs
  `actions-qa check --format github` (the `args` input). The version is decided from this
  changelog by `actions-qa-dev release next|cut|pending|notes`, and `actions-qa-dev fetch
  --platform` fetches another platform's tools. No SBOM or attestation is published yet
  (`dbf.json`).

### Changed

- `zizmor` moves from 1.31.1 to 1.32.0.
