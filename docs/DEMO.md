# StackRebase: demonstration scenario

A coherent, reproducible story for the final demonstration. Everything in it is
fictional. Every figure below comes from the engine and is asserted by a test
(`TestDemonstrationResults` in `internal/simulate`, `TestDemonstrationInTheWorkspace`
in `internal/app`); if the engine changes, those tests fail and this page must be
updated with them. No language model is needed for any step here (the recording
script in [RUNBOOK.md](RUNBOOK.md) adds a live model step on top of this
scenario, and uses a different order of actions with figures from the same engine).

**Story.** An invented freight company is starting an order-tracking service in Go
on 18 January 2027. Developers are moving to Go from Java or Python. Go at working
level is mandatory, but Docker is a requirement a platform team could cover at
first, so it is open to discussion. A short window does not make anyone a
production Go expert: the brief asks for working level (2), and every figure is a
rough preparation estimate, not a judgement of the person.

## Part 1: the client simulator (`/simulator`)

Simulated date 14 December 2026 (fixed). Project start 18 January 2027: 35 days.

| Requirement | Level needed | Importance |
|---|---|---|
| Golang | concept 2, practice 2 | mandatory |
| SQL | practice 2 | mandatory |
| Docker | concept 1, practice 2 | mandatory (open to discussion) |
| PostgreSQL | concept 1, practice 1 | desirable |

There is no alternative group: Go and Java are not offered as equivalents, which
would contradict a Go project.

| Developer (fictional) | Evidence (synthetic) | Hours a week | Time before start | Mandatory work (lower / baseline / upper) | Against time (baseline) | Label |
|---|---|---|---|---|---|---|
| Avery | Java claimed; SQL claimed but not assessed; Docker claimed | 6 | 30 h | 13 h 5 min / 17 h 20 min / 25 h 50 min | 12 h 40 min spare | Fits estimated learning budget |
| Blake | Python claimed; SQL passed a check; Docker activity finished | 8 | 40 h | 13 h 30 min / 18 h / 27 h | 22 h spare | Fits estimated learning budget |
| Casey | Java claimed; Docker passed a check; a Go introduction finished | 4 | 20 h | 12 h 15 min / 16 h 25 min / 24 h 40 min | 3 h 35 min spare | May fit (the upper estimate is 4 h 40 min over) |
| Devon | Python claimed only | 5 | 25 h | 19 h 45 min / 26 h 25 min / 39 h 40 min | 1 h 25 min short | Estimated preparation exceeds available capacity |

"May fit" means the baseline fits and the upper estimate does not; when the
baseline does not fit, the label is "exceeds", even if the lower estimate would
(M7 review finding R2 aligned the code with this rule).

What the differences come from, all visible on the page:
- **Transfer.** Avery's Java knowledge lets Go concept learning start at level 1
  (Go: 10 h against 11 h for Blake). The page says it is a starting point, not
  proof. Python has no listed transfer to Go, and the page says nothing is credited.
- **Assessable claim.** Avery's SQL is claimed, not assessed: 20 minutes for a
  check remain. Blake's SQL passed a check: nothing remains.
- **Completed activity.** Blake's finished Docker exercise shortens Docker (7 h
  against 9 h for Devon) but is not an assessment, so it is labelled as such.
- **Passed check.** Casey's Docker check removes the Docker work entirely.

**Requirement sensitivity** (the "Requirement sensitivity" panel under the brief; hypothetical, nothing saved).
The story is Docker: the client's own note says a platform team could cover it at
first, so it is genuinely open to discussion.

| If Docker were desirable | Mandatory baseline | Against time (baseline) | Label |
|---|---|---|---|
| Devon | 26 h 25 min to 17 h 25 min | 1 h 25 min short to 7 h 35 min spare | exceeds to "May fit" |
| Casey | unchanged (Docker already passed a check) | 3 h 35 min spare | May fit |

The same arithmetic can be run for SQL and Golang, and the tests assert it
(Devon: 20 h and 15 h 25 min; Casey: 10 h and 6 h 25 min). Those are neutral
calculations, not proposals: removing Go from a Go project is not a reasonable
way to save preparation time, and the page does not suggest it.

The page recomputes every developer with the real planner and shows before and
after. "Reset" returns to the original brief.

## Part 2: the developer workspace

Fictional developer Jordan Example: 7 years, Python 3/3 claimed, SQL practice 2
claimed, Docker practice 1 claimed, 5 hours a week. Goal text: "Fictional
order-tracking service for an invented freight company. Written in Golang, with
SQL, Docker and PostgreSQL." Decide Golang mandatory 2/2, SQL mandatory practice 2, Docker mandatory 1/2,
PostgreSQL nice 1/1, confirm, calculate the path, then set the preparation deadline.

**Dates.** The workspace uses the computer's real date; nothing fixes or alters
the clock. The figures depend only on the number of days to the deadline, so
give deadlines relative to the day of the demo: "today + 21 days" and so on. The
test that guards these figures uses 14 December 2026 as "today"; on that day the
dates below in brackets apply.

| Step | What to do | Result from the engine |
|---|---|---|
| 1 | Deadline today + 21 days (2027-01-04): 900 min at 5 h a week | Mandatory 830 / 1100 / 1640 min; baseline 200 min short; "Estimated preparation exceeds available capacity" |
| 2 | Deadline Unblocker | More time: 390 min a week (+90) for the baseline, 570 (+270) for the upper estimate. Later start: today + 26 days (2027-01-09) or today + 39 days (2027-01-22). Docker desirable: 1100 to 680 min, fits the baseline, not the upper estimate. SQL desirable: only 20 min, still 180 over. (Golang desirable: 1100 to 440, shown as neutral arithmetic, not a proposal.) |
| 3 | Take the SQL practice 2 assessment (answer three right) | The SQL check closes; path version 2; mandatory baseline 1100 to 1080 |
| 4 | Complete the Docker concept step | Completed learning is not an assessment, but shortens the work; path version 3; baseline 1040, still 140 short |
| 5 | Move the deadline to today + 35 days (2027-01-18): 1500 min | Baseline 460 spare, upper 50 short: "May fit — estimation uncertainty remains" |

Nothing in either part claims anyone is ready, ranks anyone, or shows that
learning effort predicts hiring outcomes. Both parts were walked through in headless
Chrome by script (see STATUS, browser acceptance); a person still needs to do it once.
