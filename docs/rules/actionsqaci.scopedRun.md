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
  reported at its `pull_request` trigger.
- **It runs in scope.** Some job's work uses the scope beyond skipping documentation: the answer
  is passed to a called workflow or action (`with`), written in a script, or reaches an `env`
  variable that a step's script then uses, or an `if:` of the job or a step chooses by `'full'` or
  `'changed'`. An `env` entry nothing reads, and an `if:` that only compares with `'docs'`, are not
  a use. The check reads the workflow as a whole, so one job that uses it satisfies it; it cannot
  tell which job is the heavy one. A gate whose answer is not used is reported, since every other
  change would then run the full suite.
- **No condition outside the named set.** An `if:` of a QA job (one whose `needs` names the
  gate) or of one of its steps that reads what started the run (`github.event_name`,
  `github.ref`, `github.ref_name`, `github.ref_type`, `github.head_ref`, `github.base_ref`, or any
  `github.event.*` field) decides by itself when more runs, and is reported. Two guards name no
  full-run trigger and are allowed: the draft state (`github.event.pull_request.draft`) and where
  the branch lives (`github.event.pull_request.head.repo.fork`, `.full_name`). A job that does not need
  the gate, such as a publish job that needs the QA jobs and runs on a tag, is not judged
  (`dbf.json`, `scoped-run-publish-jobs-not-judged`).
- **Every stated trigger can fire.** When the record's `fullRun.triggers` names its triggers,
  `manual` needs `workflow_dispatch`, `scheduled` needs `schedule`, `release-pr` needs
  `pull_request`, `release-branch` needs `push`, and `release-tag` needs a `push` that admits tags; a trigger the workflow cannot
  fire is reported at `on:`. The default triggers are the project's, not every workflow's (another
  workflow may fire them), so a record that states none demands nothing of a workflow's `on:`.
- **A caller needs no gate.** A workflow whose every job calls a reusable workflow (`uses:`)
  has its scope job inside the called workflow and is not asked for one. A workflow that
  mixes calls with jobs of its own is.

That every other job skips documentation is `actionsqaci.docsOnlyPush`'s to report.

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

A workflow that must not follow the standard takes an exception for this identifier and its path,
stating a hazard, a scope and a decision. A leak scan that must see every push lives in a
workflow of its own triggered on `push` alone, which this check does not hold to the standard,
and is exempt from `actionsqaci.docsOnlyPush` under `docsOnly.exempt`.

## Upstream

First-party. The check reads `if:` conditions and job outputs as text, not by evaluating them
(`dbf.json`, `scoped-run-expressions-not-evaluated`), and cannot see whether a scoped run
actually does less than a full one. It judges the conditions of QA jobs only, the jobs that need
the gate (`scoped-run-publish-jobs-not-judged`). It judges one workflow at a time, so it cannot
see that the project's default triggers (a tag, a manual run, a schedule) are fired by no
workflow at all; a project that wants that held states its `fullRun.triggers`, which each gated
workflow must then be able to fire.
