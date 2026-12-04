# SkillCompiler: instructions for coding agents

Go web app that turns a developer's goal into an evidence-driven learning path.
Competition entry: Go is the scored stack, so write idiomatic Go.

## Precedence
1. Competition rules: `docs/starter-kit/README.md`
2. The owner's instructions in the session
3. This file
4. `docs/DESIGN.md`
5. `docs/STATUS.md` (current state and next task; read it first)

## Commands
- Run: `go run ./cmd/skillcompiler`
- Check before committing: `gofmt -l .`, `go vet ./...`, `golangci-lint run`, `go test ./...`
- `go test -race` needs a C compiler; CI runs it on Linux.
- Enable hooks once per clone: `git config core.hooksPath .githooks`

## Code
- Small packages under `internal/`. Define interfaces where they are consumed.
- Domain logic (`internal/learning`) is pure: no I/O, no clock reads.
- Pass `context.Context` first; wrap errors with `%w`; never ignore them silently.
- Standard library first. A new dependency needs a work log reason.
- The model proposes; code validates, decides and records.
- Fixtures and fallback results must never be presented as live AI output.
- The owner is new to Go: explain unfamiliar idioms briefly when reporting.

## Git and work log
- Small commits on `main`. Never squash, rebase, amend pushed work or force-push.
- Log a decision in `.worklog/README.md` before or in the first commit that
  implements it. Two or more options, the choice, trade-offs, the agent's role.
- Never invent history, test results or owner feedback.
- End the message with trailers; `Decision: Dn` lines come last, one per decision:

      Co-Authored-By: <agent>
      Decision: D3

- Keep the work log under 200 lines.

## Security and privacy
- Never print, read back, log or commit the value of `GROQ_API_KEY` or any secret.
  Only check whether it is set.
- No client data, personal identifiers, emails (except noreply) or local paths.
- Provider error messages can contain account identifiers: do not log or show them.
- Free tier only. Never enable billing.
- Demo and test data is invented.
