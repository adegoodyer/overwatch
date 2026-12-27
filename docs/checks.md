# Checks

Overwatch is a live board of the plans in your git repos. As it reads a project's docs it also checks them, and this page lists what each check finds and how to change them.

Overwatch points out where a project's docs have drifted from their layout or from each other. What it finds is on the project's page with the file and line, and counted on the Projects page. Nothing is ever hidden because of a finding.

| Check | Finds | |
| ----- | ----- | - |
| `unreadable` | a table row or line Overwatch couldn't read, or a roadmap or acceptance tests in which it found nothing | warning |
| `docs-for-status` | a doc missing for the project's status: `specification` needs a specification and acceptance tests, `building` a roadmap too and `live` a runbook | warning |
| `status-behind` | a status the roadmap has overtaken: every step done but not yet `live`, or half of them done but not yet `building` | warning |
| `adr-in-decisions` | a decision record the specification's decisions table doesn't link (unless it is superseded, withdrawn, rejected or deprecated), or a link to one that doesn't exist | warning |
| `adr-status` | a decision record with no status or an unknown one, or still `proposed` once the project is past `specification` | warning |
| `duplicate-ids` | a step or criterion number used twice | warning |
| `uat-refs` | a step naming a criterion the acceptance tests don't have | warning |
| `needs-refs` | a step whose `Needs` names a step that doesn't exist | warning |
| `internal-links` | a link to a file or heading that isn't there | warning |
| `design-gate-questions` | a question still open once the project is past `specification` | note |
| `live-uat-ticked` | a phase of a `live` project with fewer than half its criteria ticked | note |
| `step-date` | a ticked step or criterion with no date, except in a list of checkboxes | note |

The statuses in this table are the built-in ones. If yours have other names, [`vocabulary.stages`](doc-layout.md#using-your-own-layout) says which mean the same.

## Changing the Checks
Turn a check off, or change how loud it is, in `overwatch.yaml`:

```yaml
checks:
  disable: [step-date]
  severity:
    design-gate-questions: warning # or info, which shows as a note
```
