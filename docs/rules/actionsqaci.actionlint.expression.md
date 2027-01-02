# actionsqaci.actionlint.expression

## What it forbids or requires

Every `${{ }}` expression parses, refers only to contexts, properties and functions that exist where
it is written, and uses operands of types the operator accepts. An expression in a script must not
interpolate a context an outside contributor controls (an issue or pull request title, a branch
name and the like); actionlint reports that as "potentially untrusted" under this identifier.

In a composite action only that last part is reported, on the script of a `run:` step and on the
`script` handed to `actions/github-script`, each expression by itself, at that script's key with its
line and column in the script. The action's other faults in expressions, and the other inputs it
gives an action it `uses:`, are not checked.

## Hazard

An expression that does not type-check is wrong at run time, so a condition or a value is not what
the author wrote. Untrusted input interpolated into a `run:` script is code injection: the value is
pasted into the script before the shell sees it.

## Correct construction

```yaml
steps:
  - run: echo "$EVENT"
    env:
      EVENT: ${{ github.event_name }}
```

## Exceptions

An exception is recorded in the project record with the file, this identifier and a justification.
Correct the expression, and pass untrusted input to a script through `env:` as shown above, before
asking for one.

## Upstream

actionlint v1.7.12, kind `expression`:
<https://github.com/rhysd/actionlint/blob/v1.7.12/docs/checks.md>
