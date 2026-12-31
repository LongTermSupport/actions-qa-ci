# actionsqaci.eventConcurrencyKey

## What it forbids or requires

A workflow that both a `push` to a branch and a `pull_request` start, with a `concurrency` whose
`cancel-in-progress` can be true, resolves to the same group for both events on one branch.
`github.head_ref || github.ref_name` does: it is the branch's bare name in both.

The group is matched as text with its whitespace removed, in any case and with `github['ref']`
read as `github.ref`, not evaluated (`dbf.json`,
`event-concurrency-group-not-evaluated`). Once `github.head_ref || github.ref_name` and
`github.event.pull_request.head.ref || github.ref_name` are set aside, with any per-run fallback
written after them (it is never reached), a group that still uses
`github.ref`, `github.ref_name`, `github.head_ref`, `github.base_ref`, `github.event_name`,
`github.event.pull_request`, `github.event.number`, `github.event.ref`, `github.sha`,
`github.run_id`, `github.run_number`, `github.event.after` or `github.event.head_commit` is reported, at the
workflow's `concurrency` or a job's. A job whose `if` names `push` or `pull_request` alone, with
no `||` and no negation, is not judged. Where a push can start on the default branch (`main`, or
`master` where a `branches` filter names it), a group built from a per-run value is left to
`actionsqaci.pushConcurrency` where that rule reads it: the workflow's, or a job's when the
workflow has none. A job's per-run group under a workflow's `concurrency` is judged here, except
in the per-run-on-push shape that rule accepts, which is not reported on such a job either.

A push trigger counts when it can start for a branch other than `main` or `master`: a `branches` filter that
names another, a `branches-ignore`, or neither with no tag filter. A push to `main` alone never
shares a branch with a pull request.

## Hazard

The two keys differ, so neither run cancels the other: every push to a branch with an open pull
request runs the workflow twice to the end. `github.head_ref || github.ref` is the usual cause.
It gives `name` for the pull request and `refs/heads/name` for the push.

## Correct construction

```yaml
concurrency:
  group: ${{ github.workflow }}-${{ github.head_ref || github.ref_name }}
  cancel-in-progress: true
```

Or start the workflow once: filter `push` to `main`, and let `pull_request` cover branches.
Prefer this where forks open pull requests: a fork's pull request from its own `main` has the
branch name `main`, so under the group above it shares, and can cancel, the run of a push to
`main`.

## Exceptions

A workflow whose push run and pull request run do different work, so that both must finish,
takes an exception for this identifier and the workflow's path in the project record, stating
what each run does that the other does not.

## Upstream

First-party. GitHub's concurrency semantics are in "Control the concurrency of workflows and jobs"
(<https://docs.github.com/en/actions/how-tos/write-workflows/choose-when-workflows-run/control-workflow-concurrency>).
The default branch is taken to be `main`, or `master` where a filter names it.
