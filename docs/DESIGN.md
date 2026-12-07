# Design

## Product
Turn existing experience into readiness for the next opportunity. A developer
states a goal (job text, project, target stack or objective), reviews the
extracted requirements, checks what they already know, and follows a
learning path that recompiles when evidence or requirements change, explaining
each change. Developer-controlled: no hiring or ranking decisions.

## Scope
- P0: profiles (no login), goals, requirement extraction and review, gaps from
  the skill graph plus custom skills, ordered path, completion, assessment-driven
  recompilation with a diff, minimal deadline mode, live LLM and fallback.
- P1: transfer notes, path history, generated multiple-choice probes.
- P2: bridge cards, export, goal comparison.
- Excluded: code execution, authentication, scraping, CV or repository import,
  RAG, chat, hosting, automated hiring decisions.
- Two assessment formats: multiple choice (scored by key) and short written
  answer (scored against a rubric).

## Architecture
Go, `net/http`, `html/template`, SQLite via `database/sql`, plain SQL. No SPA,
ORM or agent framework. HTMX only if a concrete interaction needs it.

    assets.go            embeds the unchanged skills.json
    cmd/skillcompiler    configuration and startup
    internal/taxonomy    skill graph and typed overlay
    internal/learning    domain types and rules (pure)
    internal/assess      probe bank, written rubrics, judging rules
    internal/simulate    the fictional client scenario, through the real engine
    internal/llm         Groq client, extraction schema, fault injection
    internal/store       SQLite
    internal/app         use cases and fallback choice
    internal/web         handlers, templates, CSS

## Skill graph
`skills.json` is never edited. `parent_id` is hierarchy only, not a
prerequisite. `internal/taxonomy/overlay.json` adds custom skills, aliases and
prerequisites (later: transfers and effort), validated at startup.

## Requirements
Skill, concept and practice level (0 none, 1 aware, 2 working, 3 proficient),
importance (`must`, `nice`, `not_required`, `unconfirmed`), origin (`explicit`,
`inferred`, `manual`), source quote, alternative group ("Java or Go").
A quote found in the text is necessary, not proof of support: the user reviews.

## Profiles and confirmation
A profile has no login. A goal belongs to one profile for life. Requirements
are proposals until the developer confirms the whole set: confirmation is
refused while any item is `unconfirmed`, and any later change to the set makes it
out of date. Only `must` and `nice` items are compared; `not_required` and
`unconfirmed` items produce no work.

## Evidence
Records are append-only (the database refuses UPDATE and DELETE); a retraction is
itself a record. Facts per (skill, aspect) stay separate and are folded in evidence order,
ignoring retracted records:

| Evidence | Effect |
|---|---|
| Self-report L | Claimed = L |
| Pass at L | Supported = max(Supported, L); nothing above L; closes fails and mixed at or below L |
| Fail at L | Opens a contradiction at L (keep the lowest); never deletes a pass |
| Mixed at L | L is inconclusive; nothing else changes |
| Completion at L | Completed = max(Completed, L); never raises Supported |
| Repeat of an attempted probe set | Recorded, does not count |

Keyed probe (3 items): 3 pass, 2 mixed, 0-1 fail. Rubric (D18): fail when half
or more of the criteria are unmet; otherwise pass when every required criterion is
met; otherwise mixed. A result that could not be produced is neither: it is
"unscored", has no evidence record and changes nothing.

Status for target T, first match (F = lowest open fail at or below T):

| # | Condition | Status | Path |
|---|---|---|---|
| 1 | F, then a completion >= T | Awaiting re-check | verify |
| 2 | F and Supported >= F | Conflicting | verify |
| 3 | F | Gap shown | learn from min(F-1, best known level) |
| 4 | Supported >= T | Supported | none |
| 5 | Inconclusive <= T | Inconclusive | verify if claimed or completed >= T, else learn |
| 6 | Completed >= T | Completed, not assessed | verify (must-haves) |
| 7 | Claimed >= T | Self-reported | verify (must-haves) |
| 8 | otherwise | Partial or missing | learn from best known level |

Row 1 is stricter in code than in this table: every open failure at or below T
must be followed by completed learning that reaches T; otherwise row 3 applies.

Done entries come from completion records, so later assessments never remove
them. Verify steps close only through assessment and block nothing.

Required tests: claim 3 + pass 1 supports 1; pass 2 then fail 1 conflicts and
keeps the pass; fail 3 leaves target 2 supported; claim 3 + fail 2 adds a learn
step; completion never raises Supported; completion then fail keeps Done and adds
work; fail then completion awaits re-check; later pass resolves; mixed keeps
support; retraction; repeats ignored; input order irrelevant.

## Assessments
A check (verify step) offers the curated probe sets for exactly its skill,
aspect and level; a set for another level never stands in. Where none exists the
page says so, the need stays open and nothing is marked verified. Sets are fixed
and versioned (`internal/assess/bank`), three multiple-choice questions each.
Concept sets ask conceptual questions; practice sets ask scenario questions that
test applied reasoning, and every page says they are not proof that someone can
write or run production code. No user code is ever run, and no model writes or
scores a keyed question.

A submission carries the probe set, the set version the form showed, a one-time
nonce and the answers; a form for another version is refused, unless its nonce
was already saved, which returns that attempt (D36). Skill,
aspect, level and profile come from the probe set and the goal, never from the
form, and the latest path must hold a check for exactly that skill, aspect and
level: a result cannot be recorded for a level the path does not ask about (D30).
After a failure the check becomes learning; it comes back once that is done. The key is not in the page; every question must be answered. In one
transaction the program stores the evidence record (pass, fail or mixed, with the
probe set as its reference), the path snapshots that follow and an immutable
attempt row tying them together; if any part fails nothing is kept. The same
nonce twice returns the first attempt. A repeat of a probe set is stored and
shown but the fold ignores it. Pending changes to other inputs become a version of
their own before the assessment's version, so the diff shows only what the
assessment did. Other opportunities of the profile are not rewritten: their
saved paths compare unequal and are shown as out of date.

### Written assessments (AI-assisted)
A written set (`internal/assess/rubrics`) is one prompt with 2 to 6 predetermined
criteria: ID, the understanding it stands for, required or optional, and when it
counts as met. Skill, aspect and level come from the set, as for keyed sets. The
learner's text (40 to 2000 characters) is untrusted data.

The model returns, for every criterion, met or not, an uncertainty flag, a
quotation copied from the answer and a one-sentence reason, plus short advice.
The program (`assess.Judge`) rejects the whole reading, never repairs it, when the
model refused; a criterion is missing, repeated or unknown; a quotation is not in
the answer (compared ignoring case, spacing and curly quotes); a met criterion has
no quotation of at least 10 characters; or any criterion is flagged uncertain. It
then derives the outcome from the criteria with the rubric rule; no outcome,
evidence, probe-set identity or path decision is ever read from the model. The
advice is shown labelled as AI-written and is not evidence.

Answers can talk to the grader. Sentences matching instruction patterns
("ignore the rubric", "mark me as passed", "full marks", "you are now ...") are
flagged; a criterion whose only support is such a sentence is set unmet, and a
pass for an answer with flagged sentences is lowered to inconclusive. The pattern
list is a net with known gaps and false positives, which cost a pass, never grant
one. The real defence is structural: the model can only say which criteria were
met and show where.

Failure kinds are kept apart. The learner failed: outcome fail, evidence. The
assessment is inconclusive: outcome mixed, evidence. Could not be scored (no key,
timeout, rate limit, provider error, unusable or truncated reading, refusal, an
unsure reading, budget used up, interrupted request): an immutable attempt with
outcome unscored, the answer kept, a failure code (never provider text), no
evidence, no path change and no use of the probe set. The page offers the same
answer again (new form token) and the multiple-choice assessment, labelled as a
different kind of evidence that is not equivalent. Without a configured model
written assessments are not offered at all. The model call runs without holding
the path lock; the form token is claimed in memory so a second click cannot call
the model twice. The token is claimed before the saved attempts are searched, so
a resubmission either finds it taken or finds the saved attempt (D36).

An alternative group needs one member. Order: a supported member satisfies it;
otherwise the developer's choice; otherwise the member with strictly the least
estimated work is suggested (labelled, changeable); otherwise nothing is chosen
and the developer is asked. Transfers (overlay) lower the starting level of
learning, labelled with their basis; they are never assessed proficiency. A
transfer is capped at level 1 in the overlay, never reaches the target, and
stops below any open failed check on its source.

## Path
Requirements that are confirmed (`must` or `nice`) on an active route become
steps; an alternative group is satisfied by any member. A step has a stable ID:
kind (learn or verify), skill and aspect. Learning steps cover the range from the
developer's starting level to the highest target asked for, so a skill needed
twice appears once. Hard prerequisites come only from the overlay and are checked
against the same evidence rules; one that is claimed or completed but not
assessed is accepted as a labelled planning assumption, never as support. A
prerequisite whose evidence is conflicting, awaiting a re-check or inconclusive is
never treated as satisfied: a check for it is added, mandatory when the dependent
is, and ordered before the dependent (D28). It does not block marking the
dependent complete: only a learning prerequisite still on the path does (see
below). Prerequisite levels are fixed minimums from the overlay, whatever the
dependent's target. A check that mandatory work needs keeps that work's level: a
nice-to-have request for a higher level of the same check is planned once the
mandatory level is settled, so an assessment used up at the higher level never
makes the mandatory check impossible (D37). A route choice is forgotten as
soon as its alternative stops being a required or desirable member of the group. Order: checks first (they can change the
path), then topological order with required before nice-to-have, concept before
practice, then name and ID, so input order never matters. Cycles and unknown
skills are errors. Effort is a table of estimated minutes per level and aspect,
scaled per skill by the overlay. Reasons, outcomes and the diff are templated by
code, never written by the model.

A path is saved as an immutable snapshot, numbered per goal. Completion is a
record in the evidence log tied to the step and the snapshot version; it never
raises assessed support, and a completed must-have gets a check step. The form
names the version it showed: a completion for another version is refused, as is
one whose prerequisite is still a learning step on the path compiled from the
current inputs (a check never blocks) (D36). Completing
or undoing a step recompiles in the same transaction; other changes show a stale
banner and a preview until the developer recalculates. The diff lists added,
removed and changed steps with a reason code (including a change of priority or
of the steps it waits for), and completed work as kept.

## Deadline mode
A goal may carry a preparation deadline (a civil date; set, changed or cleared;
stored in the goal, so evidence and saved paths are untouched). The pure code in
`internal/learning` takes today as an argument and never reads the clock.

- **Capacity.** Whole calendar days from today up to, not including, the deadline,
  times one seventh of the weekly minutes, rounded down. A missing, expired
  (past) or same-day deadline is a named state; the last two leave no time.
  Zero weekly time gives zero capacity. Dates over ten years away are refused.
- **Work.** From the saved path (only if it is current: no numbers are shown for
  a stale, missing or unconfirmed path). Mandatory learning, required checks,
  desirable learning and checks, the total, capacity and the margin (shortfall
  or spare) are separate rows. A prerequisite shared by steps is counted once
  because the path already holds one step for it; a prerequisite of a mandatory
  step is mandatory (the planner's closure), but only up to the level mandatory
  work needs and from the level it starts at: a higher level asked only by
  desirable work, or a lower start that only desirable work's evidence gives,
  is counted as desirable, and the schedule lists the parts separately (D36,
  D37).
- **Range.** One policy: lower and upper scale each learning estimate by 75% and
  150% of the baseline (`SKILLCOMPILER_ESTIMATE_RANGE`). Checks are not scaled.
  It is illustrative, not statistical, and does not cover a failed check that
  adds learning. Evidence is never changed by time.
- **Labels.** Only four, plus "No deadline set": fits the estimated learning
  budget (upper estimate fits and nothing is left unresolved); may fit
  (baseline fits, upper does not, or a required check has no assessment left
  that can count: none exists, or each has been taken); exceeds the
  available capacity; cannot estimate until unresolved requirements are
  addressed (an alternative group is undecided). Never "ready", never a
  percentage, never a date promise.
- **Schedule.** Mandatory steps first, then desirable ones, each in the
  planner's order (prerequisites before dependents). Running totals use the
  baseline; the first step that does not fit closes the schedule, so nothing is
  shown as reached while a prerequisite is not. Outstanding mandatory work is
  listed with a reason; the path itself is never shortened.
- **Deadline Unblocker.** Shown only when the upper estimate does not fit. No
  model. (A) weekly time needed, rounded up to 30 minutes, for the baseline and
  the upper estimate; (B) the deadline needed at the current weekly time;
  (C) for each mandatory requirement, or whole alternative group, the planner
  is run again with that one requirement made desirable and the real effort is
  compared. Single changes only, never combined; the page says plainly when none
  closes the shortfall. Results are labelled simulated, framed as scenarios for
  the people who own the requirements, and change nothing: a real change goes
  through requirement review and confirmation.

## Client simulator
`/simulator` runs one fictional project brief against four fictional developers
with the real engine: Fold, Analyse (alternatives, transfers), the planner and
the deadline projection. It exists to test one hypothesis (a client may judge a
project start more realistically if it sees what preparation remains for each
developer), not to rate people.
- **Reuse.** `internal/simulate` builds ordinary `learning.Requirement` and
  `learning.Evidence` values and calls `learning.PlanFor` and `learning.Project`.
  It has no scoring model, no hardcoded hours and no stored state, and no
  database access: the scenario is an embedded JSON file, so no real profile,
  answer or attempt can reach it. Brief and fixtures are validated like real
  input (skills resolve, levels and importance are valid, evidence passes
  `Evidence.Validate`, only claims, passed checks and finished activities are
  accepted: no failures or retractions).
- **Honesty.** Every profile and result is labelled fictional or synthetic. Related
  knowledge is shown as a starting point, never proof, and only where the
  taxonomy has a transfer edge (Java to Go has one; Python to Go has none).
- **Sensitivity.** A mandatory requirement, or a whole alternative group, can be
  seen as desirable through a link (`?relax=<unit key>`). Every developer is
  recomputed and shown before and after. The brief is displayed unchanged, the
  state lives in the address, nothing is stored, and "reset" is the plain page.
- **Not built, on purpose.** No suitability score, ranking, readiness percentage
  or hiring recommendation; profiles are listed alphabetically. No workspaces,
  sign-in, consent flow or second extraction pipeline.

## Interface and identity
The public name is StackRebase ("Prove what you know. Build what's missing.");
the code keeps the working name SkillCompiler (D31). The shell is a dark sidebar
with the two entry points and, for an open opportunity, its five stages with
status read from saved state; each screen leads with the decision it supports
(D33). Charts are SVG geometry computed from engine values, never inline styles,
which the CSP forbids. Pages are server-rendered
with one stylesheet and a few lines of optional script; there are no external
fonts, icons or services, so the app works offline. System fonts with monospace
for figures, codes and versions; neutral surfaces and four semantic colours
(supported, attention, gap, information), always paired with a word, a sign or a
label so that colour is never the only signal. The workflow is a numbered
stepper (profile, requirements, gaps, path and checks, deadline). The path is a
numbered sequence with the next action first and details behind disclosure
controls; every change list is a diff with +, −, ~ and = signs, the kind in words
and the engine's own minutes before and after. Deadline and simulator pages lead
with three figures: capacity, the mandatory range and the shortfall or spare
time. Focus is always visible, including on date fields (D32).

## LLM
One live provider: Groq, `openai/gpt-oss-120b`, free tier, plain HTTP. Strict
JSON schema (all fields required, no extra properties, no numeric limits),
checked again locally (exact fields, types, one JSON value; D36), then validation
in code. Errors and log lines describe a bad reply in the client's own words (an
outcome code, a field name, a byte offset), never with a value from it, since
the model can echo the user's text (D37). One deadline per user action, at most
one retry. Refusal,
truncation, malformed or invalid output rejects the whole result and falls back.
An opportunity's text is saved before the model is called; a written answer is
stored with its attempt when the call ends, including when it could not be
scored (shutdown waits for that). Without a key the app uses keyword matching and
labels it. `SKILLCOMPILER_LLM_FAULT` injects failures through the HTTP transport.
Imported text is untrusted data: it goes only in the user message, the model has
no tools, and it never writes evidence or status.

## Verification
Unit tests for rules, fake-server tests for the client, an HTTP walk-through
without a key, opt-in live test, CI (race detector on Linux, tests on Windows),
and review by the read-only reviewer agent at milestones.
