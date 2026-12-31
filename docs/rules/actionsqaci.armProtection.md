# actionsqaci.armProtection

## What it forbids or requires

Under `actions-qa check --online`, with no entry in the project record needed, the protection of
the default branch is read from the GitHub API (branch protection and the rulesets that apply) and
judged three ways:

- The branch requires at least one status check. A branch with none is one finding, at the record's
  path: no check on any architecture can stop a merge.
- A job of a workflow that a pull request starts, that runs steps and has an arm64 leg (its
  `runs-on` is arm64, as `actionsqaci.arm64Runner` reads it), has that leg required whenever
  another of its legs is. A job whose name is `Test (${{ matrix.runner }})` over `ubuntu-24.04` and
  `ubuntu-24.04-arm` reports `Test (ubuntu-24.04)` and `Test (ubuntu-24.04-arm)`; requiring the
  first and not the second is a finding at the job. A gate job that needs every leg and is the one
  required check stands for them all and draws none.
- Every required check is one some job reports. A required name that no job of a pull request
  workflow produces never appears, so a merge waits for ever: one finding at the record's path. A
  check of a called workflow is named after the calling job and its own, `go-qa / go-qa (ubuntu-24.04)`,
  and is taken to be produced by a job that calls a workflow and whose name starts the context (a
  matrix job's name as GitHub gives it, `go-qa (a) / ...`). A job whose workflow does not start for
  every pull request to the branch (the filters `actionsqaci.requiredChecks` names) does not
  produce a required check: the finding names the filter.

A matrix job whose name holds no expression (or that has none) is named as GitHub names it, its
values after it: `test (ubuntu-24.04-arm)`.

A job whose name or runner cannot be read (an expression other than a matrix value, a matrix or an
`include` that is an expression) is not judged, and while any such job exists
the third judgement is not made, since the names it might report are unknown. A protection that
cannot be read (no token, no permission, a plan without the API) is an analysis with no verdict,
exit 4, and never a clean result.

## Hazard

Arm64 jobs that run but are not required do not stop a merge: a change that breaks only arm64
merges on a green amd64 check. A branch with no protection, or protection naming checks that no
longer exist (after a rename), looks protected and is not.

## Correct construction

Require the check of every leg, both architectures, or a single gate job that needs them all:

```
Test (ubuntu-24.04)
Test (ubuntu-24.04-arm)
```

and rename the required context in the protection whenever the job name or its matrix changes.

## Exceptions

A job that must not be required on arm64 takes an exception for this identifier with the workflow's
`path` and the `job`, stating why, as `actionsqaci.unjustifiedException` requires. A finding at the
record's path is accepted by an exception with that `path` and no job.

## Upstream

First-party. It reads the same API as `actionsqaci.requiredChecks` under `--online`, through
`internal/branchprotection`, which sends the token only to the given https address, follows no
redirect and never prints the token.
