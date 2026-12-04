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
- **Commits:** to be filled in
- **Looking back:** not reviewed yet.

### D2. Guard rails for working with the agent

- **When:** day 1
- **Area:** agent setup
- **Context:** a public history cannot be rewritten, and decisions must be traceable.
- **Options considered:** manual care only; short instruction file, git hooks and one read-only reviewer agent; multi-agent orchestration.
- **Choice:** the second.
- **Why:** hooks check secrets, personal data and trailers every time; orchestration adds overhead for a solo build. Trade-off: hooks must be enabled per clone.
- **Agent's role:** proposed the setup and wrote it; the owner approved it and ruled out elaborate orchestration.
- **Commits:** to be filled in
- **Looking back:** not reviewed yet.

### D3. A typed overlay beside the unchanged skill graph

- **When:** day 1
- **Area:** data
- **Context:** `parent_id` mixes dialect, runtime and category links, and there are no prerequisites or aliases.
- **Options considered:** edit skills.json; treat parent as prerequisite; keep it untouched and add a validated overlay.
- **Choice:** the overlay, decoded strictly and checked at startup for unknown IDs and cycles.
- **Why:** the supplied data stays traceable and relationships are explicit. Trade-off: only a few skills are curated, and those edges are judgments.
- **Agent's role:** analysed the graph with a script during discovery and proposed the overlay; the owner required the original file to stay unchanged.
- **Commits:** to be filled in
- **Looking back:** not reviewed yet.

### D4. Extracted requirements are proposals the user can correct

- **When:** day 1
- **Area:** data
- **Context:** naming a technology does not make it required ("Python is not required", "Java or Go").
- **Options considered:** every mention is a requirement; must or nice only; add `not_required`, `unconfirmed`, alternative groups and a checked source quote.
- **Choice:** the third. An invented quote downgrades the item to inferred.
- **Why:** honest uncertainty and user control. Trade-off: a found quote still does not prove support, so review stays necessary.
- **Agent's role:** proposed quote checking; the owner corrected the plan, saying quotes are not sufficient and naming the negation and alternative cases.
- **Commits:** to be filled in
- **Looking back:** not reviewed yet.

### D5. SQLite without a C compiler, plain SQL

- **When:** day 1
- **Area:** data
- **Context:** judges must run the app from a clone with as little setup as possible.
- **Options considered:** mattn/go-sqlite3 (needs cgo); modernc.org/sqlite with database/sql; an ORM; JSON files.
- **Choice:** modernc.org/sqlite, plain SQL, versioned by `PRAGMA user_version`.
- **Why:** no C toolchain, transactions, and SQL the owner can review. Trade-off: a large pure-Go dependency tree and no migration tool.
- **Agent's role:** proposed it in the plan, which the owner approved, and wrote the store and its tests.
- **Commits:** to be filled in
- **Looking back:** not reviewed yet.

### D6. One free provider over plain HTTP, with failures treated as normal

- **When:** day 1
- **Area:** architecture
- **Context:** the owner wanted no API spending and preferred Gemini's free tier.
- **Options considered:** Anthropic (paid); Gemini free tier; Groq free tier; local Ollama.
- **Choice:** Groq, `openai/gpt-oss-120b`, strict JSON schema, `net/http`, one retry at most, faults injected at the transport.
- **Why:** no cost, and strict schema output. Gemini's terms allow only paid services for API clients offered to users in the EEA, Switzerland or UK. Trade-off: no Go SDK, and tight free limits not yet measured.
- **Agent's role:** first proposed Anthropic; the owner overruled on cost. The agent checked terms, found the Gemini clause and recommended Groq; the owner chose it.
- **Commits:** to be filled in
- **Looking back:** not reviewed yet.

### D7. Server-rendered HTML, no JavaScript yet

- **When:** day 1
- **Area:** UI
- **Context:** the product needs review and correction screens, and the owner reads no Go.
- **Options considered:** single-page app; command line; `html/template` with forms, with or without HTMX.
- **Choice:** `html/template`, form posts that redirect, one embedded stylesheet.
- **Why:** one language and one binary, automatic escaping, a strict content policy. Trade-off: full page reloads and no progress indicator while the model answers.
- **Agent's role:** challenged the suggested HTMX as not needed yet and proposed deferring it; the owner approved the plan.
- **Commits:** to be filled in
- **Looking back:** not reviewed yet.

## Anything else

Nothing yet.
