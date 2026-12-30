# actionsqaci.singleDocument

## What it forbids or requires

A workflow file, and an action file, holds one YAML document. Content after the first document is
reported, at the first later document that holds something, and so is anything after the first
that does not parse. A leading `---`, and a trailing `---` or `...` followed by nothing, a comment
or a null, is not a second document.

A parser can give up on what follows the first document before it has read that one, so a file
that does not parse at all is reported here too, unless it is a workflow, which
`actionsqaci.actionlint.syntax-check` reports.

## Hazard

The checks of a workflow or action read its first document only. A job or a step written after
it is analysed by none of them, and the run reads as clean.

## Correct construction

```yaml
name: ci
on: push
jobs:
  build:
    runs-on: ubuntu-24.04
    steps:
      - run: make
```

A second workflow goes in a file of its own.

## Exceptions

A file that must hold a second document takes an exception for this identifier and the file's
path in the project record, stating what reads the second document and how it is checked.

## Upstream

First-party. YAML's document markers are in the YAML 1.2 specification
(<https://yaml.org/spec/1.2.2/#document-stream-productions>).
