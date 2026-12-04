# Status

Last updated: Fri 4 Dec 2026. Deadline: Wed 9 Dec 09:00 CET (target Tue 8 Dec).

## Where we are
Milestones M0 (foundation) and M1 (paste a goal, review requirements) are built.
**Next: M2**, once the owner approves it.

## M1 acceptance

| Criterion | State |
|---|---|
| Starts on a fresh database and serves a page | Checked with the built binary |
| 100 skills load from the unchanged skills.json; overlay validates | Tested |
| Requirements show skill, importance, origin and quote | Tested |
| Without a key: labelled fallback, importance unconfirmed | Tested |
| Negation, optional, "Java or Go"; user can correct and remove | Tested in code with fixtures; **live model reading untested** |
| A fault gives a visible, handled failure; text preserved | Tested, all five faults |
| Results survive a restart | Tested |
| `go test ./...` passes without credentials | Yes, locally |
| CI is green | **Not verified yet** |
| One genuine live call | **Blocked: `GROQ_API_KEY` was not set on the build machine** |

## Open items
- B4: set the key privately, then run the live test in the README. Check how the
  model reads the negation and alternative cases, and note the free-tier limits
  shown on the Groq account.
- Owner: run the app once, and confirm the CI result in the Actions tab.
- Fill in work log "Looking back" lines as experience accumulates.

## Known limitations
- No profiles, gaps, path, probes or deadline mode yet.
- No explicit "confirm requirements" step; unconfirmed items stay marked.
- Fallback levels are defaults, not read from the text.
- No login and no Host header check (DNS rebinding); loopback use only.
- No progress indicator while the model answers.
- Refusal detection is defensive: Groq's documentation shows no refusal field.
- The race detector runs only in CI (no C compiler locally).

## Next: M2
Profiles with claimed levels and weekly time; requirement confirmation; the
evidence model in [DESIGN.md](DESIGN.md) with its required tests; gaps. Log the
evidence model as a decision before or with its first commit.

## Before the repository becomes public
- Scan the full history for secrets, emails and local paths.
- Sanitise copies of the agent session logs and read them through before adding
  them. The raw logs contain an email address and local paths.
- Re-read the starter kit's submission requirements.

## Moving to the new laptop
On the old machine:
1. Commit and push. Check `git status -sb` shows nothing ahead.
2. Copy the raw agent session logs (the `.claude/projects` folder in your user
   profile) somewhere private, if the machine's policy allows. They are needed
   for the submission and must not be committed as they are.
3. `skillcompiler.db` is local and not in Git. It holds only test goals.

On the new machine:
1. Install Git, Go 1.27, VS Code with the Go extension, Claude Code and
   golangci-lint 2.15.0.
2. `git clone` the repository (sign in to the GitHub account that owns it).
3. Inside the clone, set the identity and checks:

       git config user.name "<public name>"
       git config user.email "<id>+<user>@users.noreply.github.com"
       git config core.autocrlf false
       git config core.hooksPath .githooks

4. `go test ./...`, then `go run ./cmd/skillcompiler`, following only the README.
   Note anything missing: this is the clean-machine test.
5. Set `GROQ_API_KEY` privately.
6. Tell the new agent session: "Read CLAUDE.md, docs/STATUS.md and
   docs/DESIGN.md. Do not start the next milestone without my approval."
