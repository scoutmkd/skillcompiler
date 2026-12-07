# StackRebase

**Prove what you know. Build what's missing.**

An evidence-driven stack readiness compiler connecting developer competencies
with real project requirements and deadline-aware preparation plans.

**Built in Go** (standard-library `net/http` and `html/template`, SQLite through
the pure-Go `modernc.org/sqlite`, optional Groq `openai/gpt-oss-120b`). Entry for
the Proxify "Go beyond your stack" hackathon.

StackRebase is the public name. The code keeps its working name, SkillCompiler:
the Go module, packages, `SKILLCOMPILER_*` settings and the database file are
unchanged. No trademark clearance has been done for the name.

## The problem

A developer who is offered a project in an unfamiliar stack gets a list of
requirements and a start date. Generic roadmaps ignore what the developer already
knows, treat a self-reported "I know Docker" like a passed test, and say nothing
about whether the time before the start is enough. StackRebase compares a
project's requirements with the developer's *evidence*, builds an ordered
learning path, rebuilds it when the evidence changes, and shows what the time
before a deadline can and cannot cover.

## Run it

Requires Go 1.27 or newer. No API key, database server or C compiler is needed.

    git clone <this repository>
    cd <the folder>
    go run ./cmd/skillcompiler

Open <http://127.0.0.1:8080>. Data is saved in `skillcompiler.db` in the current
folder; delete that file to start again. Stop with Ctrl+C. There is no login, so
the server listens on loopback only and refuses unexpected `Host` headers.

Without a key the app is fully usable: requirements are proposed by keyword
matching and every such page says so. Keyword matching cannot understand "not
required" or "Java or Go", so it marks every item *unconfirmed* until you decide.
Written assessments (below) need a key; the multiple-choice ones do not.

### Live AI (optional)

Create a free Groq API key and set it in the shell that runs the app, without
echoing it or storing it in a file.

PowerShell:

    $key = Read-Host "Groq API key" -AsSecureString
    $env:GROQ_API_KEY = [System.Net.NetworkCredential]::new("", $key).Password
    Remove-Variable key

bash:

    read -rs GROQ_API_KEY && export GROQ_API_KEY

With a key, the text of each opportunity you describe, and any written answer you
submit, is sent to Groq. **Use fictional or non-confidential text only.** Profile
data is never sent to the model.

## The five core capabilities

| Capability | What you can do in StackRebase |
|---|---|
| Skill profile | Store a profile: headline, years of experience, weekly learning time, and skills with separate **concept** (understanding) and **practice** (doing) levels, plus the goal as an opportunity (a job, a client project, a target stack or an objective). |
| Gap analysis | Requirements are proposed from the pasted text, matched to the supplied skill graph (`skills.json`, 100 skills), then reviewed by you: add, remove, edit importance and levels, group alternatives ("Java or Go"), confirm. Gaps are listed per requirement with the reason. |
| Learning path | A deterministic, ordered path with prerequisites, reasons, activities and time estimates. |
| Progress check | Mark a learning step complete once its prerequisites are done (or undo it), see what comes next, and see **what changed** when anything changes: every recompilation shows a diff (added, removed, changed, kept) with before and after effort. |
| Agent feature | An LLM turns free text into proposed requirements, and reads short written answers against fixed rubrics. Code validates everything and decides; if the model fails, the app says so, keeps your text and falls back. |

### How the AI is kept in check

- The model **proposes; code validates and decides.** Extraction output is requested
  in a strict JSON schema and checked against it again locally (exact fields,
  types, a single JSON value), then must pass validation: known skills, valid
  levels, and a quote that really occurs in your text. An invented quote downgrades an item to
  "inferred".
- A written answer is judged only against fixed criteria. The model says which
  criteria an answer meets and quotes the passage; the program checks every
  quotation and derives the result with a fixed rule. The model never writes
  evidence or changes a path. Sentences that match known instruction patterns are
  set aside and cap a pass at inconclusive. That is a safety net, not a
  guarantee: a reworded instruction can slip past the patterns.
- **Failure handling:** timeouts, rate limits, provider errors, refusals and
  unusable answers fall back to keyword matching (extraction) or an *unscored*
  attempt that records nothing about your level (written answers). Your text is
  kept: an opportunity is saved before the call, and a written answer is stored
  with the attempt even when it could not be scored. At most one retry. The provider's
  error message is not shown or logged; only the HTTP status and a short error
  type are kept. A malformed reply is described in the app's own words (an outcome
  code and a field name), never by quoting a value from it, since the model can
  echo your text.
- The usage record holds token counts and outcomes, not keys or prompt text.

To see failure handling without a key, set `SKILLCOMPILER_LLM_FAULT=server` (or
`timeout`, `ratelimit`, `invalid`, `refusal`) and create an opportunity. The
simulation replaces the network, so nothing is sent.

## Evidence, and what each word means

StackRebase keeps these apart everywhere:

| Term | Meaning |
|---|---|
| **Claimed** | What the developer says. Never treated as proof. |
| **Completed learning** | A learning activity the developer marked finished. Not an assessment. |
| **Assessment-supported** | A passed check supports *that skill, aspect and level*, and nothing above it. It is not a professional certification. |
| **Related knowledge** | A listed transfer (for example Java to Go) can shorten learning, is capped at level 1, and is never support. |
| **Illustrative estimate** | Minutes come from one rough table per level. Ranges are a stated convention (75% to 150% of each learning estimate), not a statistical interval or a worst case. |
| **Synthetic data** | Everything in the simulator is invented. |

Evidence is append-only: a mistake is retracted and the original stays visible.
A pass, a failure, an inconclusive result and a completed activity each leave
their own record, and the rules for combining them are documented and tested.

## Assessments

A check offers curated assessments for exactly one skill, aspect and level.
There are 120 multiple-choice questions in 40 sets (SQL, PostgreSQL, Python,
Java, Go, Docker) scored by an answer key, and 9 written sets judged as described
above. They were written by the coding agent and technically reviewed by it; they
have **not** been validated by a domain expert, and the pages say so. A passed
check recompiles the path; a failed one adds learning.

## Extensions

- **Deadline plan and Deadline Unblocker.** Set a date. Capacity is whole days
  times one seventh of the weekly time, rounded down. The page shows the
  mandatory preparation as a range against that capacity (a prerequisite shared
  with desirable work counts as mandatory only up to the level required work
  needs), and says plainly
  whether the baseline fits, only the lower estimate fits, or even the lower
  estimate does not. When it does not fit, three hypothetical adjustments are
  computed, each alone and never combined: more weekly time, a later start, and
  making one requirement desirable (the real planner is run again, so shared
  prerequisites are handled). They are scenarios for the people who own the
  requirements, not advice to weaken a specification. Nothing is changed.
- **Client Bridgeability Simulator** (`/simulator`). One fictional project brief
  and four fictional developers go through the same engine, at a fixed fictional
  date, to compare preparation against the time before the start. One requirement
  is marked open to discussion and can be viewed as desirable; every developer is
  recomputed and shown before and after. It shows no scores, rankings or hiring
  recommendations, uses no real data, and is a hypothesis about a client
  conversation: it is not an integration with, or endorsed by, any platform.

## Reproduce the demonstration

- [docs/DEMO.md](docs/DEMO.md): the scenario, with exact inputs and the engine's
  results (asserted by tests).
- [docs/RUNBOOK.md](docs/RUNBOOK.md): a step-by-step script for a screen recording
  of about three minutes, including setup with fictional data.

## Settings

All are environment variables. The app does not read `.env` files;
[.env.example](.env.example) only lists the names.

| Variable | Default | Meaning |
|---|---|---|
| `GROQ_API_KEY` | none | Enables live AI |
| `SKILLCOMPILER_MODEL` | `openai/gpt-oss-120b` | Needs strict JSON schema support |
| `SKILLCOMPILER_LLM_MAX_CALLS` | `50` | Model requests allowed per run |
| `SKILLCOMPILER_LLM_FAULT` | none | `timeout`, `ratelimit`, `server`, `invalid` or `refusal` |
| `SKILLCOMPILER_ADDR` | `127.0.0.1:8080` | There is no login: keep it on loopback |
| `SKILLCOMPILER_ALLOWED_HOSTS` | none | Extra host names accepted in the address bar, comma separated. Other names get 403 (DNS rebinding) |
| `SKILLCOMPILER_ESTIMATE_RANGE` | `75,150` | Lower and upper planning estimate as percentages of each learning estimate (lower 1 to 100, upper 100 to 300) |
| `SKILLCOMPILER_DB` | `skillcompiler.db` | Database file |

## Architecture

| Path | Contents |
|---|---|
| `cmd/skillcompiler` | Configuration and startup |
| `internal/taxonomy` | The supplied skill graph plus a typed overlay (prerequisites, transfers, effort, activities) |
| `internal/learning` | The domain: requirements, evidence folding, assessment rules, gaps, planner, diff, deadline projection. Pure: no I/O and no clock |
| `internal/assess` | Probe bank, written rubrics, judging rules |
| `internal/simulate` | The fictional client scenario, run through the real engine |
| `internal/llm` | Groq client, schemas, fault injection |
| `internal/store` | SQLite with plain SQL and explicit schema migrations |
| `internal/app` | Use cases, fallback, view models |
| `internal/web` | Handlers, templates, one stylesheet, a few lines of optional script |

Design choices are in [docs/DESIGN.md](docs/DESIGN.md); the decision log is
[.worklog/README.md](.worklog/README.md). Pages are server-rendered; there is no
frontend framework and no external font, icon or script, so the app works
offline.

## Tests

    go test ./...

About 280 tests, with no credentials or network needed. CI (GitHub Actions) runs
`gofmt`, `go vet`, `golangci-lint`, the tests with the race detector on Linux, and
the tests on Windows. Two opt-in tests call the real model with invented text
(they need `GROQ_API_KEY` set):

    SKILLCOMPILER_LIVE_TEST=1 go test -run Live -v ./internal/llm

This runs a requirement extraction and the written-answer evaluation (15 invented
answers; add `SKILLCOMPILER_LIVE_EXTRA=1` for 3 more, Go code-review cases). They
are smoke tests on invented answers: they are not a measure of model accuracy or
of security. Results are in [docs/STATUS.md](docs/STATUS.md).

## Known limitations

- Estimates come from one rough table of minutes per level. They are planning
  aids, not predictions.
- The question bank is small (six skills) and has not been reviewed by a domain
  expert. Multiple-choice and short written answers are a weak sample of a skill.
- The protection against instructions hidden in written answers is a safety net,
  not a guarantee.
- Transfer and prerequisite relationships are few and are the authors' judgement.
- The simulator is one scenario and four invented people.
- No accounts and no multi-user support: it is a local, single-user tool. It has
  been checked in headless Chrome, driven by a script, but not by a person, with a screen reader
  or in other browsers, and no formal usability testing was done.
- An independent audit's findings that were not corrected, and more limits, are listed in [docs/STATUS.md](docs/STATUS.md).

## How it was built

Built with coding agents. Every commit was made through Claude Code and names
the model in its trailer: Claude Sonnet 5.5 built most of it, and Claude Opus 5.5
made the final review fixes, branding, interface refinement and the corrections after an independent audit. The owner reports
using Gemini for external product research and ChatGPT for orchestration,
checkpoint verification and product review, outside the repository. The decision
log is
[.worklog/README.md](.worklog/README.md); agent instructions and hooks are in
[CLAUDE.md](CLAUDE.md), [.claude/](.claude) and [.githooks/](.githooks). To enable
the commit checks in a clone:

    git config core.hooksPath .githooks

## Licence

Original code is under the [MIT licence](LICENSE). `skills.json` and
`docs/starter-kit/` come from the competition starter kit and are not covered by
it; see [NOTICE](NOTICE).
