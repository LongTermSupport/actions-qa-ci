# actionsqaci.arm64Runner

## What it forbids or requires

A workflow that a code change starts (one triggered by `push`, `pull_request`,
`pull_request_target` or `merge_group`) and that runs code runs some of that code on an arm64
runner. A job runs code when it has a step with `run:` or `uses:`; at least one such job runs on
arm64. A workflow started only by `workflow_call`, `schedule`, `workflow_dispatch`, `release` or
another event is not judged, nor is one whose jobs run no step.

A runner is arm64 when one of its labels, compared without regard to case, is:

- a GitHub-hosted arm64 label, which ends in `-arm` (`ubuntu-24.04-arm`, `ubuntu-22.04-arm`,
  `windows-11-arm`);
- `macos-14`, `macos-15`, `macos-26` or `macos-latest` (Apple silicon; a `-large` or `-intel`
  label is Intel);
- `arm64` or `aarch64`, the label a self-hosted runner or a runner group names its architecture
  with. `self-hosted` alone, or with only an operating-system label, is not arm64.

`runs-on: ${{ matrix.<key> }}`, or a list label written that way, is read from the matrix as
GitHub expands it: every combination of the matrix's keys, less each combination an `exclude`
entry matches in every key it names, with the key's value in each `include` entry added. A
runner that cannot be read that way (an expression on `inputs`, a `fromJSON`, a matrix that is
itself an expression) is not taken to be arm64, and the finding says so.

One finding is reported for the workflow, at its `jobs:` key, naming the workflow and its
code-running jobs.

## Hazard

Code that is built and tested only on amd64 is shipped to arm64 untested: to Apple silicon, to
Graviton and Ampere servers, to a Raspberry Pi. Architecture-specific defects (an unaligned
access, a dependency with no arm64 build, a binary downloaded for the wrong platform, a test that
assumes a page size or an x86 instruction) then reach the people on arm64 first, as a broken
release rather than a red check.

## Correct construction

Run the code-running jobs on both architectures from a matrix:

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

A workflow that must not run on arm64 opts out in the project record, with the reason, as an
exception for this identifier and the workflow's path:

```yaml
version: 1
exceptions:
  - id: actionsqaci.arm64Runner
    path: .github/workflows/release.yml
    hazard: "The release job builds both archives on amd64 and runs nothing on arm64"
    scope: "Only release.yml, which publishes the commit CI already tested on both architectures"
    decision: https://github.com/OWNER/REPO/issues/1
```

## Exceptions

An exception with a `path` excuses that workflow; one with no `path` excuses every workflow of
the repository, for a project that has no arm64 runner to use. Either states the hazard, the scope
and the decision, as `actionsqaci.unjustifiedException` requires. A job or step on the exception
does not narrow it, because the finding is about the workflow as a whole.

## Upstream

First-party. The GitHub-hosted runner labels are those of "GitHub-hosted runners"
(<https://docs.github.com/en/actions/reference/runners/github-hosted-runners>), and the matrix is
expanded as "Running variations of jobs in a workflow" describes
(<https://docs.github.com/en/actions/how-tos/write-workflows/choose-what-workflows-do/run-job-variations>).
A job that calls a reusable workflow is not judged, because its runner is chosen in the called
workflow (`dbf.json`, `arm64-runner-reusable-calls-not-judged`).
