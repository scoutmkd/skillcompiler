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

## Anything else

Nothing yet.
