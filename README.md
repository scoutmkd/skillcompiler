# StackRebase

**Prove what you know. Build what's missing.**

An evidence-driven stack readiness compiler connecting developer competencies
with real project requirements and deadline-aware preparation plans.

StackRebase is the public name. The code keeps its working name, SkillCompiler:
the Go module, packages, `SKILLCOMPILER_*` settings and the database file are
unchanged. No trademark clearance has been done for the name.

Say what you know, state a goal (a job description, a client project, a target
stack or a career objective), review and confirm what it asks for, and see how
your claimed and assessed knowledge compares. Entry for the Proxify "Go beyond
your stack" agentic engineering hackathon. You stay in control: the AI proposes,
you decide, and no hiring or ranking decision is made.

**Stack:** Go · `net/http` · `html/template` · SQLite (`modernc.org/sqlite`, no
C compiler) · Groq `openai/gpt-oss-120b` (free tier, optional)

## State

Milestones 1 to 7 are built and features are frozen: profiles and evidence,
requirement review, gaps, the learning path, keyed and AI-assisted assessments,
deadline planning with the Deadline Unblocker, and the Client Bridgeability
Simulator. See [docs/STATUS.md](docs/STATUS.md) for verification results and
known limitations, and [docs/DEMO.md](docs/DEMO.md) for a reproducible
demonstration.

| What it does | Where |
|---|---|
| Profiles: headline, experience, weekly time, claimed skills with separate concept and practice levels | Developer workspace |
| Append-only evidence: claimed, assessed and completed kept apart | Profile page |
| Goal text in, requirements proposed (AI or labelled keyword fallback), reviewed, corrected and confirmed by you | Requirements |
| Skill gaps with a reason per requirement, alternatives ("Java or Go"), related-knowledge credit | Skill gaps |
| Ordered learning path with prerequisites, reasons and estimates; completion and undo; a diff after every change | Learning path |
| Keyed and AI-assisted written checks that recompile the path | Checks |
| Deadline projection, an illustrative effort range and three hypothetical adjustments | Deadline |
| One fictional brief and four fictional developers through the same engine | Client Bridgeability Simulator |

## Run it

Requires Go 1.27 or newer. No key, database server or C compiler is needed.

    go run ./cmd/skillcompiler

Open <http://127.0.0.1:8080>, create a profile, add what you know, then add an
opportunity from the profile page. Review and confirm its requirements, look at
the skill gaps, then compile the learning path. The simulator is at
<http://127.0.0.1:8080/simulator> and uses only synthetic data. Data is saved in `skillcompiler.db` in the current
folder; delete that file to start again. Stop with Ctrl+C.

Without a key the app uses keyword matching and says so on every page. It cannot
understand "not required" or "Java or Go", so it marks every item unconfirmed.

### Live analysis (optional)

Create a free Groq API key and set it in the shell that runs the app, in a way
that keeps it out of your shell history.

PowerShell (the key is not shown while you type):

    $key = Read-Host "Groq API key" -AsSecureString
    $env:GROQ_API_KEY = [System.Net.NetworkCredential]::new("", $key).Password
    Remove-Variable key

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
| `SKILLCOMPILER_ALLOWED_HOSTS` | none | Extra host names accepted in the address bar, comma separated. Other names get 403 (DNS rebinding) |
| `SKILLCOMPILER_ESTIMATE_RANGE` | `75,150` | Lower and upper planning estimate as percentages of each learning estimate (lower 1 to 100, upper 100 to 300). An illustrative range, not a statistical one |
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
| `internal/learning` | Requirements, evidence, assessment rules, gaps, planner, deadline projection; no I/O |
| `internal/assess` | Probe bank, written rubrics, judging rules |
| `internal/simulate` | The fictional client scenario, run through the real engine |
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
