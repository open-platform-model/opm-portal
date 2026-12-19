# Build report: portal-major-reason

Base: main

## Slices

- S1, the CoreMajorMismatch row:
  - `85e5e7a` test(health): cover the CoreMajorMismatch reason row
  - `e15c03d` fix(health): explain the CoreMajorMismatch platform reason

## Assumptions

- Test writer: the new test checks that the meaning and the next step are not empty, and not their exact text. The spec says only that a meaning and a next step are returned, and the proposal gives the wording.
- Test writer: the existing test of the rule "Controller adds a reason" gets the `Scenario:` and `Fails when:` lines, with its code unchanged, because verify and the break check read those lines.
- Code writer: the ROADMAP row takes the form of the rows for PRs 65 and 74.
- Code writer: no other code lists the controller reasons. `BuildFailed` shows only as an example in `internal/ui/platform_test.go` and in `openspec/specs/web-ui/spec.md`.
- Docs writer: a main spec under `openspec/specs/` is no doc for the docs pass, and `docs/DESIGN.md` needs no edit.

## Bugs, fix slices and leads

- Lead, found by the docs writer: the web-ui requirement "The status block names why Ready is not True" lists the Platform's `Ready` reasons as `BuildFailed`, `GenerateFailed`, `ContractCollisions`, `OverSubscribedContracts` and `ComparablePredicates`. The controller now also writes `CoreMajorMismatch` as a `Ready` reason, so the list is incomplete. The behaviour holds, because the status block shows any `Ready` reason. The change holds no delta for this requirement. The spec sweep of the Idea phase missed it.
- No bug was fixed, and no fix slice was added.

## Disputed tests

None.

## Guard tests

None.

## Base and checkout failures

None. The test command and the check command passed at Set-up.

## Failed checks

None. Both new tests were red for the right reason before the code: the table had no row for `CoreMajorMismatch`.

## Stops

None.

## Project rules

Project rules: i2c.yaml repo.rules.commit, repo.rules.release, AGENTS.md ## Text rules

## Check command

Check command: `task check:commit`, passed at the code commit.

## Docs

No doc changed. The docs writer found no doc that lists the reasons one by one or names the earlier controller commit.

## Numbers

| Slice | Scenarios | Tests | Seconds of its test list |
| --- | --- | --- | --- |
| S1 | 2 | 2 | 3.4 |

| Stage | Seconds of the whole suite |
| --- | --- |
| Set-up | 131.5 |
| Whole suite and docs | 3.4 |

## Fix round

Round 1, after verify pass 1. Base: main.

- F2 and F3 (docs, openspec): the web-ui requirement "The status block names why Ready is not True" left `CoreMajorMismatch` out of its list of Platform `Ready` reasons. Route: owner, then test first. The owner chose to add it in this change. The web-ui delta and a guard test ride `baddce2`. The guard test, `TestPlatformExplainsACoreMajorMismatch`, guards the scenario "A Platform refused for a core major mismatch". It failed on its assertions when the row was removed, and when the status block stopped showing the Ready reason. Outcome: fixed.
- F4 (code_review): the proposal did not say how the 0.x line ships the change. Route: fix. Fixed in `6f722b7`.
- F5 (code_review): the ROADMAP update named nothing that the change uncovered. Route: fix. With the web-ui gap fixed in this change, nothing is left for later, so the row of PR 93 names the web-ui list too. Fixed in `6f722b7`.
- `6f722b7` also lists the web-ui delta under Modified Capabilities in the proposal, and its Impact line names the new test in `internal/ui`.
- Lead D1 (smell): `TestExplain_CoreMajorMismatch` repeats two checks of `TestExplain_EveryControllerReasonHasARow`. It stays in the debt log.

Commits: `baddce2` test(ui): cover the CoreMajorMismatch reason on the platform status block; `6f722b7` chore(openspec): note the 0.x release and the web-ui reason list.

Questions to the owner: one, on the web-ui list (answer: add it in this change).

Project rules: i2c.yaml repo.rules.commit, repo.rules.release, AGENTS.md ## Text rules
Check command: `task check:commit`, passed at `6f722b7`.
