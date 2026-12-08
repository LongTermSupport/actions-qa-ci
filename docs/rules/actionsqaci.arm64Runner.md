# actionsqaci.arm64Runner

## What it forbids or requires

A workflow that a push, a pull request or a merge group starts (one triggered by `push`,
`pull_request`, `pull_request_target` or `merge_group`), and that has a job running steps, runs at
least one such job on an arm64 runner. A job runs steps when it has a step with `run:` or `uses:`.
The check does not try to tell whether those steps build or test anything: building and testing
is why the rule exists, not what it reads. A workflow started only by `workflow_call`, `schedule`,
`workflow_dispatch`, `release` or another event is not judged, nor is one whose jobs run no step.
A push filtered to tags is still a push, and is judged.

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
keys, less each combination an `exclude` entry matches in every key it names. Each `include`
entry is then matched against those original combinations alone: it is added to every one whose
original values it leaves as they are (overwriting a value an earlier include added, if it names
one), and becomes a combination of its own when it fits none. A later include is never added to a
combination an earlier include made, so `{fruit: banana}` and `{fruit: banana, animal: cat}` are
two combinations. A matrix of `include` entries alone runs each as its own combination. A key a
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

A runner that cannot be read (an expression on `inputs`, a `fromJSON`, a matrix that is itself an
expression, a key or field a combination does not have, a value that is neither a label nor a list
of labels, an `include` that is an expression and may add combinations) is not taken to be arm64,
and the finding says so.

One finding is reported for the workflow, at its `jobs:` key, naming the workflow and its
step-running jobs.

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

A workflow that builds and tests nothing (a labeler, a Pages deploy, a tag-only release that only
uploads what another workflow built) is judged all the same, because the check cannot tell what
its steps do. It takes an exception whose reason says so. So does a workflow that must not run on
arm64. Either opts out in the project record, as an exception for this identifier and the
workflow's path:

```yaml
version: 1
exceptions:
  - id: actionsqaci.arm64Runner
    path: .github/workflows/labeler.yml
    hazard: "The labeler runs actions/labeler on amd64 only and nothing on arm64"
    scope: "Only labeler.yml, which labels pull requests and builds and tests nothing"
    decision: https://github.com/OWNER/REPO/issues/1
```

## Exceptions

An exception with a `path` excuses that workflow; one with no `path` excuses every workflow of
the repository, for a project that has no arm64 runner to use. Either states the hazard, the scope
and the decision, as `actionsqaci.unjustifiedException` requires.

An exception for this rule names no `job` or `step`. The finding is at the workflow's `jobs:` key,
which is inside no job, so an exception that names a job or a step matches nothing: the finding
stays, and `actionsqaci.staleException` reports the exception.

## Upstream

First-party. The GitHub-hosted runner labels are those of "GitHub-hosted runners"
(<https://docs.github.com/en/actions/reference/runners/github-hosted-runners>) and of "Larger
runners" (<https://docs.github.com/en/actions/reference/runners/larger-runners>), and the matrix
is expanded as "Running variations of jobs in a workflow" describes
(<https://docs.github.com/en/actions/how-tos/write-workflows/choose-what-workflows-do/run-job-variations>).
What is not read is declared in `dbf.json`: a job that calls a reusable workflow, whose runner is
chosen in the called workflow (`arm64-runner-reusable-calls-not-judged`); and a job's or a step's
`if:`, so an arm64 job that no push or pull request runs still counts
(`arm64-runner-job-condition-not-evaluated`).
