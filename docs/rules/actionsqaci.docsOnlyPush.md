# actionsqaci.docsOnlyPush

## What it forbids or requires

A workflow triggered on `push` runs nothing for a push that changes only documentation. Either
its `push` trigger has a `paths` or `paths-ignore` filter that, read the way GitHub reads it,
leaves out every file of a docs-only change, or it starts on every push and a first job, the
gate, lets every other job skip a docs-only change (see "A workflow that must run on every push"
below).

The check does not compare patterns. It takes the files a docs-only change touches and asks, for
each one alone, whether GitHub would start the workflow: `paths` is read in order, a pattern
starting with `!` takes back what earlier ones matched and the last match decides; `paths-ignore`
leaves a file out when any of its patterns matches. One finding is reported for each trigger that
lets such a file through, at the trigger, naming the files.

The files are `README.md`, `notes/design.md`, `docs/guide/install.md` and
`docs/images/diagram.png` (Markdown at the root and deeper, and anything under `docs/`), and any
the project record's `docsOnly.paths` adds, less those a `docsOnly.inputs` entry names. A `push`
filtered to tags alone is not checked, since a branch push never starts it and GitHub applies no
path filter to a tag.

The record narrows the check in two ways only, and each entry states its reason:

- `docsOnly.inputs` names, by path or pattern, a documentation file that is a real input of the
  build or the tests: a README a test reads, pages embedded in the program. A file it names is not
  documentation to the check, so a workflow's filter may take it back in.
- `docsOnly.exempt` names a workflow in `.github/workflows` that must run for a docs-only change,
  such as a scan of what a push publishes or a check of a pull request's title. That workflow is
  not checked, and, since it runs in full on every change by design, `actionsqaci.scopedRun` asks
  no scope gate of it either.

A reason is held to the standard of an exception's hazard: missing, generic, a pointer to another
entry, or under 40 characters or 6 words is an `actionsqaci.unjustifiedException` finding. The
entries are refused, and the record with them, when a list is written empty, a pattern cannot be
used, an entry is listed twice, an input names a file `docsOnly.paths` adds, inputs take out every
file the check would probe, or an exempt entry is not a `.yml` or `.yaml` file directly in
`.github/workflows`. With the record, the check reports at the entry an input that matches no
tracked file, and an exempt entry that names no tracked workflow, or one that a docs-only change
does not start and that is no pull-request workflow without a scope gate (which
`actionsqaci.scopedRun` would report): an entry that names nothing would narrow the check for a
file added later without anyone deciding.

Only `push` is checked unless the record's `docsOnly.events` adds `pull_request`. A path filter on
a `pull_request` workflow whose job is a required status check leaves a docs-only pull request
waiting for a check that never reports, so filtering pull requests is the project's decision.

A workflow with a scope gate is judged on `pull_request` whatever `docsOnly.events` says, because
that is the event branch protection measures its required checks on: a job that skips on the gate
and is a matrix job, a caller of a reusable workflow, or one that needs a skipped job reports no
check of its own for a docs-only pull request. The pull request adds no "runs in full" finding to
a workflow without a gate, and `pull_request_target` is not judged.

## Hazard

Every push of a README fix, a design note or a plan document runs the whole pipeline: runner
minutes, a queue slot other changes wait behind, and on a shared self-hosted pool, capacity every
other repository needs. Nothing about the code changed, so the run proves nothing new.

## Correct construction

Leave documentation out and keep in the Markdown that changes how agents and tools behave, which
is code in all but extension:

```yaml
on:
  push:
    branches: [main]
    paths:
      - "**"
      - "!**.md"
      - "!docs/**"
      - "**/CLAUDE.md"
      - "**/AGENTS.md"
      - ".claude/**"
      - ".github/**"
```

A project whose documentation is part of the build (pages embedded in a program, a changelog a
release is cut from) re-includes those paths in the same way (`- "README.md"` after the
`"!**.md"` line, for a README a test reads), and declares them as inputs. When a
docs-only change also touches other files (plan folders, say), or pull requests should skip
documentation too, the record adds them; a workflow that must see every push is exempt:

```yaml
version: 1
docsOnly:
  paths: [CLAUDE/Plan/00001-example/notes.txt]
  events: [pull_request]
  inputs:
    - path: README.md
      reason: The usage test reads the README examples, so a change to them can break the build
  exempt:
    - workflow: .github/workflows/public-scan.yml
      reason: The public-safety scan has to see every file a docs-only push publishes
```

`paths-ignore: ["**.md", "docs/**"]` is enough when nothing needs re-including.

### A workflow that must run on every push

A path filter that starts no run is wrong where a branch requires the workflow's jobs as status
checks: a commit with no run never reports them, so a docs-only commit could never land. Such a
workflow starts on every push and skips its work instead. Its first job, the scope gate, runs
`actions-qa scope`, which prints `scope=docs` when every changed file is documentation by this
rule's own definition (below), and the job exports the answer. Every other job needs the gate and
skips on `docs`, or needs a job that does (a reusable-workflow call is the exception, below). GitHub reports a skipped job as successful, so a
docs-only change passes in the seconds the gate takes. Two kinds of job must not skip, because a
skipped job reports no check of its own: a call of a reusable workflow (`uses:` on the job) leaves
every nested check `<job> / <inner job>` Expected, and a matrix job whose `name:` is built from
the matrix (or no name at all) leaves one per entry. The rule checks that the answer reaches `with:`, not that the called workflow reads it. Run such a job, pass the answer as an input
(`with: scope: ${{ needs.<gate>.outputs.scope }}`) and let the called workflow skip its steps. The gate, the complete example workflow and
the standard for when the full suite runs are on the page of `actionsqaci.scopedRun`.

A job that reads the gate's answer anywhere but its own `if:` (an `env`, a script, a `with:` input,
a step's `if:`) decides for itself what a docs-only change runs, and need not skip. A workflow
whose every other job skips, in a repository that tracks defence pages (`docs/defences/*.md`), is
reported: those pages, and the generated agent summary, are read by defences (`gqaci.docs.orphan`,
`gqaci.docs.dangling`, `gqaci.summary.stale`) that `docs/**` hides from a Go-only run, so a broken
page merges green. The check judges one workflow at a time, and recognises the default
documentation directory `docs/defences`; a repository that runs the defences from another workflow
or keeps its pages elsewhere takes an exception for this workflow in the project record. Run the repository-wide stages on a docs-only change
(`go tool go-qa run -t record -t suppression -t summary -t docs -t ci`) and skip the rest.

A file is documentation to `actions-qa scope` when the `paths` filter
`["**.md", "docs/**", "!**/CLAUDE.md", "!**/AGENTS.md", "!.claude/**", "!.github/**"]` admits it
or the record's `docsOnly.paths` names it, and no `docsOnly.inputs` entry names it: the files the
check probes, so the gate and the check agree.

The check accepts a workflow with a gate when:

- a step of the gate job has an `id` and a `run:` that starts `actions-qa scope` as a command (a
  line that only echoes or comments its name is no gate), and an output of the job carries
  `steps.<id>.outputs.scope`; else it reports the gate;
- some job's `if:` reads that output (`needs.<gate>.outputs.<output>`); else it reports the gate,
  whose answer is never consulted;
- every other job either needs the gate and has an `if:` that skips documentation by it, or needs a
  job that skips and has no `always()` or `cancelled()` in its `if:` (nor `success()` or
  `failure()` that an `||` arm can do without, or negated), or reads the answer itself
  (above); else it reports that job.

An `if:` skips documentation when it compares the answer with `'docs'` for inequality (or with
`'changed'` or `'full'` for equality) and has no `|| true` branch. `== 'docs'`, a bare answer and
`!= 'docs' || true` are reported: the job runs, or runs only, for documentation.

A job that needs the gate directly must also run when the gate fails: write its `if:` as
`${{ !cancelled() && needs.<gate>.outputs.scope != 'docs' }}`. Without `!cancelled()` (or
`always()`), a failed gate skips the job, which reports success, so a broken gate runs nothing. An
empty answer is not `'docs'`, so the job then runs.

The gate must list the changed files with `git diff --name-only --no-renames`: without it git lists a
renamed file by its new name alone, so moving `main.go` to `docs/main.go` shows only `docs/main.go`,
which is documentation, and the removal of code is judged docs-only. A gate script that lists
files with `git diff --name-only` or `--name-status` and no `--no-renames` is reported at the
gate job. Only `git diff` in the gate step's own script is read: a listing made by another step,
by `git log`, `git show` or a variable holding the command is not seen.

The gate must also measure a push from the right base. A gate that reads `github.event.before` and
takes no `git merge-base` is reported: a push to a feature branch is then judged by its last
commit alone, so a documentation-only commit carries an earlier code commit of the branch through
unjudged. Take the merge base with the default branch for a push to any other branch, and the
`before` commit for a push to the default branch (which is often the dev line); the example on the
page of `actionsqaci.scopedRun` shows it.

The `if:` is read as text and not evaluated beyond that: a condition that is true or false by other
means (`dbf.json`, `scoped-run-expressions-not-evaluated`) is not caught.

## Exceptions

A workflow that must run on every push is listed under `docsOnly.exempt` with its reason. An
exception for this identifier and the workflow's path is accepted too, and states a hazard, a
scope and a decision.

## Upstream

First-party. The pattern language is GitHub's ("Filter pattern cheat sheet" in the workflow syntax
reference, <https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax#filter-pattern-cheat-sheet>),
implemented in `internal/ghfilter`.
