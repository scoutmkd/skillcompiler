# Work log

## About your build

| | |
|---|---|
| Stack you built in | Go |
| Interface (API, CLI, UI, other) | Server-rendered web UI |
| Coding agent(s) and model(s) | Claude Code: Sonnet 5.5 built M0 to M6.5 and prepared the release; Opus 5.5 did the M7 review fixes, branding and interface, and the M8C and M8D corrections. Owner-reported, outside the repo: Gemini (product research), ChatGPT (orchestration, checkpoint checks, product review) |
| LLM used in the agent feature | openai/gpt-oss-120b on Groq, free tier |
| Extensions built, if any | Deadline plan with the Deadline Unblocker; Client Bridgeability Simulator |

Each entry keeps the template's fields, written as short labelled sentences.
## Decisions
### D1. Build in Go (day 1 · architecture)
- **Context and options:** Python home stack, Medium distance. Go, Java with Spring Boot, or Kotlin with Ktor.
- **Choice and why:** Go. Narrow idioms and one-command setup matter for an owner who reads none of the three. Trade-off: no sealed types, more boilerplate.
- **Agent's role:** compared the three before any code and recommended Go; the owner reviewed the comparison with a second advisor and chose it.
- **Commits:** 730b75d · **Looking back:** all Go, clean tool checks, one-command setup. Owner: did not try to learn or independently review Go during the hackathon.
### D2. Guard rails for working with the agent (day 1 · agent setup)
- **Context and options:** a public history cannot be rewritten and decisions must be traceable. Manual care only; a short instruction file, git hooks and one read-only reviewer agent; multi-agent orchestration.
- **Choice and why:** the second. Hooks check secrets, personal data and trailers every time; orchestration adds overhead for a solo build. Trade-off: hooks must be enabled per clone.
- **Agent's role:** proposed and wrote the setup; the owner approved it and ruled out elaborate orchestration.
- **Commits:** 2d57ac7 · **Looking back:** the hooks were enabled in this clone and the later scan found no secret; there is no record of how often they ran or what they stopped. The reviewer found real defects twice. Owner: relied on agents for technical verification and cannot say which defects would otherwise have been missed.
### D3. A typed overlay beside the unchanged skill graph (day 1 · data)
- **Context and options:** `parent_id` mixes dialect, runtime and category links; there are no prerequisites or aliases. Edit skills.json; treat parent as prerequisite; keep it untouched and add a validated overlay.
- **Choice and why:** the overlay, decoded strictly and checked at startup for unknown IDs and cycles. The supplied data stays traceable. Trade-off: only a few skills are curated and those edges are judgments.
- **Agent's role:** analysed the graph with a script and proposed the overlay; the owner required the original file to stay unchanged.
- **Commits:** 730b75d · **Looking back:** the supplied graph stayed unchanged; the overlay's edges are few, and one (Docker needing Linux) was removed after review.
### D4. Extracted requirements are proposals the user can correct (day 1 · data)
- **Context and options:** naming a technology does not make it required ("Python is not required", "Java or Go"). Every mention is a requirement; must or nice only; add `not_required`, `unconfirmed`, alternative groups and a checked source quote.
- **Choice and why:** the third; an invented quote downgrades the item to inferred. Honest uncertainty and user control. Trade-off: a found quote still does not prove support, so review stays necessary.
- **Agent's role:** proposed quote checking; the owner corrected the plan, saying quotes are not sufficient and naming the negation and alternative cases.
- **Commits:** 4ba2a16, 5fa7c98 · **Looking back:** review before confirmation held up; a quote still does not prove support.
### D5. SQLite without a C compiler, plain SQL (day 1 · data)
- **Context and options:** judges must run the app from a clone with little setup. mattn/go-sqlite3 (needs cgo); modernc.org/sqlite; an ORM; JSON files.
- **Choice and why:** modernc.org/sqlite, plain SQL, versioned by `PRAGMA user_version`. No C toolchain, transactions, SQL the owner can review. Trade-off: a large pure-Go dependency tree and no migration tool.
- **Agent's role:** proposed it in the plan, which the owner approved, and wrote the store and tests.
- **Commits:** bf5d0db · **Looking back:** a clean clone runs without a C compiler; the cost is that the race detector runs only in CI.
### D6. One free provider over plain HTTP, with failures treated as normal (day 1 · architecture)
- **Context and options:** the owner wanted no API spending and preferred Gemini's free tier. Anthropic (paid); Gemini free tier; Groq free tier; local Ollama.
- **Choice and why:** Groq, `openai/gpt-oss-120b`, strict JSON schema, `net/http`, one retry at most, faults injected at the transport. No cost, strict schema output; Gemini's terms allow only paid services for API clients offered in the EEA, Switzerland or UK. Trade-off: no Go SDK, tight free limits.
- **Agent's role:** first proposed Anthropic; the owner overruled on cost. The agent found the Gemini clause and recommended Groq; the owner chose it.
- **Commits:** c211bef, 5fa7c98 · **Looking back:** the free tier covered the live runs; failures can be shown without a network. Owner: no observation beyond the test results.
### D7. Server-rendered HTML, no JavaScript yet (day 1 · UI)
- **Context and options:** review and correction screens; the owner reads no Go. Single-page app; command line; `html/template` forms, with or without HTMX.
- **Choice and why:** `html/template`, form posts that redirect, one stylesheet. One language and binary, automatic escaping, strict content policy. Trade-off: full page reloads.
- **Agent's role:** challenged the suggested HTMX as not yet needed; the owner approved the plan. · **Commits:** 6c21b0e · **Looking back:** server rendering held to the end; a small optional script was added later for busy messages.
### D8. Profiles with an explicit migration, no accounts (day 3 · data)
- **Context and options:** gaps need to know whose knowledge is compared; M1 goals have no owner. One implicit user; profiles without login; accounts. Old data: drop or attach.
- **Choice and why:** profiles without login. Schema 2 attaches saved goals to an "Imported profile", not marked confirmed; the database refuses a goal without a profile or a move to another. Trade-off: anyone with access sees every profile.
- **Agent's role:** designed and tested the migration against a database built from schema 1. The owner's brief required a tested migration and no authentication.
- **Commits:** 74c8452 · **Looking back:** fine for a local single-user tool; anything shared would need accounts.
### D9. Append-only evidence folded in code (day 3 · data)
- **Context and options:** claiming, passing a check and finishing learning are different facts. One level per skill; a status updated in place; an append-only log folded on read.
- **Choice and why:** the log, per profile, skill and aspect, with the fold rules of DESIGN.md; retractions are records; triggers refuse UPDATE and DELETE. History and contradictions stay visible. Trade-off: every read folds the log.
- **Agent's role:** implemented the DESIGN.md rules and test list unchanged, plus one conservative addition: a re-check is due only when learning followed every open failure.
- **Commits:** 744ff47 · **Looking back:** the evidence rules survived two reviews; Fold still skips invalid records silently (the store validates them first).
### D10. Requirements are confirmed by the developer, revision by revision (day 3 · product)
- **Context and options:** proposals must not drive a path unreviewed. Treat them as final; confirm each item; confirm the whole set.
- **Choice and why:** whole-set confirmation of a revision counter that every change increments; refused while any item is unconfirmed; confirming marks items as the developer's own so a model retry cannot replace them. Trade-off: any edit needs a new confirmation.
- **Agent's role:** designed it from the owner's brief ("AI output is a proposal"); the owner later accepted it, including for fallback results.
- **Commits:** 74c8452 · **Looking back:** revision-based confirmation worked; a later review found unguarded writes around it, since fixed.
### D11. Alternatives are resolved in the open (day 3 · product)
- **Context and options:** "Java or Go" must not demand both nor silently pick one. Require all; pick the cheapest silently; supported first, then the developer's choice, then a labelled suggestion only if strictly cheapest, else ask.
- **Choice and why:** the last. Overlay transfers shorten learning, labelled by basis, never counting as assessed. Trade-off: equal effort leaves the group pending.
- **Agent's role:** designed the rule from the brief's "do not choose silently"; the owner later accepted labelled suggestions. Transfer edges are the agent's judgement.
- **Commits:** 744ff47 · **Looking back:** two edge cases in alternative groups surfaced later and were fixed or explained.
### D12. Refuse unexpected Host headers (day 3 · security)
- **Context and options:** no login, so DNS rebinding could reach the app. Accept any host; check Origin only; allow-list host names.
- **Choice and why:** allow `localhost`, `127.0.0.1`, `::1`, the listen host and `SKILLCOMPILER_ALLOWED_HOSTS`; others get 403; the port is not checked. Trade-off: a proxy under another name needs configuring.
- **Agent's role:** implemented it; the owner's brief named the gap. · **Commits:** 74c8452 · **Looking back:** no problem found.
### D13. A deterministic planner with stable step identities (day 3 · architecture)
- **Context and options:** the path must be explainable, repeatable and comparable. Ask the model; a graph library; plain Go expansion of overlay prerequisites with Kahn ordering and a fixed tie-break.
- **Choice and why:** the last. A step ID is kind, skill and aspect, so a new target is "changed", not removed and added. Parent skills are never prerequisites; cycles fail loudly; checks first, then required, then nice. Shuffled inputs give an identical plan (tested). Trade-off: one step covers a range of levels.
- **Agent's role:** designed and wrote it. Activities are curated for ten skills only; the rest use a labelled template. No links.
- **Commits:** ceb6498 · **Looking back:** deterministic output made the diffs, the what-ifs and the asserted demo figures possible.
### D14. Immutable snapshots; completion is evidence (day 3 · data)
- **Context and options:** finishing a task must not look like proof, and a changed path must say why. Edit in place; snapshots with a done flag; immutable snapshots with completion as an evidence record.
- **Choice and why:** the last. Completion is tied to step and path version, never raises assessed support, and a completed must-have gets a check step. Completing or undoing recompiles in one transaction; other changes show a stale banner and preview. Reason codes are templates.
- **Agent's role:** designed it; the owner required completion to stay distinct from proficiency.
- **Commits:** 63b1a05 · **Looking back:** immutable snapshots became the basis of the recompilation diff. Completion did not check prerequisites or the version shown until D36.
### D15. Fix review findings that distort advice or M4; defer the rest (day 3 · quality)
- **Context and options:** the owner asked for an independent read-only review before M4. Fix every finding; fix only critical and high ones; fix those plus the medium ones M4 depends on and record the rest for M7.
- **Choice and why:** the third. Fixed: custom skills crashing the path, transfers completing a target, too-generous transfers, the forced Docker to Linux edge, pending changes absorbed into a completion, failed sources still giving credit, checks without a probe reference. Trade-off: a dozen medium and low items wait (docs/STATUS.md).
- **Agent's role:** the reviewer agent found them by reading only; the coding agent triaged, fixed and tested them. The owner set the rule (fix critical and high, record the rest). Whether the reviewer's overlay judgement is right still needs a human technical review.
- **Commits:** 890d0e2 · **Looking back:** deferring cost one more pass; the prerequisite finding needed a new rule (D28).
### D16. Stateless keyed assessments with immutable attempts, scored by code (day 3 · architecture, M4)
- **Context and options:** an assessment must be auditable, safe to submit twice, and impossible to corrupt. Score in the browser; create a draft attempt row when the page opens; render a stateless form with a one-time nonce and score on submit.
- **Choice and why:** the third. Nothing is stored for an abandoned page; the nonce makes a double post return the first attempt; the key never reaches the browser. One transaction stores evidence, path snapshots and an immutable attempt row, and triggers tie the attempt to its goal's profile and its evidence. Pending changes to other inputs get their own snapshot, so the diff shows only what the assessment did. Trade-off: no timing data, and a stale form is still accepted as evidence about the profile.
- **Agent's role:** designed and wrote it; the brief set the scoring rule, the repeat rule and the integrity requirements.
- **Commits:** b847a01 · **Looking back:** a later review found submissions were not tied to a check on the path; now they are. Forms for an older set version are refused since D36.
### D17. A small curated question bank, written by the agent (day 3 · content, M4)
- **Context and options:** probe sets could be generated by the model at run time (the P1 idea in DESIGN.md), copied from outside sources, or written and versioned by hand. A model-written key would make the model the judge of its own questions.
- **Choice and why:** hand-written, versioned JSON compiled into the program: 40 sets (6 skills) with three questions each. Deterministic, offline and reviewable. Trade-off: narrow coverage, content that nobody but the agent has read, and a length cue the tests only bound (correct option longest in 73%).
- **Agent's role:** wrote all 120 questions and their explanations, then rebalanced option lengths after measuring the cue. No domain expert has reviewed them; STATUS lists that as open.
- **Commits:** b847a01 · **Looking back:** the bank had a strong length cue (key longest in 73%), reduced by D29 but not every cue is gone, and one wrong key later (D35). Owner: has not independently validated the questions; no human expert has.
### D18. Reading the rubric rule (day 3 · scoring, M5)
- **Context and options:** DESIGN said "all required criteria pass, fewer than half fail, otherwise mixed", which has no case for exactly half unmet or for an optional miss. Options: (a) pass needs every criterion; (b) fail at half or more unmet, pass when all required are met, else mixed; (c) fail only when a required criterion is unmet.
- **Choice and why:** (b). It follows the text (fewer than half may fail, required must pass), is deterministic and makes the keyed analogue clear: 3 criteria, two missed is a fail. Trade-off: with 3 criteria a single optional miss still passes, which is more permissive than the keyed rule (2 of 3 is only inconclusive). Accepted explicitly by the owner on 6 Dec.
- **Agent's role:** chose the reading, wrote `ScoreRubric` and its table test (exactly half unmet fails).
- **Commits:** 0f527b2 · **Looking back:** kept, and accepted by the owner; exactly-half is covered by a test.
### D19. The model proposes judgements; the program validates and decides (day 3 · trust boundary, M5)
- **Context and options:** the model could grade the answer, return a score, or only judge criteria. Responses could be repaired when slightly wrong, or rejected.
- **Choice and why:** per-criterion judgements only, each with a quotation, validated as a whole and rejected, never repaired, on any break: refusal, missing/duplicate/unknown ID, quotation not in the answer, a met point without a real quotation, any uncertainty. The outcome comes from the rubric rule. An unsure model gives "could not be scored", not a mixed result, so model doubt is never recorded as a fact about the learner. Trade-off: an honest but cautious model makes more retries.
- **Agent's role:** designed the schema, `assess.Judge` and the failure codes, and wrote the mocked contract tests.
- **Commits:** 0f527b2 · **Looking back:** the model judged each criterion and the program computed the outcome; in one live case the model marked an injected answer fully met and the program's cap made it inconclusive.
### D20. Failures are stored as unscored attempts (day 3 · failure handling, M5)
- **Context and options:** on a failure the page could re-render the form (answer kept only in the browser) or store the attempt. The model call could hold the global lock or not.
- **Choice and why:** every failure after the answer was accepted is an immutable attempt with outcome `unscored`: the answer is kept, no evidence is written and the path is untouched, and the probe set is not used up. A retry uses a fresh token and prefilled text. The lock is not held during the model call (up to 45 s); an in-memory token claim stops double calls. Trade-off: failed attempts clutter the history, but they are visible and honest.
- **Agent's role:** implemented it and tested 16 failure kinds, duplicates, concurrency and an interrupted request.
- **Commits:** 0f527b2 · **Looking back:** no unscored response in the live runs; the failure path is in the recording runbook (no video exists yet).
### D21. Instructions inside an answer (day 3 · security, M5)
- **Context and options:** answers may try to steer the grader. Options: rely on the prompt, filter by pattern, or reject such answers.
- **Choice and why:** the prompt treats the answer as data, and the program also flags instruction-like sentences by pattern, sets aside any point supported only by one, and lowers a pass to inconclusive. The patterns miss rewordings and flag some honest sentences; both cost a pass at worst. Not claimed to be secure.
- **Agent's role:** wrote the patterns and tests (four required phrases, a model that obeys, an honest model).
- **Commits:** 0f527b2 · **Looking back:** the patterns also flagged honest sentences and were narrowed; they remain a safety net only.
### D22. Written bank and evaluation fixtures (day 3 · content and testing, M5)
- **Context and options:** more sets, or a small set with a way to measure. Live checks cost free-tier calls.
- **Choice and why:** 8 written sets (6 skills), 15 invented answers with expected outcomes in `internal/assess/testdata`. Offline tests use a scripted model and never claim to measure a model; one opt-in test calls the real model. The key was not available to the agent; the owner ran the live test on 6 Dec: 15 of 15 matched, none of the four injection cases passed, 84.64 s. A smoke test, not accuracy, and not proof of injection safety.
- **Agent's role:** wrote the rubrics, answers and tests. No expert reviewed them.
- **Commits:** 0f527b2 · **Looking back:** three owner live runs matched (15/15, then 18/18, then 18/18 on the D35 rubrics); smoke tests, not accuracy.
### D23. A Go code-review question on the existing rubric infrastructure (day 3 · content, M5 follow-up)
- **Context and options:** the advisor found the Go written question too abstract. Options: a new competency or format; a code-execution exercise; one more written set whose prompt carries a short snippet that is shown, never run.
- **Choice and why:** the last: `go-written-practice-2-a`, an HTTP handler that logs a lookup error but keeps going (200 with `null`), under the existing skill, aspect and level (Go, practice, 2), four criteria (three required), the model sees the snippet as context. Existing IDs and attempts are untouched. Trade-off: one snippet is a narrow sample, and the page says so.
- **Agent's role:** drafted the snippet, rubric and three fixtures; the content has had no domain-expert validation. The advisor proposed the exercise; the owner authorised it.
- **Commits:** 3b3cd98 · **Looking back:** the three code-review cases matched live, on rubric version 1 and again on version 2.
### D24. Deadline planning: pure projection over the saved path, one range policy (day 3 · M6)
- **Context and options:** the path already has minutes per step. Options: store a duration per goal; compute a date forecast; project the saved path against calendar capacity with a labelled range. Range options: a statistical model; per-skill ranges; one convention.
- **Choice and why:** capacity = whole days x weekly/7, rounded down, from a caller-supplied today (no clock in the domain); the deadline is a nullable goal column (schema 5, additive, tested from a schema-4 file); the range is 75% / 150% of learning estimates (checks unscaled), configurable, called illustrative; four cautious labels, no readiness wording; numbers only for a current saved path. Trade-off: honest but coarse, and the range does not cover failed checks.
- **Agent's role:** designed and wrote the code and tests; the owner's brief set the labels and constraints.
- **Commits:** 1decaf3 · **Looking back:** code and design disagreed on one label until a review caught it.
### D25. Deadline Unblocker by recomputation, never combined (day 3 · M6)
- **Context and options:** when the work does not fit. Options: an LLM suggests fixes; subtract a requirement's minutes; rerun the planner with one requirement made desirable, plus arithmetic for time and dates.
- **Choice and why:** the last, deterministic. Subtraction would miss shared prerequisites and alternative groups, so each hypothetical rebuilds the plan (a group moves as one unit). Single changes only; stated plainly when none helps; shown as simulated scenarios for requirement owners, with real changes only through confirmation. Weekly time is rounded up to 30 minutes. Trade-off: no combinations.
- **Agent's role:** implemented; the owner's brief defined the three alternatives and the framing.
- **Commits:** 1decaf3 · **Looking back:** recomputing with the real planner also served the simulator; combinations are still not tried.
### D26. Product identity and scope freeze (day 3 · direction)
- **Context and options:** the owner's brief names the public product StackRebase ("Prove what you know. Build what's missing.") and freezes features after M6.5. Options: rename the repository, module and settings now; or keep every technical name and apply the public name once, in M7.
- **Choice and why:** the second. A rename now would touch the module path, settings and database file names for no scored benefit and could break the working build late. The brief is the owner's direction; it cites no research here, and none is claimed. Trade-off: the pages still say SkillCompiler until M7.
- **Agent's role:** recorded the direction and the freeze; no renaming done. · **Commits:** 74465c4 · **Looking back:** the name was applied to what people see only; trademark status is unchecked.
### D27. Client simulator as fixtures through the real engine, state in the address (day 3 · M6.5)
- **Context and options:** show a client what preparation each developer would need. Options: client workspaces with stored briefs and consent; a second scoring model; one embedded brief and four invented developers run through the existing engine, with what-ifs held in the query string.
- **Choice and why:** the third. No tables, no sign-in and no real profile can reach it; every figure is the engine's own, so there is nothing separate to defend or to drift (the demo figures are asserted in tests). Alphabetical order, no scores or rankings, a stated hypothesis and limits. Trade-off: it demonstrates an idea; it is not a client product, and one scenario is a narrow sample.
- **Agent's role:** designed and built it; the owner's brief set the scope, the demo story and the wording limits.
- **Commits:** 74465c4 · **Looking back:** reusing the engine kept figures consistent; the first presentation was too long and was redesigned (D33).
### D28. Doubtful prerequisites get a check; fixed prerequisite levels stay (day 3 · M7A)
- **Context and options:** deferred finding 9: a conflicting, re-learnt or inconclusive prerequisite counted as satisfied. Options: treat it as missing and add learning; add a check before the dependent; leave it and label it.
- **Choice and why:** a check, merged with any check already planned, mandatory when the dependent is, and the dependent waits for it. Learning would ignore evidence the developer has; a label alone hides the doubt. Claims stay labelled planning assumptions. Levels stay fixed minimums (finding 4): scaling them would invent relationships. Trade-off: more checks on such paths.
- **Agent's role:** chose and implemented the rule within the owner's brief (conservative, explicit, no invented edges); tests for each evidence state.
- **Commits:** 86da23c · **Looking back:** conservative; its effect on real users is untested.
### D29. Keyed bank: rewrite option wording, bump every set's version (day 3 · M7A)
- **Context and options:** the key was the longest option in 73% of questions. Options: new questions; shuffle or pad options mechanically; rewrite distractors and keys to comparable lengths, keeping questions, keys and explanations.
- **Choice and why:** the last, by hand for 92 questions, measured by script (now 25% longest, 23% shortest, ratio 1.02) and guarded by a tighter test. All 40 sets go to version 2 under the existing contract: old attempts keep their record and repeat protection by set ID still holds. Trade-off: other wording cues may remain; this is the agent's review, not an expert's.
- **Agent's role:** rewrote and measured; the owner's checklist covers SQL and PostgreSQL.
- **Commits:** 86da23c · **Looking back:** not as safe as stated: one rewrite left a wrong option under the key (go-concept-2-b q3) from 86da23c until D35, and length tests could not see it. Length cue reduced, not eliminated.
### D30. M7A review fixes that change behaviour (day 3 · M7A)
- **Context and options:** the reviewer agent (read-only, ran nothing) reported R1 to R10 and the browser pass found two defects. Options per item: fix, document, or defer to after the competition.
- **Choice and why:** fixed R1 to R8 and R10: narrower instruction patterns; "may fit" needs the baseline, as DESIGN already said; a submission must match a check on the latest path (a check is closed by learning after a failure); shutdown waits for judging; calendar-year limit; writes under the lock; route choices pruned; date-field focus and table overflow. R9 (style) kept. Trade-off: some old tests that took a check after it closed were rewritten to complete the learning first.
- **Agent's role:** triaged and implemented; the browser pass ran headless Chrome by script, outside the repository, on a synthetic database.
- **Commits:** 86da23c · **Looking back:** each fix has a test; CI passed.
### D31. Apply StackRebase to the interface and documents only (day 3 · M7B)
- **Context and options:** the owner approved the public name, tagline and description in the M7 brief. Options: rename everything (module, settings, database); rename only what people see.
- **Choice and why:** what people see: header, titles, landing page, footer, README, DEMO, mark and favicon. Technical names stay, as D26 planned; a late rename would risk the working build for no user benefit. No trademark clearance is claimed. Trade-off: two names in the repository, explained in the README.
- **Agent's role:** applied the owner's decision and drew the mark. · **Commits:** 484b0bb · **Looking back:** two names in one repository, explained in the README.
### D32. Visual system: one stylesheet, system fonts, diff-style changes (day 3 · M7B)
- **Context and options:** the pages worked but read as plain forms. Options: a CSS framework or web fonts; a frontend framework (excluded by the brief); a small hand-written system on the existing templates.
- **Choice and why:** the last: system fonts with monospace for figures, four semantic colours always paired with words or signs, a numbered stepper, the path as a sequence, Git-style change lists, three headline figures on deadline and simulator pages. Works offline; no dependency. Trade-off: hand-written CSS, checked by headless Chrome and screenshots, not by a designer or a user.
- **Agent's role:** designed and implemented; checked by headless Chrome and screenshots. · **Commits:** 484b0bb · **Looking back:** the owner withheld visual and usability acceptance (admin-portal feel); see D33.
### D33. Product-experience refinement after the owner withheld visual acceptance (day 3 · M7C)
- **Context and options:** the owner and advisor accepted M7A and M7B technically but withheld visual and usability acceptance: the screenshots read as an internal admin portal (long scrolling, repeated disclaimers, forms dominating, a repetitive simulator, hard mobile use). Options: restyle the same layout again; redesign each screen around its decision with presentation-only view helpers; a frontend framework (excluded).
- **Choice and why:** the second: a dark sidebar workspace with real stage status; compact requirement rows with editing on demand; the path with the latest diff on top and the next learning activity and the next check apart; a deadline decision panel with an SVG range bar; a simulator dashboard with one shared-scale chart. Helpers only scale engine values; no route, schema, scoring or engine change. Trade-off: more template logic, judged from headless-Chrome screenshots, not by users.
- **Agent's role:** designed, implemented and iterated on rendered screenshots; the owner's brief set goals and limits.
- **Commits:** f0353d6 · **Looking back:** the owner and advisor accepted the screenshots, and the owner considers the final redesign better; no formal usability testing was done.
### D34. Release preparation: say only what the code does, keep release material private (day 4 · documentation, M8A)
- **Context and options:** the repository will be read by judges who have never seen it. Options: publish the working notes as they are; rewrite the README for a newcomer and correct what is inaccurate; add audit reports and session logs to the repo before the owner has read them.
- **Choice and why:** the second; audit, compliance matrix and sanitized logs stay outside the repo until the owner reviews them. Corrected: "proves the level" wording; two README claims that overstated the code (written answers are stored after the call; the injection filter is no guarantee); a demo client name that could be read as a real company; D15 to D33 labelled day 4 though committed on day 3; "no extensions". Added a recording runbook and pinned its figures in a test. Trade-off: no new features or design changes, so known limits stay.
- **Agent's role:** audited, sanitized, wrote and corrected; the errors listed were the agent's own. Publication needs the owner.
- **Commits:** c5554fd · **Looking back:** provisionally accepted by the owner; the assessment content review followed (D35).
### D35. Review the whole assessment bank and pin the keyed answers (day 4 · content and testing, M8A.1)
- **Context and options:** the advisor reported weak or ambiguous questions, and the review then found a wrong answer key left by the D29 rewrite. Options: fix only the reported items; review all 120 questions and 9 rubrics; add questions (excluded by the owner).
- **Choice and why:** review all and change only defects: 23 questions in 13 keyed sets and 3 rubrics, versions raised, set IDs and key positions kept, and each keyed answer's text pinned in a test so a swap fails. Earlier evidence is left as recorded. Trade-off: the pin catches changes, not an answer wrong from the start; no human expert has checked the bank.
- **Agent's role:** found the key defect, checked claims by execution (SQLite, Python, Go) or official documentation and made the changes; the advisor raised the first findings and the owner set the scope.
- **Commits:** f4ef071 · **Looking back:** the owner re-ran the live evaluation on the revised rubrics: 18/18. The revised Docker practice rubric has no live case.
### D36. Correct the defects an independent audit reproduced, nothing more (day 4 · quality, M8C)
- **Context and options:** an independent Codex audit of a2d9080 scored it 78.55/100 and recommended it for the shortlist, and its tests reproduced four runtime defects: a shared prerequisite counted wholly mandatory (G-01), completion past an open prerequisite (G-02), a reply breaking the schema accepted (L-01), an older failed extraction overwriting a newer live one (L-02). It also confirmed from the source G-03, L-03, L-05, A-02, A-03, U-01 and U-02. Options: disclose and narrate; also take on its larger design items; correct the defects narrowly, features and design still frozen.
- **Choice and why:** the third, authorised by the owner. A shared step keeps one ID and records its mandatory part, which the projection splits off; completion checks current prerequisites and the path version shown; replies are checked locally (exact fields, types, one JSON value); extraction decides under the lock from the goal as it is then; the nonce is claimed before the saved-attempt lookup; forms name their set version; one SQL prompt narrowed (sql-practice-2-b v4); effort and what-if labels. Small fixes for G-04, G-05, G-06 (label only), G-08 and G-09. Trade-off: in-process callers may pass no version (zero); the web layer always sends one.
- **Agent's role:** reproduced the failures with the audit's unchanged overlay, found the causes, fixed and tested them; the audit and the scope are the owner's. Deferred: G-07, G-10 to G-12, L-04, A-01, A-04, A-05.
- **Commits:** b368fbb, b762cc0, 4f3dc6d, 1df6156, df7c07e (docs) · **Looking back:** overlay: three failing groups down to one, schema_gap, which expects the defect and cannot pass (a native test covers its reply); 52/52 browser checks; demo figures unchanged. Codex revalidated df7c07e at 81.65/100 and confirmed the four defects corrected; it found three residuals (D37). The owner's live run on df7c07e passed (below).
### D37. Close the residuals the revalidation reproduced, nothing more (day 4 · quality, M8D)
- **Context and options:** Codex revalidated df7c07e (81.65/100, up from 78.55; shortlist still recommended) and reproduced three residuals: a nice-to-have's evidence lowered where a shared step's mandatory part starts (G-01a, +60 baseline min); a nice-to-have's higher check replaced an available mandatory one, which then looked impossible (G-01b); a value from a malformed reply reached the local warning log (R-01). An older screenshot also showed the simulator overflowing on a phone. Options: disclose them under the freeze; correct them narrowly; redesign merged steps.
- **Choice and why:** the second, authorised by the owner. The mandatory part keeps its own start (`must_from`, omitted when equal, so older hashes hold); a check keeps the level mandatory work needs, and a higher nice-to-have check waits until that level is settled; reply errors use the client's own words and the warning names the outcome code; a requirement chip may wrap. Trade-off: that waiting check's 20 min are not counted until then (nor were they before), and a desirable rest can be two level ranges.
- **Agent's role:** reproduced the three with the revalidation's unchanged tests and the overflow at 390 and 320 px in headless Chrome, then fixed and tested them; the revalidation and the scope are the owner's.
- **Commits:** f8c41fb, fac4683, 795da8b, and the documentation commit that adds this list · **Looking back:** the revalidation's tests all pass; prompt, schema and provider are unchanged, so the df7c07e live results still apply to the reply format.
## Anything else
- Verification reported by the owner on 6 Dec: CI run 47696570092 for 2625a53 passed (Windows and Linux, race detector included); the 18-case live written evaluation passed 18/18 in 103.01 s (3/3 code-review cases, 4/4 injection cases not passed, 0 unscored). A smoke test on invented answers, not a measure of accuracy or security.
- Owner's live run on df7c07e, 7 Dec (openai/gpt-oss-120b): written evaluation 18/18 (5/5 correct answers passed, 4/4 injection cases not passed, 3/3 code-review cases, 0 unscored, 104.72 s); extraction passed (1.437 s, 1,275 tokens in, 600 out; SQL and PostgreSQL mandatory, Java or Golang as group 1, Python not required, Docker desirable); package 108.497 s. It shows the stricter M8C reply checks accept the real provider's replies on these cases; not accuracy or security. Codex's revalidation reports CI run 47853060335 passed at df7c07e (Linux race included).
- Owner, on what to improve next: cannot yet name specific technical changes, since Go development is outside their professional domain.
