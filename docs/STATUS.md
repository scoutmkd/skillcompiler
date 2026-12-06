# Status

Last updated: Sun 6 Dec 2026. Deadline: Wed 9 Dec 09:00 CET (target Tue 8 Dec evening).

## Where we are
M0 (foundation), M1 (goal and requirement review), M2 (profiles, evidence,
confirmation, gaps) and M3 (deterministic path, completion, diff) are built.
**M4 (assessments and evidence-driven recompilation) has not started** and needs
the owner's go-ahead. The whole application is not complete: there is no way yet
to prove a skill, which is the flagship feature.

## M1 acceptance (results reported by the owner on the new machine)

| Criterion | State |
|---|---|
| Tests, vet and lint on the new laptop | All six test packages pass, lint reports zero issues (owner) |
| CI | The three workflows passed for 8db3951 (run 47326094049, checked by the owner's advisor) |
| One genuine live call | Passed: `openai/gpt-oss-120b`, 1.4 s, 1275 input and 546 output tokens |
| What that call showed | SQL and PostgreSQL required, Python not required, Java and Go alternatives, Docker nice to have, the stray PHP mention left out |
| Browser visual and accessibility inspection | **Still open.** Not done by anyone yet |

One successful call on one invented text is not a measure of model accuracy.
Fallback and fault paths remain covered by tests with fixtures, not live output.

## M2 acceptance

Checked by automated tests (`go test -count=1 ./...`), a run of the built binary
(home, profile form, script and Host refusal answered as expected), and lint.
Nobody has used the new pages in a browser yet.

| Criterion | State |
|---|---|
| Profiles created, edited, persisted | Tested at store, service and HTTP level, including restart |
| Separate concept and practice levels | Tested: evidence is kept per skill and aspect |
| Existing M1 data kept | Tested: a database built from the first schema is opened by the new code |
| Opportunities belong to a profile | Tested; the database refuses a goal without a profile or a move to another |
| Requirements reviewed and confirmed | Tested; confirmation is refused while items are unconfirmed |
| Unconfirmed never silently required | Tested at domain, service and page level |
| Alternative groups | Tested: supported, chosen, suggested (only if clearly cheapest), pending |
| Gaps use real profile evidence | Tested, including that one profile never sees another's evidence |
| Evidence invariants | Tested, all eight, plus the DESIGN.md list |
| Survives restart | Tested for profiles, claims, confirmation and route choice |
| M1 flows still work | The M1 tests pass with the profile step added |
| Tests, vet, lint | Pass locally; CI result: see "CI verification" below |

## M3 acceptance

Same basis as M2: automated tests, vet and lint, plus a run of the built binary.
Nobody has used the path pages in a browser yet.

| Criterion | State |
|---|---|
| Profile, competencies, opportunity, confirmation, gaps, path | One HTTP test walks the whole flow and a restart |
| Existing knowledge avoids steps | Tested: assessed or claimed prerequisites and partial levels shorten or remove steps |
| Claimed but uncertain skills | Tested: a claimed must-have gets a check step, a claimed nice-to-have does not |
| Prerequisites respected, shared ones once | Tested with a fake graph and the real overlay; parent skills are never prerequisites |
| Alternatives | Tested: only the chosen or supported route is planned; an undecided group plans nothing and asks |
| Cycles and invalid relationships | Tested: reported as errors, no path is built |
| Deterministic | Tested: 50 shuffled inputs give the same plan hash |
| Steps explain themselves | Tested: reason, activity, outcome, how to show it and an estimate on every step of every skill; no links |
| Mark complete, next step, undo | Tested at service and HTTP level; completion is kept when the path changes |
| Completion is not proficiency | Tested: completing never raises assessed support; a completed must-have gets a check step |
| Recalculation | Tested: profile changes show a stale banner with a preview; an unchanged path adds no version |
| Immutable snapshots, atomic writes | Tested: the database refuses edits; a failed save leaves no evidence behind |
| Survives restart | Tested |
| Race detector | Not run locally (needs a C compiler); CI runs it. One test completes a step from eight goroutines at once |
| CI | Passed for 44838fb, see "CI verification" below |

## CI verification (M2 and M3)

The owner's advisor verified GitHub Actions for commit
`44838fb9e3a0e9f1936a3cc39b097c1b7dbf6ff1`
(https://github.com/scoutmkd/skillcompiler/actions/runs/47660289941): the Windows
and Linux jobs both passed, including Linux gofmt, vet, lint and the race
detector. This is reported to the agent by the owner; the agent has not seen the
run itself.

Still open and **not** claimed as done: browser, keyboard and visual acceptance
of the M1 to M3 pages.

## Independent review of M2 and M3 (read-only reviewer agent, 6 Dec)

The reviewer read the code and tests; it ran nothing. Its 23 findings and what
was done (decision D15). "M7" means recorded for the engineering-quality pass.

| # | Finding | Severity | Resolution |
|---|---|---|---|
| 1 | A custom skill needing learning made the path unbuildable (HTTP 500) | High | Fixed: a requirement's own name is used; only prerequisite edges must be in the graph. Tests at planner and service level; planner errors get a specific message |
| 2 | Transfer credit could equal the target: a zero-minute learn step, and a free-looking alternative | High | Fixed: credit never reaches the target. Tests for targets 1 to 3 |
| 3 | Concept transfers too generous (level 2) and a Go outcome that assumed Java | Medium | Fixed: every transfer is capped at level 1; wording corrected |
| 5 | Docker requiring Linux presented background as a hard prerequisite | Medium | Fixed: the edge is removed. Linux stays a curated skill, not forced on Docker users |
| 6 | Completing a step silently applied other pending changes | Medium | Fixed: pending changes become their own snapshot, then the completion one; shared with M4 |
| 8 | A failed source check did not limit transfer credit | Medium | Fixed: credit stays below the source's open failure |
| 16 | A check without a probe-set reference could never be recognised as a repeat | Low, but M4 writes these | Fixed: the database and the domain refuse it |
| 10 | `recheckDone` is stricter than the DESIGN table | Medium | Kept; DESIGN now states the stricter rule |
| 4 | A prerequisite ignores the dependent's target level | Medium | M7 |
| 7 | Undo and complete blocked while requirements are edited | Medium | M7 |
| 9 | Conflicting or failed prerequisites are treated as satisfied | Medium | M7: needs a rule |
| 11, 12 | Mixed importance inside an alternative group; route choice survives a member leaving | Medium | M7 |
| 13 to 15, 17 to 23 | Messages, silent drop of invalid records, retracted repeats, writes outside the mutex, minor wording and style | Low | M7 |

Not verified by the reviewer: tests, lint, CI, the llm package, several templates.

## Open items
- Owner: look at every page in a browser (keyboard, narrow window, zoom) and
  note problems. M1 and M2 pages are unreviewed visually.
- Owner: confirm the CI result of each new pushed checkpoint in the Actions tab.
- Fill in work log "Looking back" lines as experience accumulates.

## Known limitations
- No assessments yet: nothing writes a pass, fail or inconclusive record. The
  contracts exist and are tested; checks that would write them arrive in M4.
  Pages say "a check is not available yet" instead of faking one.
- Fallback levels are defaults, not read from the text.
- A requirement edit after confirming needs a new confirmation.
- Check steps are listed first on the path but cannot be taken (M4).
- Curated activities exist for ten skills; others get a labelled template exercise.
- Learning estimates are one table of minutes per level, scaled for a few skills.
  They are rough guesses, labelled as estimates, not measured or sourced.
- A step covers a whole range of levels (for example 0 to 2); progress inside
  it is not tracked.
- Profile edits do not recompile the path by themselves; a banner asks for it.
- Transfer and prerequisite edges are the agent's judgement, few and unsourced (technical review pending). Transfers are capped at level 1 and never complete a target.
- No login. Loopback only; other Host headers are refused.
- Refusal detection is defensive: Groq's documentation shows no refusal field.
- The race detector runs only in CI (no C compiler locally).

## Before the repository becomes public
- Scan the full history for secrets, emails and local paths.
- Sanitise copies of the agent session logs and read them through before adding
  them. The raw logs contain an email address and local paths.
- Re-read the starter kit's submission requirements.
