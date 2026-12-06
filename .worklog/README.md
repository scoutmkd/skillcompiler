# Work log

## About your build

| | |
|---|---|
| Stack you built in | Go |
| Interface (API, CLI, UI, other) | Server-rendered web UI |
| Coding agent(s) and model(s) | Claude Code (Claude Sonnet 5.5). ChatGPT advised the owner and reviewed plans |
| LLM used in the agent feature | openai/gpt-oss-120b on Groq, free tier |
| Extensions built, if any | None yet |

## Decisions

### D1. Build in Go

- **When:** day 1
- **Area:** architecture
- **Context:** Python home stack, Medium distance: the choice was Go, Java or Kotlin.
- **Options considered:** Go; Java with Spring Boot; Kotlin with Ktor.
- **Choice:** Go.
- **Why:** narrow, well-defined idioms and one-command setup matter for someone who reads none of the three. Trade-off: no sealed types, more boilerplate.
- **Agent's role:** compared the three before any code and recommended Go; the owner reviewed the comparison with a second advisor and chose it.
- **Commits:** 730b75d
- **Looking back:** not reviewed yet.

### D2. Guard rails for working with the agent

- **When:** day 1
- **Area:** agent setup
- **Context:** a public history cannot be rewritten, and decisions must be traceable.
- **Options considered:** manual care only; short instruction file, git hooks and one read-only reviewer agent; multi-agent orchestration.
- **Choice:** the second.
- **Why:** hooks check secrets, personal data and trailers every time; orchestration adds overhead for a solo build. Trade-off: hooks must be enabled per clone.
- **Agent's role:** proposed the setup and wrote it; the owner approved it and ruled out elaborate orchestration.
- **Commits:** 2d57ac7
- **Looking back:** not reviewed yet.

### D3. A typed overlay beside the unchanged skill graph

- **When:** day 1
- **Area:** data
- **Context:** `parent_id` mixes dialect, runtime and category links, and there are no prerequisites or aliases.
- **Options considered:** edit skills.json; treat parent as prerequisite; keep it untouched and add a validated overlay.
- **Choice:** the overlay, decoded strictly and checked at startup for unknown IDs and cycles.
- **Why:** the supplied data stays traceable and relationships are explicit. Trade-off: only a few skills are curated, and those edges are judgments.
- **Agent's role:** analysed the graph with a script during discovery and proposed the overlay; the owner required the original file to stay unchanged.
- **Commits:** 730b75d
- **Looking back:** not reviewed yet.

### D4. Extracted requirements are proposals the user can correct

- **When:** day 1
- **Area:** data
- **Context:** naming a technology does not make it required ("Python is not required", "Java or Go").
- **Options considered:** every mention is a requirement; must or nice only; add `not_required`, `unconfirmed`, alternative groups and a checked source quote.
- **Choice:** the third. An invented quote downgrades the item to inferred.
- **Why:** honest uncertainty and user control. Trade-off: a found quote still does not prove support, so review stays necessary.
- **Agent's role:** proposed quote checking; the owner corrected the plan, saying quotes are not sufficient and naming the negation and alternative cases.
- **Commits:** 4ba2a16, 5fa7c98
- **Looking back:** not reviewed yet.

### D5. SQLite without a C compiler, plain SQL

- **When:** day 1
- **Area:** data
- **Context:** judges must run the app from a clone with as little setup as possible.
- **Options considered:** mattn/go-sqlite3 (needs cgo); modernc.org/sqlite with database/sql; an ORM; JSON files.
- **Choice:** modernc.org/sqlite, plain SQL, versioned by `PRAGMA user_version`.
- **Why:** no C toolchain, transactions, and SQL the owner can review. Trade-off: a large pure-Go dependency tree and no migration tool.
- **Agent's role:** proposed it in the plan, which the owner approved, and wrote the store and its tests.
- **Commits:** bf5d0db
- **Looking back:** not reviewed yet.

### D6. One free provider over plain HTTP, with failures treated as normal

- **When:** day 1
- **Area:** architecture
- **Context:** the owner wanted no API spending and preferred Gemini's free tier.
- **Options considered:** Anthropic (paid); Gemini free tier; Groq free tier; local Ollama.
- **Choice:** Groq, `openai/gpt-oss-120b`, strict JSON schema, `net/http`, one retry at most, faults injected at the transport.
- **Why:** no cost, and strict schema output. Gemini's terms allow only paid services for API clients offered to users in the EEA, Switzerland or UK. Trade-off: no Go SDK, and tight free limits not yet measured.
- **Agent's role:** first proposed Anthropic; the owner overruled on cost. The agent checked terms, found the Gemini clause and recommended Groq; the owner chose it.
- **Commits:** c211bef, 5fa7c98
- **Looking back:** not reviewed yet.

### D7. Server-rendered HTML, no JavaScript yet

- **When:** day 1
- **Area:** UI
- **Context:** the product needs review and correction screens, and the owner reads no Go.
- **Options considered:** single-page app; command line; `html/template` with forms, with or without HTMX.
- **Choice:** `html/template`, form posts that redirect, one embedded stylesheet.
- **Why:** one language and one binary, automatic escaping, a strict content policy. Trade-off: full page reloads and no progress indicator while the model answers.
- **Agent's role:** challenged the suggested HTMX as not needed yet and proposed deferring it; the owner approved the plan.
- **Commits:** 6c21b0e
- **Looking back:** not reviewed yet.

### D8. Profiles with an explicit migration, no accounts

- **When:** day 3
- **Area:** data
- **Context:** gaps need to know whose knowledge is compared. Milestone 1 databases hold goals with no owner.
- **Options considered:** one implicit user; profiles chosen by URL with no login; accounts. For old data: drop it, or attach it.
- **Choice:** profiles without login. Schema 2 attaches saved goals to one "Imported profile"; the database itself refuses a goal without a profile or a move to another profile. Imported goals are not marked confirmed.
- **Why:** keeps saved work and avoids account management. Trade-off: anyone with access to the app sees every profile.
- **Agent's role:** designed and tested the migration against a database built from the first schema. The owner's brief required a tested migration and no authentication.
- **Commits:** 74c8452
- **Looking back:** not reviewed yet.

### D9. Append-only evidence folded in code

- **When:** day 3
- **Area:** data
- **Context:** claiming, passing a check and finishing learning are different facts and must not overwrite each other.
- **Options considered:** one level column per skill; a status field updated in place; an append-only log folded on read.
- **Choice:** the log, per profile, skill and aspect (concept or practice), with the fold and status rules of DESIGN.md. Retractions are records; triggers refuse UPDATE and DELETE. Gaps and the path read only the fold.
- **Why:** history and contradictions stay visible and order-independent. Trade-off: every read folds the log, fine at this size.
- **Agent's role:** implemented the DESIGN.md rules and its "required tests" list unchanged. One conservative addition: a re-check is due only when learning followed every open failure.
- **Commits:** 744ff47
- **Looking back:** not reviewed yet.

### D10. Requirements are confirmed by the developer, revision by revision

- **When:** day 3
- **Area:** product
- **Context:** the AI and the keyword fallback only propose. Unreviewed proposals must not drive a path.
- **Options considered:** treat proposals as final; confirm each item; confirm the whole set.
- **Choice:** whole-set confirmation of a revision counter that every requirement change increments. Confirming is refused while any item is unconfirmed, and marks all items as the developer's own so a model retry cannot replace them.
- **Why:** one explicit step, simple invalidation. Trade-off: any edit needs a new confirmation.
- **Agent's role:** designed it from the owner's brief ("AI output is a proposal").
- **Commits:** 74c8452
- **Looking back:** not reviewed yet.

### D11. Alternatives are resolved in the open

- **When:** day 3
- **Area:** product
- **Context:** "Java or Go" must not demand both, and must not silently pick one.
- **Options considered:** require all; pick the cheapest silently; satisfied first, then the developer's choice, then a labelled suggestion only if clearly cheapest, else ask.
- **Choice:** the last. Related knowledge in the overlay (transfers) shortens learning and is labelled with its basis; it never counts as assessed.
- **Why:** no unnecessary learning and no hidden choice. Trade-off: equal effort leaves the group pending until chosen.
- **Agent's role:** designed the rule from the brief's requirement not to choose silently. The transfer edges are the agent's judgement, not sourced data.
- **Commits:** 744ff47
- **Looking back:** not reviewed yet.

### D12. Refuse unexpected Host headers

- **When:** day 3
- **Area:** security
- **Context:** the app has no login, so a web page could reach it through DNS rebinding.
- **Options considered:** accept any host; check the Origin header only; allow-list host names.
- **Choice:** allow `localhost`, `127.0.0.1`, `::1`, the configured listen host and `SKILLCOMPILER_ALLOWED_HOSTS`; others get 403. The port is not checked.
- **Why:** rebinding keeps the attacker's name in Host. Trade-off: a proxy under another name needs configuring.
- **Agent's role:** implemented it; the owner's brief named the gap, recorded earlier in STATUS.md.
- **Commits:** 74c8452
- **Looking back:** not reviewed yet.

### D13. A deterministic planner with stable step identities

- **When:** day 3
- **Area:** architecture
- **Context:** the path must be explainable, repeatable and comparable from one version to the next. A model must not decide what is on it.
- **Options considered:** ask the model for a path; a graph library; plain Go expansion of overlay prerequisites with Kahn ordering and a fixed tie-break.
- **Choice:** the last. A step's ID is kind, skill and aspect, so a changed target or estimate is a "changed" step, not a removal and an addition. Hierarchy (`parent_id`) is never a prerequisite. Cycles and unknown skills fail loudly. Checks come first, then required, then nice-to-have.
- **Why:** identical and shuffled inputs give an identical plan (tested by hash). Trade-off: one step per skill and aspect covers a whole range of levels, so progress inside it is not tracked.
- **Agent's role:** designed and wrote it from the brief and DESIGN.md. Activities are curated for ten skills only; the rest use a labelled template exercise. No resource links, by rule.
- **Commits:** pending
- **Looking back:** not reviewed yet.

### D14. Immutable snapshots; completion is evidence

- **When:** day 3
- **Area:** data
- **Context:** finishing a task must not be mistaken for proving a skill, and a changed path must say why it changed.
- **Options considered:** edit the path in place; store snapshots with a done flag; immutable snapshots, completion as a record in the evidence log.
- **Choice:** the last. Each path is stored once and never edited. A completion is an evidence record tied to the step and the path version; it never raises assessed support, and a must-have completed this way gets a check step. Completing or undoing recompiles in one transaction. Other changes show a stale banner and a preview until the developer recalculates. The diff and its reason codes are templates over the actual inputs.
- **Why:** completed work survives every path change and the audit trail stays whole. Trade-off: profile edits do not recompile on their own.
- **Agent's role:** designed it from the brief; the owner required that completion stay distinct from proficiency.
- **Commits:** pending
- **Looking back:** not reviewed yet.

## Anything else

Nothing yet.
