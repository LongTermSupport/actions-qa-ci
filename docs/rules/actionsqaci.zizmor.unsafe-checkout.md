# actionsqaci.zizmor.unsafe-checkout

## What it forbids or requires

A workflow does not set `allow-unsafe-pr-checkout: true` on `actions/checkout`.

zizmor reports this at the regular persona, which the lane runs by default, whatever trigger the
workflow has. The audit works offline.

## Hazard

From v7, `actions/checkout` refuses to check out a fork's code in a workflow triggered by
`pull_request_target` or `workflow_run`. Those runs hold the target repository's secrets and a
token that can write. The input turns that refusal off, so a stranger's code can reach the
privileged job and be run there.

## Correct construction

```yaml
name: x
on: pull_request
permissions: {}
concurrency:
  group: x-${{ github.ref }}
  cancel-in-progress: true
jobs:
  a:
    name: a
    runs-on: ubuntu-latest
    permissions:
      contents: read
    steps:
      - name: checkout
        uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.0
        with:
          persist-credentials: false
```

Build and test a pull request under `pull_request`, which checks out its code with no secrets and
a read-only token. Leave the input out.

## Exceptions

An exception is recorded in the project record with the file, this identifier, the hazard, the
scope and the decision, held to the standard of `actionsqaci.unjustifiedException`. The scope
states that nothing from the checked-out code is run.

## Upstream

zizmor, the release the manifest pins: <https://docs.zizmor.sh/audits/#unsafe-checkout>
