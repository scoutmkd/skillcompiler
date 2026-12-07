# Demonstration runbook: a three-minute screen recording

For whoever records the video (it must be **three minutes or less, screen
recording only**). It shows all five core capabilities working, with a real call
to the language model, using only fictional data. Target length: about 2 minutes
45 seconds, to leave a margin.

Ground rules for the recording:

- **The AI step must be live.** Do not pre-compute or paste in proposals. The
  fictional profile is prepared in advance (typing it would waste time); the
  opportunity description is pasted and analysed on camera.
- The failure segment uses the built-in fault switch, which replaces the network
  call with a simulated provider outage. Say so; do not present it as a real
  outage.
- The simulator's date (2026-12-14) is fixed and fictional, and is labelled on
  the page. The developer workspace uses the real date, so set the deadline
  relative to today.
- Say "supports", "estimate", "hypothetical". Avoid "ready", "proves",
  "guaranteed", "best candidate".

## What was and was not rehearsed

The whole sequence below was rehearsed in headless Chrome on 6 Dec 2026 from the
seeded database, and the figures are what the engine produced. It was rehearsed
again on 7 Dec after the M8C corrections, from a newly seeded database: every
figure was unchanged, and the two labels described below are now on the pages.
It was rehearsed once more after the M8D corrections: unchanged again. Two things could
not be rehearsed without the owner's key: the live model call itself, and what
the live model proposes. The rehearsal used keyword matching for that one step
and then set the requirements to the target table in step 2, as you will do after
the live proposal. **Do at least two full dry runs with the key before recording.**
A test pins the Unblocker figures (`TestDemonstrationInTheWorkspace`).

## Setup (once, before recording)

You need Go 1.27+, the cloned repository, a free Groq key, Chrome (or any
browser), and two PowerShell windows. Work in the repository folder.

**1. Create the fictional profile.** In PowerShell window A, start the app on a
demo database. No key is needed for this step.

    $env:SKILLCOMPILER_DB = "demo.db"
    go run ./cmd/skillcompiler

In PowerShell window B, create the profile and its claims (it prints `True`):

    $base = "http://127.0.0.1:8080"
    function Post($path, $body) { Invoke-WebRequest -Uri "$base$path" -Method Post -Body $body -UseBasicParsing | Out-Null }
    Post "/profiles" @{ name = "Jordan Example"; headline = "Fictional Python developer moving to Go"; years = "7"; weekly_hours = "5"; experience = "Seven years of Python services. Invented for the demonstration." }
    foreach ($c in @(@("Python","3","3"), @("SQL","0","2"), @("Docker","0","1"))) { Post "/profiles/1/skills" @{ skill = $c[0]; concept = $c[1]; practice = $c[2] } }
    (Invoke-WebRequest -Uri "$base/profiles/1" -UseBasicParsing).Content -match "Jordan Example"

**2. Save the starting state.** Stop the app in window A with Ctrl+C, then copy
the database with its companion files (SQLite keeps recent writes in `-wal`; a
copy of only `demo.db` can silently lose the profile):

    foreach ($e in "", "-wal", "-shm") { if (Test-Path "demo.db$e") { Copy-Item "demo.db$e" "demo-start.db$e" -Force } }

**3. Restore before every take** (app stopped), for the live and the failure
copies:

    foreach ($n in "demo", "demo-fault") { Remove-Item "$n.db", "$n.db-wal", "$n.db-shm" -ErrorAction SilentlyContinue
      foreach ($e in "", "-wal", "-shm") { if (Test-Path "demo-start.db$e") { Copy-Item "demo-start.db$e" "$n.db$e" } } }

**4. Start the two instances**, each in its own window so settings do not leak.
Window A, live (enter the key when asked; it is not shown; do this off camera):

    $env:SKILLCOMPILER_DB = "demo.db"
    $key = Read-Host "Groq API key" -AsSecureString
    $env:GROQ_API_KEY = [System.Net.NetworkCredential]::new("", $key).Password
    Remove-Variable key
    go run ./cmd/skillcompiler

Window B, failure demonstration (no key; fault switch on; another port):

    $env:SKILLCOMPILER_DB = "demo-fault.db"
    $env:SKILLCOMPILER_ADDR = "127.0.0.1:8081"
    $env:SKILLCOMPILER_LLM_FAULT = "server"
    go run ./cmd/skillcompiler

**5. Prepare the browser.** One window, two tabs, 100% zoom (125% if the text is
small at your video size), bookmarks hidden, no personal tabs:
`http://127.0.0.1:8080/profiles/1` (live) and `http://127.0.0.1:8081/profiles/1`
(failure). The live tab's sidebar must show **Live AI: openai/gpt-oss-120b**; the
other must show **Fault injection: server**. Do not show the PowerShell windows.

**6. Put these on the clipboard or in a scratch note** (not on screen):

- The description to paste:

      Fictional order-tracking service for an invented freight company. The service is written in Go. Required skills and levels: Go, understanding at working level and practice at working level; SQL, practice at working level and no separate concept requirement; Docker, understanding at aware level and practice at working level, although a platform team could help with Docker at first. Nice to have: PostgreSQL at aware level. Python is not required.

- Title: `Order-tracking service`
- The deadline: today plus 21 days. `(Get-Date).AddDays(21).ToString("yyyy-MM-dd")`
  prints it; type the digits in the order your browser's date field shows
  (for example 27/12/2026).
- Quiz answers for "SQL scenarios: queries": question 1 option **a**, question 2
  option **c**, question 3 option **b** (the first, third and second options).

## Target requirements

After the live proposal, the confirmed list must be this. Rows that differ are
fixed with Edit, then Save (about 8 seconds each). The later figures depend on it.

| Skill | Importance | Concept | Practice |
|---|---|---|---|
| Golang | Required | working (2) | working (2) |
| SQL | Required | none (0) | working (2) |
| Docker | Required | aware (1) | working (2) |
| PostgreSQL | Nice to have | aware (1) | aware (1) |
| Python | Not required (removed on camera) | | |
| Git | Nice to have (added on camera) | aware (1) | aware (1) |

## The script

| # | Time | Screen and actions | What the engine shows | Say (about) | Capability |
|---|---|---|---|---|---|
| 0 | 0:00 | Live tab, Jordan Example's profile. | Stats: 7 yr, 5 h a week. Skills: Python claimed 3/3, SQL practice claimed 2, Docker practice claimed 1; nothing assessed. | "Meet a fictional developer. StackRebase keeps what they claim separate from what an assessment has supported." | Skill profile |
| 1 | 0:10 | Scroll to **New opportunity**. Paste the description, type the title, click **Find requirements**. | The page says it is reading the description (live call, a few seconds). Then "Live AI proposal", with source quotes under Edit. | "A project brief goes to a language model. It only proposes; code checks the schema, the skills and every quote." | Agent feature |
| 2 | 0:22 | Match the target table (fix rows if needed). **Edit** Python, **Remove** it. **Add a requirement**: Git, Nice to have, aware, aware. Click **Confirm these requirements**. | Counts bar: 3 required, 2 nice to have, 0 need your decision. Lands on Skill gaps. | "I stay in control: I remove what I don't need, add what it missed, and confirm." | Gap analysis (add/remove) |
| 3 | 0:52 | Skill gaps: scroll the first three cards. | SQL: "Self-reported, not assessed"; Docker practice "Partly known"; Go "Missing". No overall score. | "Each requirement has its own status and reason. No readiness score." | Gap analysis |
| 4 | 1:02 | **Go to the learning path**, then **Compile my learning path**. | 9 learning activities, 1 check, effort about 23 h 55 min. Next learning activity: Docker (Concept). A "Prove it or skip it" card: Check SQL (Practice). | "An ordered path with prerequisites and reasons. A check can show what she already claims." | Learning path |
| 5 | 1:12 | In the check card click **Take assessment**. Title "SQL scenarios: queries". Answer a, c, b. **Submit answers**. | "Passed, 3 of 3". Recompilation: about 24 h 15 min to about 23 h 55 min; "Removed SQL (Practice), about 20 min to no time needed". Path version 2. | "A passed check now supports the claimed level, and the path recompiled. The diff shows what changed and why." | Progress check (what happens when evidence changes) |
| 6 | 1:38 | **Open your learning path**. On the open step (Docker, Concept) click **Mark complete**. | Version 3: "+1 added Docker check, -1 removed Docker learning, =1 kept". Completed work: 1. Effort about 22 h 55 min. Next: Golang (Concept). | "Finishing learning is recorded, but it is not an assessment, so a check appears. What is next is always shown." | Progress check |
| 7 | 1:50 | Switch to the **failure tab**. Paste the same description, title, **Find requirements**. | "Fallback result, not AI". Note: "The live analysis failed: the model service is unavailable. These are keyword matches instead." Text kept; **Try live analysis** offered; every item unconfirmed. | "Here a provider outage is simulated. The text is kept, the app says what happened, and nothing pretends to be AI output." | Agent feature: failure |
| 8 | 2:04 | Back to the live tab. Sidebar **Deadline plan**. Enter today + 21 days, **Save**. Scroll to the three cards. | Available time 15 h (21 days at 5 h a week). Mandatory baseline 17 h 20 min, 2 h 20 min short; range 13 h 5 min to 25 h 50 min; "Estimated preparation exceeds available capacity", and a sentence that the lower estimate would still fit. Cards: **+1 h a week**; **+4 days**; **Docker as desirable: 17 h 20 min to 11 h (6 h 20 min less)**. | "The baseline is short, but the lower estimate fits, so this is a signal, not a verdict. Three hypothetical adjustments: more weekly time, a later start, or Docker as desirable, which the client called negotiable." The third card opens with "Neutral arithmetic, not a proposal" and then lists Golang first (17 h 20 min to 6 h 20 min): point past it to Docker. | Extension |
| 9 | 2:28 | Sidebar **Client Bridgeability Simulator**. Point at the banner and the date. Click **See it as desirable (hypothetical)** under Docker. | Synthetic data, simulated date 2026-12-14. Devon: "1 h 25 min short" becomes "7 h 35 min spare" (label "May fit": the upper estimate still does not fit). Others unchanged or improved. | "Four fictional developers, same engine, one negotiable requirement. No ranking, no scores. A scenario to discuss." | Extension |
| 10 | 2:42 | Stay on the page, or click **Reset to the original brief**. | | "Prove what you know. Build what's missing." | |

**Two effort figures, on purpose.** The path page's "Learning effort" counts
learning activities only (23 h 55 min) and says "learning only; checks add
20 min". The result page's before-and-after counts learning plus checks, so it
starts at 24 h 15 min, and says so under the figures: the extra 20 minutes are
the SQL check itself, which the pass removes.

Total about 2:45. If you run long, drop the Git addition (step 2), the reset
(step 10) and the second card in step 3. Do not cut the live call or the
failure segment.

## Recovery

- **The live call takes long.** It waits up to 45 seconds. Narrate; it is part of
  the demonstration. If you are short on time, trim later segments, not this one.
- **The live call fails.** Click **Try live analysis** once. If it fails again,
  stop the take: check the key and network, and if the message says rate limit,
  wait a minute. Restore the database (setup step 3), restart both windows and
  retake. Do not substitute the failure tab, or pre-made proposals, for the live
  step in the final video.
- **The model proposes different rows or levels.** Fix them with Edit and Save
  until the table above matches, and Remove any extra row. If you leave them, the
  figures from step 4 onwards will differ; narrate what the screen shows instead.
- **The model did not list Python.** Removal must still be shown: add Git first,
  Remove it, then add it again (or remove any other extra row the model added).
- **A different quiz opens.** Only the "SQL scenarios: queries" quiz (first
  question about departments and employees) uses answers a, c, b. Go back and
  open the SQL check.
- **A wrong click or a failed quiz.** Restore the database and retake; evidence
  is append-only, so it cannot be undone from the page.
- **The date field.** Type the digits in your browser's order. The result must
  read "21 day(s) remain".
- **Nothing happens on Save or Submit.** Look for a browser validation message
  (a required field is empty).

## After recording

- Check the video for: any key or secret (none should appear), terminals, personal
  tabs or bookmarks, file paths, other people's names. It must be screen
  recording only and at most three minutes.
- The demonstration database contains only invented data. Do not commit
  `demo*.db*` (they are ignored by `.gitignore`).
