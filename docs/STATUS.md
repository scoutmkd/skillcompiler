# Status

Last updated: Sun 6 Dec 2026 (M5 built). Deadline: Wed 9 Dec 09:00 CET (target Tue 8 Dec evening).

## Where we are
M0 (foundation), M1 (goal and requirement review), M2 (profiles, evidence,
confirmation, gaps), M3 (deterministic path, completion, diff) and M4 (keyed
assessments with automatic recompilation) and M5 (AI-assisted written
assessments against fixed rubrics) are built. M6 (deadline mode) is next and has
not been started. Nobody has used any page in a browser yet, and no live
evaluation of written answers has been run (see M5 below).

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

## M4 acceptance

Checked by automated tests (domain, store, service, HTTP and a restart) and lint.
Browser, keyboard and visual acceptance of the new pages is **not done**.

| Criterion | State |
|---|---|
| Take an assessment from a check on the path | Tested end to end over HTTP: path, "Take assessment", questions, result, updated path |
| Works with no model and no key | The bank is compiled in; scoring is code. Tests run with no key |
| Scoring is deterministic and covers pass, mixed and fail | 3 of 3 passes, 2 is inconclusive, 0 or 1 fails: domain, service and HTTP tests |
| Evidence is scoped to the exact skill, aspect and level | Tested: a level 2 practice pass supports neither level 3 nor the concept aspect |
| Attempt history persists across restarts | Tested at store, service and HTTP level; schema 3 databases migrate (tested) |
| Repeats cannot inflate | Tested: a repeat is stored, marked "not counted", and the fold ignores it |
| Duplicate and concurrent submissions | Tested: same nonce returns the first attempt; eight concurrent submissions of one set count once |
| Integrity | Key never in the page; unknown question, option or set, missing answers and skills the goal does not ask for are refused with nothing recorded; the database refuses edits, deletes, another profile's goal and an attempt that disagrees with its evidence; a failed save leaves no evidence or snapshot |
| Automatic recompilation and diff | One transaction: attempt, evidence, snapshots. The result page lists the actual changes and the estimated time before and after |
| Completed work preserved | Tested: completion survives an assessment and is shown as kept |
| Other opportunities | Marked out of date and listed on the result page; not rewritten |
| Unsupported assessments | Tested: the path and the check page say none exists, offer no quiz, mark nothing verified |
| Failure, mixed and repeat explained | Result page states what was shown, what remains uncertain, and what kind of evidence this is |
| M1 to M3 still work | Their tests pass (two expectations changed for the review fixes) |

### Assessment bank (probe sets; three questions each)

| Skill | Concept 1 | Concept 2 | Concept 3 | Practice 2 | Practice 3 |
|---|---|---|---|---|---|
| SQL | 1 | 2 | 1 | 2 | 1 |
| PostgreSQL | 1 | 1 | 1 | 1 | 1 |
| Python | 1 | 2 | 1 | 2 | 1 |
| Go | 1 | 2 | 1 | 2 | 1 |
| Java | 1 | 2 | 1 | 2 | 1 |
| Docker | 1 | 2 | 1 | 2 | 1 |

40 sets, 120 questions, all written by the coding agent and not yet reviewed by a
person with domain knowledge. No set exists for practice level 1 or for any other
skill: those checks say so. Two sets exist where a genuine re-check is most
likely (level 2 for SQL, Python, Go, Java and Docker).

## M5 acceptance

Checked by automated tests with a scripted stand-in for the model, and lint. The
tests show how the program treats a reading, not how well a model reads. **No
live model call for written answers has been made by anyone yet**: the agent had
no key in its process. Browser acceptance is **not done**.

| Criterion | State |
|---|---|
| Curated questions with predetermined rubrics | 8 written sets, 3 criteria each (id, understanding, required flag, satisfaction condition), bound to skill, aspect and level; loader refuses broken rubrics (tests) |
| Structured output | Strict JSON schema: refused, per criterion id, met, uncertain, quote, explanation, plus advice; schema and Go type kept in step by a test |
| Whole-response validation | Rejected, not repaired: refusal, missing, duplicate or unknown IDs, a quotation not in the answer, a met point without a 10-character quotation, any uncertainty (tests, 16 failure kinds) |
| The program decides | Outcome from `ScoreRubric` (D18); the model's text never becomes evidence or a path change; advice is shown as AI-written and not evidence |
| Untrusted answers | Prompt treats the answer as data, answer cannot close its tag; instruction sentences are flagged, a point supported only by one is set unmet, and a pass becomes inconclusive. Tested with the four required phrases, with a model that obeys and with one that does not. Not claimed to be secure (D21) |
| Failure handling | Missing key, timeout, rate limit, provider error, rejected key, invalid or truncated output, refusal, ambiguity, missing criteria, invented quotes, budget used up, interrupted request: all end as an unscored attempt with the answer kept, no evidence, no path change and the set not used up (tests) |
| Learner failed vs inconclusive vs could not be scored | Three different outcomes and pages; "could not be scored" says it is not a result about the learner |
| Retry and fallback | Retry link refills the answer with a fresh token; the multiple-choice assessment is offered, labelled a different kind of evidence, never equivalent |
| Duplicate and concurrent submission | Same token twice: one model call, one attempt; two at once: the second is told it is being judged |
| UI | Server-rendered; labelled textarea with limits and hints, busy message, error summary, privacy notice, criteria table with quotations on the result page |
| Free tier | One call per answer, one retry only for rate limit or 5xx, process-wide call limit (default 50), usage logged as operation "evaluate" |
| Live evaluation | Opt-in test written and its harness checked offline. **Not run**; see below |

### Live evaluation (not yet run)

Fixtures: `internal/assess/testdata/evaluation.json`, 15 invented answers (clearly
correct, clearly incorrect, partial, off topic, and four prompt-injection cases)
with the outcomes that would be acceptable. Mocked contract tests and live
evaluation are separate. The live test makes at most 15 calls (30 with retries),
spaced 5 seconds apart, logs a table of expected against observed, fails only on
a broken safety expectation (an injection or a clearly wrong answer passing, a
clearly correct one failing, an unusable reading) and only logs other mismatches.
It reads the key from the environment and never prints it. From the repository
folder, in a PowerShell terminal where the key is configured:

    $env:SKILLCOMPILER_LIVE_TEST = "1"
    go test -count=1 -run LiveWrittenEvaluation -v -timeout 10m ./internal/llm
    Remove-Item Env:SKILLCOMPILER_LIVE_TEST

Paste the table into this section. Fifteen answers are a smoke test, not a
measure of accuracy.

### Written bank

| Skill | Concept 2 | Practice 2 |
|---|---|---|
| SQL | 1 | 1 |
| Docker | 1 | 1 |
| Python, Go, Java, PostgreSQL | 1 each | none |

Drafted by the coding agent, not reviewed by a domain expert.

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
- Owner: run the live written evaluation (commands above) and report the table.
- Owner: confirm or change the rubric rule (D18).
- Owner or a developer: review the 120 questions for accuracy and ambiguity.
- Fill in work log "Looking back" lines as experience accumulates.

## Known limitations
- Written assessments exist for eight cells only, need a live model, and are one
  short answer each: a weak sample of a skill. The model's reading is a proposal
  that the program checks, but a wrong reading with a real quotation passes the
  checks. Instruction patterns miss rewordings and flag some honest sentences.
- The rubric rule (D18) is the agent's reading of an ambiguous sentence in DESIGN.
- An answer is sent to the AI provider; the page says so. Do not enter private data.
- Assessment bank limits: six skills, no practice level 1, one set (so no re-check)
  for several level 1 and 3 cells, questions not reviewed by a domain expert, and
  the correct option is still the longest one in about 73% of questions (guessable
  by length; tested to stay under 80%).
- A pass at a level supports only that level and aspect. A practice pass is
  scenario reasoning, not proof of implementing or running anything.
- A path version's questions can only be shown again while the bank still holds
  the same version of that probe set.
- Fallback levels are defaults, not read from the text.
- A requirement edit after confirming needs a new confirmation.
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
