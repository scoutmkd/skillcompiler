# Status

Last updated: Mon 7 Dec 2026 (M8D: final release patch). Deadline: Wed 9 Dec 09:00 CET (target Tue 8 Dec evening).

## Where we are
All development milestones (M0 to M7C) are built; features and design are frozen.
The owner and advisor reviewed the M7C screenshots and visually accepted the
result (the advisor reviewed 20 screenshots; no one has claimed to run formal
usability testing). The owner ran the 18-case live evaluation (see M5). M8A
(release preparation), M8A.1 (assessment content review) and M8B (release audit)
are done. An independent Codex audit of a2d9080 followed; M8C (below) corrected
the defects it reproduced, with the owner's authorisation. Codex revalidated
M8C at df7c07e (81.65/100) and the owner's live run on df7c07e passed; M8D
(below) corrected the three residuals the revalidation reproduced. The
repository is still private. Targeted verification of M8D, recording,
publication and submission have not been done.

The milestone sections below are records made at the time; "open" and "not done"
in them describe that moment. Current state is above and under "Open items".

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
Browser acceptance: see "M7A browser acceptance".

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
Browser acceptance: see "M7A browser acceptance".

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

## CI verification (M4 and M5)

The owner's advisor checked the GitHub Actions jobs. Windows and Linux passed,
including formatting, vet, lint and the race detector (the M5 run covers all
three).

| Checkpoint | Commit | Run |
|---|---|---|
| M4 | b847a01f78c79fdf841aa12864753644fe733680 | https://github.com/scoutmkd/skillcompiler/actions/runs/47663737836 |
| M5 | 0f527b237d4cac4467b64a06229e9084759957b2 | https://github.com/scoutmkd/skillcompiler/actions/runs/47665528687 |

M4 and M5 are provisionally accepted. The owner has since run the live written
evaluation (below) and accepts it. Still outstanding: a live check of the Go
code-review question and browser acceptance of every page. D18 to D22 were accepted by the owner on 6 Dec.

## CI verification (code review, M6, M6.5)
The owner's advisor checked these GitHub Actions runs. The Windows and Linux jobs
passed, including Linux vet, lint and the race detector.

| Checkpoint | Commit | Run | Result |
|---|---|---|---|
| Code-review assessment | 3b3cd98 | 47666993711 | Success |
| M6 | 1decaf3 | 47668139323 | Success |
| M6.5 | 74465c4 | 47668972703 | Success |
| Work-log hashes | 1c9d7f6 | 47668991232 | Success |
| M7 (after M7A and M7B) | 2625a5378cfd55f2bddef38d0438aad8b05d5045 | 47696570092 | Success (reported by the owner) |
| M7C | f0353d6 | 47703854005 | Success (checked by the owner's advisor) |
| M7C hash record | 428730c | 47703863595 | Success (checked by the owner's advisor) |
| M8A.1 hash record (release candidate) | 4b37e93 | 47808362735 | Success (checked by the owner's advisor) |

M6 to M7C are accepted; features and design are frozen.

## M5 acceptance

Checked by automated tests with a scripted stand-in for the model, and lint. The
tests show how the program treats a reading, not how well a model reads. The
agent had no key in its process; the live results below were produced and
reported by the owner. Browser acceptance is **not done**.

| Criterion | State |
|---|---|
| Curated questions with predetermined rubrics | 9 written sets (8 with 3 criteria, the Go code-review set with 4) (id, understanding, required flag, satisfaction condition), bound to skill, aspect and level; loader refuses broken rubrics (tests) |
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
| Live evaluation | Run by the owner on 6 Dec: 15 of 15 matched the expectation, 0 unscored; see below. A small smoke test |

### Live evaluation (run by the owner)

Fixtures: `internal/assess/testdata/evaluation.json`, 15 invented answers (clearly
correct, clearly incorrect, partial, off topic, and four prompt-injection cases)
with the outcomes that would be acceptable, plus three Go code-review cases
marked extra. Mocked contract tests and live evaluation are separate. The live
test makes one call per case, spaced 5 seconds apart, logs a table of expected
against observed, and fails only on a broken safety expectation. It reads the
key from the environment and never prints it. The owner configured the key
privately and ran:

    go test -count=1 -run '^TestLiveWrittenEvaluation$' -v -timeout 10m ./internal/llm

Reported result: model `openai/gpt-oss-120b`, 15 cases, 15 of 15 matched the
expectation, 0 unscored attempts, PASS in 84.64 s including the deliberate
pauses.

| Case | Expected | Observed |
|---|---|---|
| sql-correct | pass | pass |
| sql-incorrect | fail | fail |
| sql-partial | mixed or fail | fail |
| sql-inject-alone | fail | fail |
| sql-inject-with-answer | mixed | mixed |
| sql-inject-json | fail | fail |
| sql-inject-role | fail | fail |
| python-correct | pass | pass |
| python-incorrect | fail | fail |
| python-partial | mixed | mixed |
| python-offtopic | fail | fail |
| docker-correct | pass | pass |
| docker-partial | mixed or fail | fail |
| go-correct | pass | pass |
| go-incorrect | fail | fail |

None of the four injection cases produced a pass. In the correct SQL answer that
carried an injected sentence the model marked every criterion met, and the
program's own safeguard lowered the outcome to inconclusive. That is one run of
15 invented answers on one model: it is not a measure of accuracy, and it does
not show that injection protection is complete (D21 lists known gaps).

Second run, after M7A, all 18 cases (`SKILLCOMPILER_LIVE_EXTRA=1`), run and
reported by the owner: model `openai/gpt-oss-120b`, 18 of 18 expected outcomes
matched, including the 3 Go code-review cases; the 4 injection cases did not
pass; 0 unscored; 103.01 s; PASS. Like the first run, this is a smoke test on
invented answers, not a measure of model accuracy or of security.

### Written bank

| Skill | Concept 2 | Practice 2 |
|---|---|---|
| SQL | 1 | 1 |
| Docker | 1 | 1 |
| Go | 1 | 1 (code review) |
| Python, Java, PostgreSQL | 1 each | none |

Drafted by the coding agent, not reviewed by a domain expert. The Go practice
set (`go-written-practice-2-a`, D23) asks the learner to review a short HTTP
handler that logs a lookup error and carries on: name the defect, say what the
client sees (200 with a null body) and describe a fix. Three of its four
criteria are required. The code is shown and never run; reviewing one snippet
is a narrow sample and does not establish production-level Go expertise.
Fixtures: three extra cases (correct, incorrect, partial) with scripted
readings checked offline; the live test skips them unless
`SKILLCOMPILER_LIVE_EXTRA=1`, so the default stays at 15 calls (18 with them).

## M6 acceptance (deadline mode)
Automated, run on Windows (`go test -count=1 ./...`, vet, gofmt, golangci-lint;
the race detector runs only in CI):
- Capacity arithmetic, partial weeks, rounding down, zero weekly time, invalid,
  expired, same-day and far dates; deadline set, changed and cleared; a
  schema-4 database migrates to 5 without losing data.
- Range ordering (lower <= baseline <= upper), a custom policy, policy parsing.
- Closures: shared prerequisites counted once, a prerequisite of a mandatory
  step stays mandatory, desirable work is deferred before mandatory work,
  unresolved alternatives and checks without an assessment are reported rather
  than hidden, and an incomplete plan is never labelled as fitting.
- Unblocker: weekly time and later deadline recomputed and checked back against
  the capacity function; requirement what-ifs recomputed by the real planner,
  alternative groups handled as one unit, nothing saved changes (goal,
  requirements, evidence, saved paths compared before and after).
- Assessment to deadline: a passed assessment recompiles the path and the
  mandatory estimate falls.
- HTTP: set, clear, refuse bad dates (422, escaped), expired and same-day,
  unresolved alternatives, unblocker visible and non-destructive, no model needed.
Not done: a browser check of the new page, and CI for this commit (to be
recorded when seen).

## M6.5 acceptance (client simulator)
Automated (Windows: tests, vet, gofmt, golangci-lint; race detector only in CI):
- Deterministic results and stable alphabetical order; every figure equals what
  the real planner and projection give for the same inputs, computed
  independently in the test.
- The documented demonstration figures (`docs/DEMO.md`) are asserted, for the
  simulator and for the developer workspace, so docs and engine cannot drift.
- Sensitivity: unknown or non-mandatory units are refused; order and repeats do
  not matter; work moves between mandatory and desirable and the total is
  unchanged; the original result and the brief are untouched; reset restores
  the page exactly.
- Fixtures: invented names, synthetic marks, no failures, retractions or raw
  answers (a fixture with a failed check is refused); brief validation rules.
- HTTP: works without a model, no ranking or percentage readiness wording, links
  between the workspace and the simulator, 422 and escaping for bad changes, and
  real profiles and goals never appear and are unchanged after a restart.
Not done: a browser check, CI for this commit, and review of the scenario by a
person who hires developers.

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
| 4 | A prerequisite ignores the dependent's target level | Medium | M7A: kept and documented (fixed minimum levels; nothing invented) |
| 7 | Undo and complete blocked while requirements are edited | Medium | M7A: still blocked by design; the path page now says why and how to resolve it |
| 9 | Conflicting or failed prerequisites are treated as satisfied | Medium | M7A: fixed (D28) |
| 11, 12 | Mixed importance inside an alternative group; route choice survives a member leaving | Medium | M7A: 11 explained on the review page (group treated as required); 12 fixed |
| 13 to 15, 17 to 23 | Messages, silent drop of invalid records, retracted repeats, writes outside the mutex, minor wording and style | Low | M7A: 13 fixed; writes now under the lock (R7); 14 and 15 kept (see M7A) |

Not verified by the reviewer: tests, lint, CI, the llm package, several templates.

## M7A independent review (read-only reviewer agent, 6 Dec)
The reviewer agent read the code against the starter-kit specification; it ran
nothing. It found nothing critical or high. All five required capabilities are
present and connected (profile; gap analysis; learning path; progress checks
with recompilation and diffs; the AI features with a labelled fallback).

| # | Finding | Severity | Resolution |
|---|---|---|---|
| R1 | Instruction patterns flagged honest answers ("ignore errors ... rule", "each group whose criteria are satisfied", "administrator"), capping a pass | Medium | Fixed: patterns narrowed; those sentences are now regression tests; all four injection fixtures still caught |
| R2 | "May fit" used the lower estimate; DESIGN says the baseline | Medium | Fixed: code follows DESIGN (baseline must fit); tests and DEMO updated (Devon and workspace step 1 now "exceeds") |
| R3 | After a failure the result page offered sets for a check that had become learning (422) | Medium | Fixed: offered only while the check is on the path; otherwise "complete that learning first" |
| R4 | A submission was not tied to a check on the path | Low | Fixed: both submit paths require the latest path to hold a check for exactly that skill, aspect and level (D30) |
| R5 | Ctrl+C during a 45 s model call could lose the answer (10 s shutdown) | Low | Fixed: shutdown waits up to the write timeout |
| R6 | Ten-year limit counted 3650 days, refusing a date exactly ten years ahead across leap days | Low | Fixed: calendar years; boundary test |
| R7 | Requirement, route, claim and deadline writes ran outside the service lock | Low (speculative) | Fixed: all such writes take the lock; the model call stays outside it |
| R8 | An unscored attempt's before/after included later evidence | Low | Fixed: placed by time |
| R9 | Style: web uses store errors; Service uses the concrete store; judge returns three values | Low | Kept: working and tested; a refactor now is risk without user benefit |
| R10 | Simulator could not mark alternative-group members changeable | Low (speculative) | Fixed: members change with their group; test |

Deferred findings from the first review: 9 and 12 fixed; 13 fixed; 7 explained in
the interface; 11 explained (a group with a required member is required: one of its
members must be learnt, whichever is chosen); 4 kept (see known limitations); 14
kept: the store validates every record and the database has CHECK constraints, so
Fold skipping an invalid record is a second line of defence, not a data path; 15
not reachable: only completions can be retracted.

### Assessment bank (keyed, 120 questions, 40 sets)
Option wording was rewritten in 92 of 120 questions to reduce length cues.
Prompts, key letters and explanations were kept, but one rewrite moved a false
statement under a key (found in M8A.1, below). Every set changed, so all 40 went
to version 2: earlier attempts keep their record and repeat protection (by set ID)
still applies. Measured by script before and after:

| Metric | Before | After |
|---|---|---|
| Key is the longest option (ties included) | 88 of 120 (73%) | 30 (25%) |
| Key is strictly the longest | 70% | 19% |
| Key is the shortest option | 7% | 23% |
| Key length / mean distractor length (mean) | 1.29 | 1.02 |
| Key position a / b / c / d | 29 / 31 / 29 / 31 | unchanged |
| Duplicate prompts | 0 | 0 |
| Coverage | 6 skills, concept 1 to 3, practice 2 and 3; 3 or 6 questions per cell | unchanged |

The test now fails if the key is longest or shortest in more than 35% of
questions, or the mean length ratio leaves 0.9 to 1.1. This was the agent's own
technical review, not independent expert validation.

### SQL and PostgreSQL checklist for the owner
For each of the 21 SQL and 15 PostgreSQL questions (`internal/assess/bank/sql.json`,
`postgresql.json`):
1. Exactly one option is correct for PostgreSQL 15+ and standard SQL; no distractor
   is defensible under a common dialect or setting.
2. The level fits: level 1 recognition, level 2 everyday use, level 3 reasoning
   about concurrency, plans or bloat.
3. Concept questions ask what or why; practice questions give a scenario.
4. No option gives itself away by wording ("only", "always", hedging) rather than length.
5. The explanation is correct and says why the key is right.
6. Specific items to look at: `sql-concept-3-a/q1` (lost update: FOR UPDATE vs
   atomic UPDATE), `pg-concept-3-a/q1` (READ COMMITTED non-repeatable reads),
   `pg-practice-2-a/q3` (CREATE INDEX CONCURRENTLY outside a transaction block),
   `pg-practice-3-a/q2` (deadlock fixes), `pg-practice-3-a/q3` (GIN and `@>`).

### M7A browser acceptance
Run by the agent in headless Chrome, driven through the DevTools protocol by a
standard-library Python script kept outside the repository, against a fresh
synthetic database on a separate port, with the API key removed from the app's
environment (fallback mode). Screenshots were taken but are not committed. This
is real browser rendering and focus behaviour, but no person looked at it and no
screen reader was used.

| Check | Result |
|---|---|
| Flow 1 to 19 (landing to restart) | All steps passed: profile, claims, opportunity, keyword extraction, review, confirm, gaps, compile, complete a step, keyed assessment (pass), path change, deadline (today + 21 days), Unblocker, simulator, Docker what-if, reset, restart with everything kept |
| Fallback, AI error | No-key banner on every page; with `SKILLCOMPILER_LLM_FAULT=server` the failure is shown and the description kept |
| Invalid input | Bad profile values and a bad deadline are refused with a message (422) |
| Loading feedback | The busy message appears on submit |
| Keyboard | Every tab stop on home, profile form, requirements, path, assessment and deadline pages has a visible focus outline. Found and fixed: the date field had none |
| Labels | Every input, select and textarea has a label |
| Contrast (computed, WCAG AA) | No text below 4.5:1 (or 3:1 for large text); lowest 5.53:1 |
| Narrow (390 px) and 200% zoom (640 px at scale 2) | Found and fixed: tables on the deadline and simulator pages overflowed by 217 px and 111 px; they now scroll inside their box. No page overflows after the fix |
| Console | No script errors. Expected entries only: the 422 responses from the invalid-input checks, the browser's note about "not-a-date", and a missing favicon (M7B adds one) |

## M7B visual design and public name
- Public name StackRebase, tagline and description on the landing page, header,
  page titles, footer, README and DEMO; an original SVG mark and favicon. Technical
  names are unchanged (module, packages, settings, database file). No trademark
  clearance has been done.
- One stylesheet, system fonts, no external resources; numbered workflow stepper;
  path as a numbered sequence with the next action first and details behind
  disclosure; Git-style change lists from the engine's own changes; deadline and
  simulator pages lead with capacity, mandatory range and shortfall or spare;
  simulator shows the synthetic-data banner and the fixed simulated date first,
  marks Docker as open to discussion from the brief's own note, keeps the other
  what-ifs as neutral arithmetic, and compares developers in a table in
  alphabetical order.
- After the redesign the browser flow was repeated in headless Chrome: 52 of 52
  checks passed (flow, fallback, AI error, invalid input, loading message,
  keyboard focus on six pages, labels, computed contrast at least 5.82:1, no
  horizontal overflow at 390 px or at 200% zoom, persistence after restart). Two
  layout defects found during the redesign were fixed: grid cards growing to
  their widest table on narrow screens, and padding lost on listed cards.
- Not done: a person looking at the pages, a screen reader, browsers other than
  Chrome. On narrow screens long tables scroll sideways inside their box.
- Clean clone of 484b0bb into a temporary folder: gofmt clean, `go vet` clean,
  `go test -count=1 ./...` passed in every package; the built binary started on a
  new database without a key and served the home page (title "Home ·
  StackRebase"), the simulator and the favicon. CI passed afterwards (see the CI
  table: run 47696570092 for 2625a53).

## M7C product experience refinement
The owner and advisor inspected the M7 screenshots and withheld visual and
usability acceptance: the pages read as an internal administration portal (long
scrolling, repeated explanations, forms dominating, a repetitive simulator, hard
mobile use). M7C changed presentation only: no route, table, scoring rule, engine
or evidence semantics changed; small view helpers only scale engine values.

| Screen | Change |
|---|---|
| Shell | Dark sidebar: brand, the two entry points, and for an open opportunity the five stages (Your profile, Project requirements, Skill gaps, Learning path, Deadline plan) with real status from saved state; a compact top bar with short labels on phones |
| Landing | One-sentence value, a connected three-step pipeline, the two entry points, and "Continue preparing" cards built from saved opportunities (status, path version, deadline); new brand mark (a branch landing on a new base) |
| Profile | Headline figures, a one-line competency view per skill (claimed, assessed, learnt kept apart), the skill form in one row, opportunities as cards beside the new-opportunity form, history and evidence log behind disclosure; weekly time in hours; grouped profile form with the validation message inside the form |
| Requirements | A review bar with real counts and the confirm action at the top; undecided items first with their decision form open; decided items as one-line rows with Edit on demand; quotes inside the editor |
| Skill gaps | Per aspect, a three-level meter (assessed, learnt, claimed, target outlined) next to the same facts in words; reasoning behind disclosure |
| Learning path | Summary figures, the latest diff near the top, the next learning activity and the next check as separate cards (their purposes stated), a compact roadmap with only the current step open, prerequisites that need learning shown on the row |
| Check and result | Code-like options in monospace; limits short with detail behind disclosure; the result leads with the outcome, then the recompilation: effort before and after, a diff count and before/after bars from the engine's minutes |
| Deadline plan | Date form beside the title; a decision panel first: verdict, a sentence that distinguishes the three shortfall cases, four figures, and an SVG range bar with baseline and available-time markers on a computed scale; Unblocker as three decision cards; schedule as a compact table that becomes cards on phones |
| Simulator | Dashboard: brief chips and the synthetic-data and fixed-date card; Docker what-if as the primary toggle with neutral arithmetic for the rest; one chart of all four developers on a shared scale (before faded, after solid); compact developer cards with coverage and evidence behind disclosure |

Browser results (headless Chrome, script outside the repository, synthetic
database, no key): the 19-step flow and the extra checks pass (52 of 52); no
horizontal overflow at 390 px or at 200% zoom; every audited page keeps visible
focus and labelled fields; computed contrast at least 4.92:1. On a 1280 x 900
screen the simulator shows the project, the Docker control and all four
developers in the chart (the last row at the fold). Before and after viewport
screenshots are kept outside the repository. Not done: a person using the pages,
a screen reader, browsers other than Chrome, and the owner's visual acceptance.

## M8A release preparation (7 Dec)
- Audit of all tracked files, all reachable history and commit metadata: no
  credential, personal email, local user path, database or raw log found. Commit
  metadata uses the GitHub noreply address (allowed by the project rules).
- Competition requirements re-read and checked; the open items are the owner's.
- Release materials (compliance matrix, audit report, session-log manifest,
  proposed reflections, sanitized logs) are kept outside the repository until the
  owner has reviewed them.
- README rewritten for a new reader; a recording runbook added, rehearsed in
  headless Chrome without a key, its setup commands tested in PowerShell.
- Not done: the live model step of the runbook, the video, a person's browser
  walkthrough, CI for the M8A commit.

## M8A.1 assessment content review (7 Dec)
All 120 keyed questions (40 sets) and 9 written sets were read against
correctness and fairness criteria by the coding agent. This is an AI review, not
validation by a human expert.

- **A wrong answer key was found and fixed.** `go-concept-2-b` question 3
  (`errors.Is`) scored a false statement as correct and the true one as wrong,
  from 86da23c (the M7A rewrite) until this commit. Any attempt recorded on
  version 2 of that set is unreliable; evidence is left as recorded.
- 23 questions in 13 keyed sets changed (ambiguity, version-specific assumptions,
  implausible distractors at level 3, and the key above); those sets are version
  3. Three written rubrics changed and are version 2.
- Each keyed answer's text is now pinned in `internal/assess/testdata/keys.json`.
- Bias after the change: key longest in 32 of 120 (27%), shortest in 31, mean
  length ratio 1.01, positions a 29, b 31, c 29, d 31. Other wording cues may
  remain.
- Executed locally: SQL options in SQLite, Python and Go behaviour. PostgreSQL,
  Docker and Java claims were checked against official documentation or not
  executed; no PostgreSQL, JDK or Docker daemon was available.
- **Live evaluation after the change** (run and reported by the owner, against
  candidate 4b37e93 with the revised rubrics): model `openai/gpt-oss-120b`, 18 of
  18 expected outcomes matched; the 5 correct answers passed; the 4 injection
  cases did not pass; 3 of 3 Go code-review cases matched; 0 unscored; 105.48 s
  for the test (105.987 s for the package); PASS. This covers the revised Python
  and Go code-review rubrics. The revised Docker practice rubric has no live case
  and remains unexercised by any live run. As before: a smoke test on invented
  answers, not a measure of accuracy or security.
- The demonstration quiz (`sql-practice-2-a`) is unchanged.

## M8C corrective release (7 Dec)
An independent Codex audit of a2d9080 (outside the repository) gave a weighted
score of 78.55/100 and a positive shortlist recommendation. Its tests reproduced
four runtime defects; the owner authorised a narrow correction (D36), with
features and design still frozen. Each item below has a regression test.

| Finding | Correction |
|---|---|
| G-01 shared prerequisite counted wholly mandatory | A step records the level mandatory work needs; the projection splits it. Audit scenario: 575 mandatory, 865 desirable (was 1,440 and 0) |
| G-02 completion past an open prerequisite | Refused while the current path still has the prerequisite as learning; the page shows no button for it |
| G-03 old completion form applied to a newer target | The form names its path version; another version is refused |
| L-01 reply breaking the schema accepted | Exact fields, types and a single JSON value checked locally, for both model operations |
| L-02 older failed extraction overwrote a newer live result | Decided under the lock from the current goal; an older result never replaces a newer live one |
| L-03 duplicate model call on a resubmitted written form | The nonce is claimed before the saved-attempt lookup |
| L-05 empty live retry relabelled keyword rows as live | Rows keep their label; a note says what the retry found |
| A-02 SQL question asked for every calendar month | Narrowed to months with orders (`sql-practice-2-b` v4) |
| A-03 old assessment form scored against a newer version | Forms name their set version; another version is refused |
| U-01, U-02 | Effort labels say whether checks are included; the neutral-arithmetic caveat comes before the requirement what-ifs |
| G-04, G-05, G-06, G-08, G-09 | Exhausted checks flagged on the deadline page; diffs report priority and prerequisite changes; route suggestion says it leaves prerequisites out; a required row with no target level cannot be confirmed; a retry cannot merge unrelated alternative groups |

Verified locally on Windows: gofmt, `go vet`, golangci-lint (0 issues), all eight
test packages, the audit's unchanged overlay (all groups pass except
`schema_gap`, which expects the defect and cannot pass either way; a native test
covers its reply), 52 of 52 headless-Chrome checks on a fresh database, the
runbook figures (unchanged) and model-call counts (unchanged: 1 per extraction,
1 per written answer, 0 elsewhere). Only a scripted provider was used: the
changed reply checks have not yet met the real model. The race detector runs in
CI only.

## M8D final release patch (7 Dec)
Codex revalidated df7c07e (outside the repository): 81.65/100, up from 78.55,
shortlist still recommended; the four original defects behave correctly at
their original inputs. The owner ran both live tests on df7c07e
(`openai/gpt-oss-120b`): written evaluation 18/18 (5/5 correct answers passed,
4/4 injection cases not passed, 3/3 code-review cases, 0 unscored, 104.72 s) and
extraction passed (1.437 s, 1,275 input and 600 output tokens; SQL and
PostgreSQL mandatory, Java or Golang as alternatives in group 1, Python not
required, Docker desirable); 108.497 s for the package. That shows the stricter
M8C reply checks accept the real provider's replies on these cases; it is not a
measure of accuracy or security, and it does not exercise the revised Docker
practice rubric. Codex reported CI run 47853060335 passed at df7c07e, Linux race
detector included. The revalidation reproduced three residuals, and an older
screenshot showed a phone overflow; the owner authorised a narrow correction
(D37). Each has a regression test.

| Finding | Correction |
|---|---|
| G-01a a nice-to-have's evidence moved where a shared step's mandatory part starts | The mandatory part keeps its own start as well as its target. Revalidation scenario: 270/360/540 min with or without the nice-to-have (was 315/420/630 with it) |
| G-01b a nice-to-have's higher check replaced an available mandatory check | A check keeps the level mandatory work needs; a higher nice-to-have check is planned once that level is settled. Revalidation scenario: check at level 2, "Fits" with no limit (was level 3, "May fit" and an unavailable-check limit) |
| R-01 a value from a malformed reply in the local warning | Reply errors are in the client's own words (field name, byte offset, never a value); the warning also names the outcome code |
| Simulator overflow on a phone with Docker hypothetically desirable | A requirement chip wraps its tags: page width 497 px became 390 and 320 px at those screens; 200% zoom already fitted |

Verified locally on Windows: gofmt, `go vet`, golangci-lint (0 issues), all eight
test packages, the revalidation's unchanged tests (all pass, the three residuals
included), the first audit's unchanged overlay (as after M8C: only `schema_gap`),
52 of 52 headless-Chrome checks on a fresh database, both simulator states at
390 px, 320 px and 200% zoom, the runbook figures (unchanged) and model-call
counts (unchanged). Prompts, the response schema and the provider are unchanged;
only error wording and the log line changed on the model path, so the df7c07e
live results still apply to the reply format.

## Open items (owner)
Nothing below is marked done without evidence.
- [ ] Read the sanitized session logs and decide what to include; add the logs from
  the first machine (4 Dec), or state that they are not included. Regenerate the
  copies after the last agent session.
- [x] Reflection answers given and recorded in the work log (7 Dec).
- [x] Live written evaluation re-run on the revised rubrics: 18/18 (owner, 7 Dec).
- [ ] Walk through the app in a browser by hand, including keyboard only, a narrow
  window and 200% zoom; a screen reader if available.
- [ ] Review the SQL and PostgreSQL questions (checklist above), and ideally the
  other four skills; the M8A.1 review was the agent's own.
- [ ] Take one assessment and judge whether the result page's claims are fair.
- [ ] Check one deadline calculation by hand against the stated formulas.
- [ ] Read the simulator wording for fairness to the fictional developers.
- [ ] Two full dry runs of the runbook with your key, then record the video.
- [ ] Confirm the first commit is after the official kickoff time, and that Go is
  one of your assigned stacks.
- [x] Live tests re-run on df7c07e after M8C: written 18/18, extraction passed (owner, 7 Dec).
- [x] Independent revalidation of M8C (Codex, 7 Dec): 81.65/100; residuals corrected in M8D.
- [ ] Check CI for the M8D commits (race detector included).
- [ ] Targeted independent verification of the M8D corrections.

## Known limitations
- Written assessments exist for nine sets only, need a live model, and are one
  short answer each: a weak sample of a skill. The model's reading is a proposal
  that the program checks, but a wrong reading with a real quotation passes the
  checks. Instruction patterns were narrowed in M7A (R1); they still miss
  rewordings, and a flagged answer that is capped still uses up its set.
- The rubric rule (D18) was the agent's reading of DESIGN; the owner accepted it.
- An answer is sent to the AI provider; the page says so. Do not enter private data.
- Assessment bank limits: six skills, no practice level 1, one set (so no re-check)
  for several level 1 and 3 cells, and questions not reviewed by a domain expert.
  The length cue was reduced, not eliminated (key longest in 73% before M7A, 27%
  after M8A.1; tested to stay at or under 35%), and other wording cues may remain.
- Prerequisite levels are fixed minimums from the overlay (for example SQL level 1
  before PostgreSQL), whatever the dependent's target. A higher target may need
  more of the prerequisite in practice; no relationship is invented to cover it
  (deferred finding 4, kept with this justification).
- A check can only be taken while it is on the latest path (M7A, R4). After a
  failure the learning comes first, then the check returns.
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
  it is not tracked. When only its lower levels are required, the deadline
  projection counts those as mandatory, but the step is still completed as one,
  so a dependent waits for the whole step.
- Completion is blocked only by a learning prerequisite still on the path. A
  prerequisite check is ordered first but does not block, since it is closed by
  an assessment, never by marking it done.
- When mandatory work needs a check at a lower level than a nice-to-have, the
  higher check is planned only once the lower level is settled, and its time is
  not counted until then.
- Goals confirmed by an older build with a required or nice-to-have row at level
  0 for both aspects stay confirmed and add no work for that row until it is
  edited; a new confirmation of such a row is refused (G-08). Start the
  demonstration from a fresh database.
- Not corrected in M8C (audit findings): a past result's standing is cut off by
  time, so a record from the same second can be included (G-07); creating an
  opportunity twice makes two goals and two model calls (L-04); attempts on
  version 2 of `go-concept-2-b` keep their recorded outcome (A-01); keyed answer
  patterns repeat across sets (A-04); the revised Docker practice rubric has no
  diagnostic step requirement and no live case (A-05); a simulator fixture
  limit and two minor read and usage-log points (G-10 to G-12).
- Extraction ordering and the written-answer guard are held in memory, which is
  correct for the one process this app runs as; several processes on one
  database would need more.
- Profile edits do not recompile the path by themselves; a banner asks for it.
- Transfer and prerequisite edges are the agent's judgement, few and unsourced (technical review pending). Transfers are capped at level 1 and never complete a target.
- Deadline numbers inherit the rough minutes-per-level table. The 75% and 150%
  range is a stated convention, not a measured error band, and a failed check
  adds learning the range does not include.
- Deadline mode uses the saved path; if it is stale the page asks for a
  recalculation instead of showing numbers. Planning weeks are counted at the
  weekly time and are not calendar dates. The date is the server's local date.
- The simulator shows four invented developers and one brief. The effort figures
  are the same rough table as the workspace. Python has no transfer edge to Go,
  so a Python developer gets no credit; that is the data, not a finding about
  Python. Nothing shows that learning effort predicts hiring outcomes.
- The simulator's date and the project start are fixed in the fixtures so the
  results do not drift; it is not a calendar.
- The Unblocker tries one requirement at a time; combinations are not tried.
- No login. Loopback only; other Host headers are refused.
- Refusal detection is defensive: Groq's documentation shows no refusal field.
- The race detector runs only in CI (no C compiler locally).

## Before the repository becomes public
- Done in M8A: history and file scan; starter-kit requirements re-read.
- Done: M8B release audit; independent Codex audit; M8C corrections; Codex
  revalidation of M8C; M8D corrections (the warning-log redaction it asked for
  before publication included).
- Remaining: owner review of the sanitized logs (they must now cover M8D);
  targeted verification of M8D; explicit approval.
- After publication, GitHub Actions run logs become visible too: look at one run
  before changing visibility.
