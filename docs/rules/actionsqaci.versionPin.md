# actionsqaci.versionPin

## What it forbids or requires

Where the project record's `version` is a full `X.Y.Z` (a leading `v` is allowed), the program
that checks the project is that release. Another release is reported at the `version` line.

A whole number such as `version: 1`, or any other form, is not compared. A build that states no
release version (one not made by the release build) compares nothing and says so on standard
error.

## Hazard

A record states the release its defences and exceptions were judged under. Run by another release,
a project can lose a check it relies on, or gain findings nobody chose to take on, while the record
still names the old one.

## Correct construction

The record names the release the workflow installs:

```yaml
version: 0.6.0
```

```yaml
- uses: LongTermSupport/actions-qa-ci@<full commit SHA of that release>
  with:
    version: 0.6.0
```

## Exceptions

As for every rule, an exception for this identifier in the project record accepts a finding. A
build that states no release version does not call such an exception stale.

## Upstream

First-party.
