# actionsqaci.eventConcurrencyKey

## What it forbids or requires

A workflow that both a `push` to a branch and a `pull_request` start, with a `concurrency` whose
`cancel-in-progress` can be true, resolves to the same group for both events on one branch.
`github.head_ref || github.ref_name` does: it is the branch's bare name in both.

The group is matched as text with its whitespace removed, in any case and with `github['ref']`
read as `github.ref`, not evaluated (`dbf.json`,
`event-concurrency-group-not-evaluated`). Once `github.head_ref || github.ref_name` and
`github.event.pull_request.head.ref || github.ref_name` are set aside, with any per-run fallback
written after them (it is never reached), and the two read as one group where the groups of jobs are
compared, a group that still uses
`github.ref`, `github.ref_name`, `github.head_ref`, `github.base_ref`, `github.event_name`,
`github.event.pull_request`, `github.event.number`, `github.event.ref`, `github.sha`,
`github.run_id`, `github.run_number`, `github.event.after` or `github.event.head_commit` is
reported, at the workflow's `concurrency` or a job's. So is one that writes `github.workflow_ref`,
`github.workflow_sha`, `github.event.action`, `github.event.compare` or `github.event.pusher` as the
whole of a `${{ }}`; an expression that compares one or falls back from it can give both runs one
value, and is read as shared. A job whose `if` names `push` or `pull_request` alone, with
no `||` and no negation, is not judged. Where a push can start on the default branch (`main`, or
`master` where a `branches` filter names it), a group built from a per-run value is left to
`actionsqaci.pushConcurrency` where that rule reads it: the workflow's, or a job's when the
workflow has none. A job's per-run group under a workflow's `concurrency` is judged here, except
in the per-run-on-push shape that rule accepts, which is not reported on such a job either.

Where a job skips a push off the default branch, the two events share **no** group: such a
workflow is reported at a group they share, whatever `cancel-in-progress` says, and at separate
groups that can cancel. A job skips such a push when its `if:` has, as two arms of an `||`,
`github.event_name != 'push'` (or `== 'pull_request'`) and `github.ref_name` or `github.ref`
compared with `==` to the default branch (`github.event.repository.default_branch`, `main` or
`master`). The one fix is to list only the default branch under `push: branches`.

The workflow's group is judged, and a job's where the job can run both for a pull request and for a
push off the default branch. It cannot where every arm of its `if:` requires, for one of the two,
the default branch, a tag (`startsWith(github.ref, 'refs/tags/…')`) or another `github.event_name`,
or where it needs such a job and its `if:` holds no status function. Such a job's group is still
judged where another job writes the same group and runs for the other of the two.

Only `main` and `master` are taken to be the default branch. A repository with another one lists it
correctly and is still reported: it takes an exception for this identifier and the workflow's
path.

A push trigger counts when it can start for a branch other than `main` or `master`: a `branches` filter that
names another, a `branches-ignore`, or neither with no tag filter. A push to `main` alone never
shares a branch with a pull request.

## Hazard

The two keys differ, so neither run cancels the other: every push to a branch with an open pull
request runs the workflow twice to the end. `github.head_ref || github.ref` is the usual cause.
It gives `name` for the pull request and `refs/heads/name` for the push.

Where the push run skips its work, one group is worse than two. A run that queues in a group
cancels the one already pending there, whatever either run's `cancel-in-progress` says, so the run
that does nothing can take the place of the run that does the check.

## Correct construction

Start the workflow once for a branch with a pull request: list only the default branch under
`push`, and let `pull_request` cover branches.

```yaml
on:
  push:
    branches: [main]
  pull_request:
```

Where both runs of a branch do the same work, and no job skips a push off the default branch, one
group also serves:

```yaml
concurrency:
  group: ${{ github.workflow }}-${{ github.head_ref || github.ref_name }}
  cancel-in-progress: true
```

Prefer starting once where forks open pull requests: a fork's pull request from its own `main` has the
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
