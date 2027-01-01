# actionsqaci.arm64Runner

## What it forbids or requires

Every job that runs steps runs on an arm64 runner, in every workflow, whatever starts it: a push
or a pull request, and equally a schedule, a manual run, a release or `workflow_run`. A job runs
steps when it has a step with `run:` or `uses:`. The check does not try to tell whether those steps
build or test anything: building and testing is why the rule exists, not what it reads. Arm64 is
the default and leaving it out is an explicit decision: a job that must not run there takes an
exception with its reason (see Exceptions). A job with no step is not judged.

A workflow that only another workflow calls (`workflow_call` alone) is judged from the jobs that
call it, by the path `./.github/workflows/<name>` or `$/.github/workflows/<name>`, through any
chain of calls; a workflow with a `workflow_call` and another trigger is judged by itself. An
`inputs.<name>` that is a whole value takes what the call passes, a value of the calling job's
matrix among them, or else the input's default, or else what GitHub gives for its type (`false`,
`0` or `''`). A value for a `boolean` or `number` input that is not written as one (a quoted
`'false'`, say) is not read. Input names are
compared without regard to case. A value that is one `fromJSON(…)` call is read too, where its
argument is made only of `inputs.<name>`, quoted strings, `true`, `false`, `!`, `&&` and `||`
(`${{ fromJSON(inputs.arm64 && inputs.runners || '["ubuntu-24.04"]') }}`), for a matrix, a matrix
key or `runs-on`; brackets, another context or function, or a result that is not JSON leave it
unread. What is judged is what the calls in this repository pass, and the defaults where they pass
nothing: what a caller in another repository passes instead cannot be seen, so a default that runs
on arm64 does not show that every consumer does. Each called job that runs steps must run on arm64
in some combination of the calling job's matrix; one that does not is reported at the calling
job's key, and an exception for it names the calling workflow and job. A call written
`owner/repo/.github/workflows/<name>@ref` is not judged, even one that names this repository.

A runner is arm64 when one of its labels, compared without regard to case, is:

- `arm64` or `aarch64`, the label a self-hosted runner or a runner group names its architecture
  with. This is the only way a runner whose labels include `self-hosted` counts: `self-hosted`
  alone, with only an operating-system label, or with a label that merely ends in `-arm` or names
  macOS, is not arm64.
- for a runner without `self-hosted`, a GitHub-hosted arm64 label, which ends in `-arm`
  (`ubuntu-24.04-arm`, `ubuntu-22.04-arm`, `windows-11-arm`);
- for a runner without `self-hosted`, `macos-14`, `macos-15`, `macos-26` or `macos-latest`, or a
  larger macOS label ending in `-xlarge` (`macos-14-xlarge`, `macos-15-xlarge`,
  `macos-latest-xlarge`): Apple silicon. A `-large` or `-intel` label is Intel.

The matrix is expanded as GitHub expands it, into combinations: every combination of the matrix's
keys, less each combination an `exclude` entry matches in every key it names. An entry is
compared as GitHub compares it, leaf by leaf with `==`: it may name part of a mapping or the first
items of a list, in any order, two strings are equal whatever their case, and other types compare
as numbers. Matrix names are read without regard to case. Each `include`
entry is then matched against those original combinations alone: it is added to every one whose
original values it leaves as they are (overwriting a value an earlier include added, if it names
one), and becomes a combination of its own when it fits none. A later include is never added to a
combination an earlier include made, so `{fruit: banana}` and `{fruit: banana, animal: cat}` are
two combinations. A matrix of `include` entries alone runs each as its own combination. A combination that an
`exclude` may drop, because every key it can compare agrees and another holds an expression the
check has not read, is never taken to run on arm64. A key a
combination does not have is absent there, not unknown. Each combination is judged by itself:

- A matrix reference in `runs-on`, in a label of a `runs-on` list, or in the `labels` of a group
  is read in the combination. `matrix.<key>` and `matrix['<key>']` are read, and so is a field of a
  value that is a mapping (`matrix.platform.runner`, `matrix['platform']['runner']`). A value that
  is a list, written where one label goes, stands for its labels.
- A combination on arm64 counts only when its failure is visible. The job's `continue-on-error`,
  and on each step its own `continue-on-error`, may hide it: absent or plainly `false` it does
  not; `${{ matrix.<key> }}` is read in the combination, and does not when the value there is
  `false` (or the key is absent from a matrix whose includes are all known); any other value,
  `true` or an expression, may. A combination counts when the job's does not hide its failure and
  at least one step that runs code beyond preparation does not either.
- A step that only prepares the job is not counted as running code for that: one that uses
  `actions/checkout`, an `actions/setup-*` action, `actions/cache` (or an action under it, such as
  `actions/cache/restore`), `actions/upload-artifact` or `actions/download-artifact`. A job of
  checkout and setup whose test step has `continue-on-error: true` therefore does not count, as
  its tests may fail unseen.

A runner that cannot be read (an expression or `fromJSON` not read as above, a matrix that is
itself such an expression, a key or field a combination does not have, a value that is neither a label nor a list
of labels, an `include` that is an expression and may add combinations) is not taken to be arm64,
and the finding says so.

One finding is reported for each job that does not run on arm64, at the job's own key, naming
the job.

## Hazard

Code that is built and tested only on amd64 is shipped to arm64 untested: to Apple silicon, to
Graviton and Ampere servers, to a Raspberry Pi. Architecture-specific defects (an unaligned
access, a dependency with no arm64 build, a binary downloaded for the wrong platform, a test that
assumes a page size or an x86 instruction) then reach the people on arm64 first, as a broken
release rather than a red check.

## Correct construction

Run the jobs that build and test on both architectures from a matrix:

```yaml
jobs:
  test:
    strategy:
      matrix:
        runner: [ubuntu-24.04, ubuntu-24.04-arm]
    runs-on: ${{ matrix.runner }}
    steps:
      - uses: actions/checkout@<sha> # vX
        with:
          persist-credentials: false
      - run: make test
```

A self-hosted runner names its architecture: `runs-on: [self-hosted, linux, arm64]`.

A job that builds and tests nothing (a scope gate, a labeler, a Pages deploy, a gate that only
reads other jobs' results) is judged all the same, because the check cannot tell what its steps do.
It takes an exception whose reason says so, and so does a job that must not run on arm64. Either
opts out in the project record, as an exception for this identifier, the workflow's path and the
job:

```yaml
version: 1
exceptions:
  - id: actionsqaci.arm64Runner
    path: .github/workflows/ci.yml
    job: scope
    hazard: "The scope job reads the change and runs on amd64 only; it builds and tests nothing"
    scope: "Only the scope job of ci.yml"
    decision: https://github.com/OWNER/REPO/issues/1
```

## Exceptions

An exception with a `path` and a `job` excuses that job; with a `path` alone it excuses every job
of that workflow; with neither it excuses every job of the repository, for a project that has no
arm64 runner to use. Several jobs of one workflow that are kept off arm64 for one reason may
share an entry, which lists their ids as `jobs: [report, notify]` in place of `job`: literal ids,
no patterns, and each that excuses nothing is stale by itself. Only this identifier takes a list.
Each entry states the hazard, the scope and the decision, as
`actionsqaci.unjustifiedException` requires. An exception that excuses nothing is reported by
`actionsqaci.staleException`.

## Upstream

First-party. The GitHub-hosted runner labels are those of "GitHub-hosted runners"
(<https://docs.github.com/en/actions/reference/runners/github-hosted-runners>) and of "Larger
runners" (<https://docs.github.com/en/actions/reference/runners/larger-runners>), and the matrix
is expanded as "Running variations of jobs in a workflow" describes
(<https://docs.github.com/en/actions/how-tos/write-workflows/choose-what-workflows-do/run-job-variations>).
What is not read is declared in `dbf.json`: a call to a workflow of another repository, whose
runner is chosen there (`arm64-runner-reusable-calls-not-judged`); and a job's or a step's
`if:`, so an arm64 job that no push or pull request runs still counts
(`arm64-runner-job-condition-not-evaluated`).
