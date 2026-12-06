# Status

Last updated: Sun 6 Dec 2026. Deadline: Wed 9 Dec 09:00 CET (target Tue 8 Dec evening).

## Where we are
M0 (foundation), M1 (goal and requirement review) and M2 (profiles, evidence,
confirmation, gaps) are built. **M3 (deterministic path) is in progress** and is
recorded below once it lands. M4 (assessments) has not started and needs the
owner's go-ahead.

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
| Tests, vet, lint | Pass locally; CI result for the M2 commit is recorded after the push |

## Open items
- Owner: look at every page in a browser (keyboard, narrow window, zoom) and
  note problems. M1 and M2 pages are unreviewed visually.
- Owner: confirm the CI result of each pushed checkpoint in the Actions tab.
- Fill in work log "Looking back" lines as experience accumulates.

## Known limitations
- No assessments yet: nothing writes a pass, fail or inconclusive record. The
  contracts exist and are tested; checks that would write them arrive in M4.
  Pages say "a check is not available yet" instead of faking one.
- Fallback levels are defaults, not read from the text.
- A requirement edit after confirming needs a new confirmation.
- Transfer and prerequisite edges are the agent's judgement, few and unsourced.
- No login. Loopback only; other Host headers are refused.
- Refusal detection is defensive: Groq's documentation shows no refusal field.
- The race detector runs only in CI (no C compiler locally).

## Before the repository becomes public
- Scan the full history for secrets, emails and local paths.
- Sanitise copies of the agent session logs and read them through before adding
  them. The raw logs contain an email address and local paths.
- Re-read the starter kit's submission requirements.
