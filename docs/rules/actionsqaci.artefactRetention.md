# actionsqaci.artefactRetention

## What it forbids or requires

A step that uploads a build artefact states `retention-days: 1` or `2`, unless the project record
says why that job keeps it longer. It judges `actions/upload-artifact`, its `merge` action and
`actions/upload-pages-artifact`, in workflows and composite actions.

A finding is reported when `retention-days` is not written, is `0` (both mean the repository's
setting), is more than 2 or than the record allows, or is not a number written in the file, such as
an expression. `actions/upload-pages-artifact` keeps its artefact for one day by default, so it is
judged only where `retention-days` is written.

A composite action kept outside `.github/actions` and the repository root is judged only when
`analyse.include` names it. `actionsqaci.lintCoverage` reports such a file; declaring it under
`analyse.unanalysed` ends that finding and leaves its uploads unjudged, so name it in
`analyse.include` instead.

## Hazard

With nothing said, GitHub keeps an artefact for the repository's setting, 90 days unless changed.
Artefacts count against a storage quota shared by the account, and a full quota fails later
uploads. A published build output also stays downloadable for as long as it is kept.

## Correct construction

```yaml
- uses: actions/upload-artifact@<full commit SHA>
  with:
    name: build
    path: out/
    retention-days: 1
```

## Keeping an artefact longer

Write the number of days on the step, and record why in `.github/actions-qa-ci.yml`:

```yaml
artefactRetention:
  - path: .github/workflows/release.yml
    job: build
    days: 14
    reason: "The publishing job waits for a manual approval that can take up to two weeks"
```

`days` is the most that job may ask for, from 3 to 400, so raising the step above it is a finding
again. A composite action is named by `path` alone; a file that `analyse.include` has judged is
named the same way, wherever it is. The entries are listed with the defences by `actions-qa rules`
and in the agent summary. A missing or generic reason is reported by
`actionsqaci.unjustifiedException`, and an entry no step needs, or for a file no lane reads, is a
finding of this rule. `job` is the job's id; a value that is not one makes the record invalid.

## Exceptions

As for every rule, an exception for this identifier in the project record accepts a finding.

## Upstream

First-party. The inputs and defaults are those of
[upload-artifact](https://github.com/actions/upload-artifact) and
[upload-pages-artifact](https://github.com/actions/upload-pages-artifact).
