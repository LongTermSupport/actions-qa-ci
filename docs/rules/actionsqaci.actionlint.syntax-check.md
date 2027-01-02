# actionsqaci.actionlint.syntax-check

## What it forbids or requires

A workflow file is valid GitHub Actions workflow syntax: every key is one the section allows, every
required key is present, and no key or mapping is empty, duplicated or of the wrong type.

In a composite action the rule reports only what stops its steps being read: a file or a `runs`
that is not a mapping, a `using` that is not a string, `steps` that is not a sequence, a step that
is not a mapping, and a `run`, a `shell` or the `script` handed to `actions/github-script` that is
not a string. The rest of an action file is not validated.

## Hazard

GitHub rejects a workflow that is not valid, so the job does not run as written.

## Correct construction

```yaml
name: ci
on: push
jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - run: echo hi
```

## Exceptions

An exception is recorded in the project record with the file, this identifier and a justification
that names why the file is meant to be invalid. Otherwise fix the file.

## Upstream

actionlint v1.7.12, kind `syntax-check`:
<https://github.com/rhysd/actionlint/blob/v1.7.12/docs/checks.md#unexpected-keys>
