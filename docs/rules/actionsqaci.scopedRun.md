# actionsqaci.scopedRun

## What it forbids or requires

This page is the standard for when CI runs, and how much of it. CI should be as quick as
possible without any meaningful loss of protection. Every QA workflow decides the scope of a
change once, in a first job (the scope gate), and every other job acts on that answer:

| Scope     | When                                                       | What runs                                                                                    |
| --------- | ---------------------------------------------------------- | -------------------------------------------------------------------------------------------- |
| `docs`    | every changed file is documentation                        | the gate, and the repository-wide defences that judge documentation (record, suppression, summary, docs, ci); every other job is skipped (a reusable-workflow call or a matrix-named job runs and skips its steps) |
| `changed` | an ordinary push or pull request                           | the QA, scoped to what the change touches (the changed files or packages and their dependents) |
| `full`    | a named full-run trigger fires (below)                     | the full, comprehensive suite                                                                |

The named full-run triggers are the only reasons for a full run:

| Trigger          | Fires on                                                                                                  |
| ---------------- | --------------------------------------------------------------------------------------------------------- |
| `release-tag`    | a push of a tag                                                                                           |
| `release-pr`     | a pull request whose head branch is a release branch (`fullRun.releaseBranches`), or whose title matches `fullRun.releaseTitle` (default `^Release v?[0-9]+\.[0-9]+\.[0-9]+`; a Go regular expression, so write it in the syntax both Go and POSIX ERE read, as the reference workflow reads it with ERE); a push to the default branch is never full by itself |
| `release-branch` | a push to a release branch (`fullRun.releaseBranches`): the release being prepared |
| `manual`         | a run started by hand (`workflow_dispatch`)                                                               |
| `judge-change`   | a change to what judges everything: `.github/**` (workflows and this record), the QA and lint configuration (any `qa/` directory, `.golangci.*`), the pinned tool versions (`tools.lock`), each at the root or nested, the common dependency manifests and lock files (`go.mod`, `go.sum`, `package.json`, `composer.lock`, `Cargo.lock`, `pyproject.toml`, ...), and the files `fullRun.judgePaths` adds (anything else that judges the project). A directory named `qa` anywhere counts, so a change to documentation under `docs/qa/` is a full run. A diff cannot bound the effect of these |
| `scheduled`      | a scheduled run: the weekly safety net for drift no diff shows                                            |

`unknown-change` is not declared. It fires whenever the gate is not told which files changed (a
new branch, a base git cannot compare with), so a gate that cannot tell runs everything.

A push is measured from the right base: a pull request from its base, a push to the default
branch from the push before it, and a push to any other branch from its merge base with the default
branch, so the whole branch is judged and a documentation commit cannot carry an earlier red code
commit through. A gate that reads `github.event.before` and takes no `git merge-base` is reported
by `actionsqaci.docsOnlyPush`.

`actions-qa scope` makes the decision. It reads the changed files on standard input, one a line,
and is told the event, the refs and, for a pull request, its title (`--title`). It prints `scope=docs|changed|full` and `full-trigger=<name>`
for `$GITHUB_OUTPUT`. Documentation is what `actionsqaci.docsOnlyPush` defines it to be, and only
the triggers the project declares fire.

A workflow triggered on `pull_request`, or one with a scope gate, is a QA workflow, and the check
holds it to the standard:

- **It has a scope gate.** A job has a step with an `id` whose `run:` calls `actions-qa scope`,
  and a job output carries `steps.<id>.outputs.scope`. A pull-request workflow with no gate is
  reported at its `pull_request` trigger, unless the record declares that it runs in full on
  every change (below).
- **Every call's answer is read.** Each step that calls `actions-qa scope` is judged by itself:
  the later steps of its job choose by `steps.<id>.outputs.scope` (a step before it, or one with
  `if: false`, reads nothing), or a job that needs it chooses by a job output carrying it. Where
  the job has such an output and other jobs need it, its own reading is not enough: one of them
  has to choose by it (or all are declared indivisible). One whose answer nothing reads is
  reported at the job. The answer is followed into a job output through a later step's output,
  `env.<NAME>` written to `$GITHUB_ENV`, or a variable that captured it in the calling script; of
  several `NAME=value` words a print writes, only those that expand the answer carry it.
- **It runs in scope.** Some job's work is chosen by the scope beyond skipping documentation, or
  every job the gate scopes is declared indivisible (below). The scope chooses work when:
  - it is passed to a called workflow or an action (`with`), or given, in the step's own `env`, to
    an action other than preparation (an `env` of the job is given to every step, so it chooses
    nothing by itself);
  - an `if:` of the job or of a step compares it with `==` or `!=` (not `contains()`) with
    `'full'` or `'changed'`, in every branch of an `||` (so `|| true` chooses nothing), and that
    job or step does work: it calls a reusable workflow, runs an action other than
    preparation (`actions/checkout`, `actions/setup-*`, `actions/cache`,
    `actions/upload-artifact`, `actions/download-artifact`), or runs a command that is not a
    print or a no-op;
  - a script uses it to choose a command: the scope (written as `${{ }}`, or through an `env`
    variable of the job or step) is in the words of a command that is not a print or a no-op, or
    a test of it (`[`, `[[`, `test`, `case`) that names `full` or `changed` decides whether such a
    command runs: one chained after it with `&&` or `||`, in the `if` or loop it opens (up to the
    `fi` or `done` that closes it, on its line or below), or, for a `case`, in an arm whose pattern
    names `full` or `changed`. A print of it piped into such a command, or holding a
    command substitution, is a use. An assignment (`mode="$SCOPE"`) carries it to the variable for
    the lines after it; a print into `$GITHUB_ENV` carries it to the variable for the later steps
    of the job, and a print into `$GITHUB_OUTPUT` to the step's output for the later steps' `if:`,
    `env` and scripts.

  A print or a no-op (`echo`, `printf`, `:`, `true`, `false`, `sleep`, `cat`, `tee`, `break`, `continue`, `return`, by base name
  and through `command`, `builtin`, `env`, `exec` or `nohup`), a comment, an `env` entry nothing
  reads, a test of presence (`[ -n "$SCOPE" ]`) or of `docs` alone, a test whose answer a `;`
  discards, a test whose branches only print, a step or job that runs on `'full'` and only
  prepares and prints, and an `if:` that only compares with `'docs'` choose nothing: a read of the scope that
  changes nothing the job does is no read, and is reported like no read at all. The check reads
  the workflow as a whole, so one job whose work the scope chooses satisfies it; it cannot tell
  which job is the heavy one. A gate whose answer chooses nothing is reported, since every other
  change would then run the full suite.
- **No condition outside the named set.** An `if:` of a QA job (one whose `needs` names the
  gate) or of one of its steps that reads what started the run (`github.event_name`,
  `github.ref`, `github.ref_name`, `github.ref_type`, `github.head_ref`, `github.base_ref`, or any
  `github.event.*` field, in any case, with space around a dot or a property written as `['ref']`
  too, or that reads `github` or `github.event` whole or through a computed index) decides by
  itself when more runs, and is reported. Two guards name no
  full-run trigger and are allowed: the draft state (`github.event.pull_request.draft`) and where
  the branch lives (`github.event.pull_request.head.repo.fork`, `.full_name`). A job that does not need
  the gate, such as a publish job that needs the QA jobs and runs on a tag, is not judged
  (`dbf.json`, `scoped-run-publish-jobs-not-judged`). Nor are the `if:` conditions of a job that
  runs `actions-qa scope` itself: a later step there that decides on what started the run is not
  reported, since QA work cannot be told from a comment, an upload or a deploy.
- **Every stated trigger can fire.** When the record's `fullRun.triggers` names its triggers,
  `manual` needs `workflow_dispatch`, `scheduled` needs `schedule`, `release-pr` needs
  `pull_request`, `release-branch` needs `push`, and `release-tag` needs a `push` that admits tags; a trigger the workflow cannot
  fire is reported at `on:`. The default triggers are the project's, not every workflow's (another
  workflow may fire them), so a record that states none demands nothing of a workflow's `on:`.
- **A caller needs no gate.** A workflow whose every job calls a reusable workflow (`uses:`)
  has its scope job inside the called workflow and is not asked for one. A workflow that
  mixes calls with jobs of its own is.

That every other job skips documentation is `actionsqaci.docsOnlyPush`'s to report.

### Work no scope can narrow

Two shapes of work have no scoped form, and the record declares each, with a reason held to the
standard of an exception's hazard (`actionsqaci.unjustifiedException`). Nothing else excuses a QA
workflow from the standard, so one that never scoped itself is still reported.

- **A workflow that runs in full on every change by design.** Its input is not the changed
  files, so no scope can narrow it: a pull-request title check (the title decides the release), or
  a leak scan that must see documentation, the files a leak is most likely in. It has no gate, and
  the record lists it under `docsOnly.exempt`, the list of workflows that must run for
  documentation too; `actionsqaci.docsOnlyPush` reads the same entry. The check then asks no gate
  of it. A workflow listed there that has a gate anyway is held to the standard like any other.
- **A job with no partial form.** A long unattended install proves nothing done in part: it may
  skip documentation, and runs whole for every other change. It needs the gate, skips
  documentation by it, and the record names it under `fullRun.indivisible` by workflow and job id.
  A gate none of whose jobs reads its answer passes when every job it scopes (every job that needs
  it and skips documentation by it) is declared there; one undeclared job that reads nothing is
  still a finding. An entry that names no tracked workflow, a workflow with no gate, no job of it,
  a job that does not need the gate and skip documentation by it, or a job that reads the scope
  (and so has a partial form) is reported at the entry, under this identifier.

```yaml
version: 1
docsOnly:
  exempt:
    - workflow: .github/workflows/pr-title.yml
      reason: The title decides the release, so it is checked for every pull request, documentation included
    - workflow: .github/workflows/public-safety.yml
      reason: The leak scans must see every file a change publishes, prose and pasted logs above all
fullRun:
  indivisible:
    - workflow: .github/workflows/install.yml
      job: install
      reason: The install lane provisions a whole machine, and half an install proves nothing about the rest
```

Either entry is the honest form of what a nominal read (passing the scope to a step that only
prints it) pretends: the check reports the nominal read, and accepts the declaration.

### A repository with a scope gate of its own

A repository whose QA tool already decides between a full and a diff run (its own `--diff`
mode, its own list of what forces a full run) keeps the tool and lets `actions-qa scope` make the
decision: the gate runs `actions-qa scope`, and the QA job passes the answer to the tool, full for
`full` and the tool's diff mode for `changed`. The tool's own reasons for a full run become the
record's: the files that force one go in `fullRun.judgePaths`, the release branches in
`fullRun.releaseBranches`. A trigger the record cannot name is a full run the project decides by
itself, which this check exists to prevent.

Make the required status check a job that reports in every scope: one QA job whose arguments the
scope chooses, or a final job that always runs and judges the others (as this repository's `CI`
job does). A required check named for one mode (a `diff` job that a full run skips) never
reports when the scope is `full`, for example on a pull request that changes `.github/**`, which
is `judge-change` here even where the tool's own list differs, so the pull request waits for ever.
Moving the required checks to such a job is the change to make before adopting the gate, not an
exception to take.

The project record declares the triggers it uses. With no `fullRun` section they are
`release-tag`, `manual`, `judge-change` and `scheduled`:

```yaml
version: 1
fullRun:
  triggers: [release-pr, manual, judge-change, scheduled]
  releaseBranches: [chore/release]
  judgePaths: [internal/toolchain/manifest.json, scripts/**]
```

The record cannot lose protection:

- `judge-change` is always declared.
- `scheduled` is optional. A project that leaves it out may say why in `unscheduledReason`; a
  reason that is given is held to the standard of an exception's hazard.
- `release-pr` or `release-branch` needs `releaseBranches`, and `releaseBranches` needs one of them; `releaseTitle` needs `release-pr` and must be a regular expression.
- An unknown or repeated trigger, an empty list and a pattern GitHub's filter language cannot
  read are refused.
- An `indivisible` entry with no `workflow` or `job`, a `workflow` that is not a `.yml` or `.yaml`
  file directly in `.github/workflows`, and a job listed twice are refused.

## Hazard

A QA workflow that runs everything on every change spends runner minutes and the contributor's
waiting time on work that proves nothing new. It also queues every other change behind it. One
that decides by hand when to run more (`if: github.ref == 'refs/heads/main'`) has a full-run
policy nobody declared, and no two repositories agree on it. A workflow that never runs in full
misses what no diff shows: a changed linter configuration, a dependency bump, drift in a tool.

## Correct construction

```yaml
name: CI
on:
  push:
    branches: [main]
    tags: ["v*"]
  pull_request:
  workflow_dispatch:
  schedule:
    - cron: "17 3 * * 1"
permissions: {}
concurrency:
  group: ci-${{ github.workflow }}-${{ github.ref }}
  cancel-in-progress: true
jobs:
  scope:
    runs-on: ubuntu-latest
    timeout-minutes: 5
    permissions:
      contents: read
    outputs:
      scope: ${{ steps.gate.outputs.scope }}
      base: ${{ steps.gate.outputs.base }}
    steps:
      - uses: actions/checkout@<sha> # vX
        with:
          fetch-depth: 0
          persist-credentials: false
      - uses: LongTermSupport/actions-qa-ci@<commit of the release tag> # vX.Y.Z
        with:
          args: version
      - id: gate
        env:
          EVENT: ${{ github.event_name }}
          REF: ${{ github.ref }}
          HEAD_REF: ${{ github.head_ref }}
          TITLE: ${{ github.event.pull_request.title }}
          DEFAULT: ${{ github.event.repository.default_branch }}
          PR_BASE: ${{ github.event.pull_request.base.sha }}
          BEFORE: ${{ github.event.before }}
        run: |
          set -euo pipefail
          # A pull request is measured from its base. A push to the default branch from the push
          # before it (that line is often the dev line). A push to any other branch from its merge
          # base with the default branch: the whole branch, not the last push, so a documentation
          # commit cannot carry a red code commit through. No base to compare with (a new branch
          # with no merge base, a force push, a tag, a schedule): no files, which scope reads as
          # unknown-change and runs in full.
          base="$PR_BASE"
          if [ "$EVENT" = push ]; then
            if [ "$REF" = "refs/heads/$DEFAULT" ]; then
              base="$BEFORE"
            else
              base="$(git merge-base "origin/$DEFAULT" "$GITHUB_SHA" 2>/dev/null || true)"
            fi
          fi
          changed=""
          if [ -n "$base" ] && git cat-file -e "$base^{commit}" 2>/dev/null; then
            changed="$(git diff --name-only --no-renames "$base" "$GITHUB_SHA")"
          fi
          printf 'base=%s\n' "$base" >> "$GITHUB_OUTPUT"
          printf '%s\n' "$changed" |
            actions-qa scope --event "$EVENT" --ref "$REF" --head-ref "$HEAD_REF" --title "$TITLE" >> "$GITHUB_OUTPUT"
  test:
    needs: scope
    if: ${{ !cancelled() && needs.scope.outputs.scope != 'docs' }}
    runs-on: ubuntu-latest
    timeout-minutes: 20
    permissions:
      contents: read
    steps:
      - uses: actions/checkout@<sha> # vX
        with:
          fetch-depth: 0
          persist-credentials: false
      - env:
          SCOPE: ${{ needs.scope.outputs.scope }}
          BASE: ${{ needs.scope.outputs.base }}
        run: |
          if [ "$SCOPE" = changed ]; then
            make test-changed BASE="$BASE"
          else
            make test
          fi
```

The gate lists changes with `--no-renames`, which names both sides of a rename: a file moved
into `docs/` is also a file gone from the code (`actionsqaci.docsOnlyPush` reports a gate
without it).

The test job runs on `!cancelled()`, so a gate that fails leaves the scope empty. Empty is not
`docs`, so the job runs, and anything but `changed` is a full run: a broken gate costs time,
never protection. The refs reach the script through `env`, never written into it, because a
branch name is the author's to choose. How a scoped run picks its work (changed packages and
their dependents) is the project's; the check holds that the work reads the scope.

## Exceptions

A workflow that runs in full on every change by design, and a job with no partial form, are not
exceptions: the record declares them (above). A workflow that must not follow the standard for any
other reason takes an exception for this identifier and its path, stating a hazard, a scope and a
decision.

## Upstream

First-party. The check reads `if:` conditions and job outputs as text, not by evaluating them
(`dbf.json`, `scoped-run-expressions-not-evaluated`), reads a script line by line, not as a
shell would (`scoped-run-scripts-read-by-line`), and cannot see whether a scoped run
actually does less than a full one. It judges the conditions of QA jobs only, the jobs that need
the gate (`scoped-run-publish-jobs-not-judged`). It judges one workflow at a time, so it cannot
see that the project's default triggers (a tag, a manual run, a schedule) are fired by no
workflow at all; a project that wants that held states its `fullRun.triggers`, which each gated
workflow must then be able to fire.
