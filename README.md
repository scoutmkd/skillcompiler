# SkillCompiler

Turn your existing experience into readiness for your next professional
opportunity.

State a goal (a job description, a client project, a target stack or a career
objective), review what it asks for, and correct it. Entry for the Proxify
"Go beyond your stack" agentic engineering hackathon.

**Stack:** Go · `net/http` · `html/template` · SQLite (`modernc.org/sqlite`, no
C compiler) · Groq `openai/gpt-oss-120b` (free tier, optional)

## State

Milestone 1 of the plan. See [docs/STATUS.md](docs/STATUS.md).

| Works now | Not built yet |
|---|---|
| Save a goal and extract its requirements | Skill profile |
| Review quote, origin, importance and levels | Gap analysis |
| Add, correct and remove requirements | Learning path |
| Labelled fallback without a key | Progress check (probes) |
| Visible, handled model failures | Deadline mode |

## Run it

Requires Go 1.27 or newer. No key, database server or C compiler is needed.

    go run ./cmd/skillcompiler

Open <http://127.0.0.1:8080>. Data is saved in `skillcompiler.db` in the current
folder; delete that file to start again. Stop with Ctrl+C.

Without a key the app uses keyword matching and says so on every page. It cannot
understand "not required" or "Java or Go", so it marks every item unconfirmed.

### Live analysis (optional)

Create a free Groq API key and set it in the shell that runs the app, in a way
that keeps it out of your shell history.

PowerShell:

    $env:GROQ_API_KEY = Read-Host "Groq API key"

bash:

    read -rs GROQ_API_KEY && export GROQ_API_KEY

With a key, the text of each goal is sent to Groq. Do not paste confidential or
client information.

### Settings

All are environment variables. The app does not read `.env` files;
[.env.example](.env.example) only lists the names.

| Variable | Default | Meaning |
|---|---|---|
| `GROQ_API_KEY` | none | Enables live analysis |
| `SKILLCOMPILER_MODEL` | `openai/gpt-oss-120b` | Needs strict JSON schema support |
| `SKILLCOMPILER_LLM_MAX_CALLS` | `50` | Model requests allowed per run |
| `SKILLCOMPILER_LLM_FAULT` | none | `timeout`, `ratelimit`, `server`, `invalid` or `refusal` |
| `SKILLCOMPILER_ADDR` | `127.0.0.1:8080` | There is no login: keep it on loopback |
| `SKILLCOMPILER_DB` | `skillcompiler.db` | Database file |

To see failure handling without a key, set `SKILLCOMPILER_LLM_FAULT=server` and
create a goal. The simulation replaces the network, so nothing is sent.

## How the model is kept in check

- The goal is saved before the model is called.
- The answer must match a strict schema and then pass validation in code: known
  skills, valid levels, and a quote that really occurs in your text.
- One deadline per action and at most one retry. Timeouts, rate limits, refusals
  and unusable answers fall back to keyword matching and say why.
- Goal text is treated as untrusted data. The model has no tools.
- The database keeps token counts and outcomes, never keys or prompts.

## Test

    go test ./...

No credentials or network are needed. CI also runs the race detector and lint.
One opt-in test calls the real model with invented text:

    SKILLCOMPILER_LIVE_TEST=1 go test -run Live -v ./internal/llm

(PowerShell: set `$env:SKILLCOMPILER_LIVE_TEST = "1"` first.)

## Layout

| Path | Contents |
|---|---|
| `cmd/skillcompiler` | Configuration and startup |
| `internal/taxonomy` | The supplied skill graph plus a typed overlay |
| `internal/learning` | Requirement rules, no I/O |
| `internal/llm` | Groq client, schema, fault injection |
| `internal/store` | SQLite |
| `internal/app` | Use cases and fallback |
| `internal/web` | Handlers, templates, CSS |

[docs/DESIGN.md](docs/DESIGN.md) describes the whole planned product.

## How it was built

Built with a coding agent. The decision log is in
[.worklog/README.md](.worklog/README.md), the agent instructions in
[CLAUDE.md](CLAUDE.md) and [.claude/](.claude). Contributors enable the checks
once per clone:

    git config core.hooksPath .githooks

## Licence

Original code is under the [MIT licence](LICENSE). `skills.json` and
`docs/starter-kit/` come from the competition starter kit and are not covered by
it; see [NOTICE](NOTICE).
