# Demonstration scenario

A coherent, reproducible story for the final demonstration. Everything in it is
fictional. Every figure below comes from the engine and is asserted by a test
(`TestDemonstrationResults` in `internal/simulate`, `TestDemonstrationInTheWorkspace`
in `internal/app`); if the engine changes, those tests fail and this page must be
updated with them. No language model is needed for any step.

**Story.** Harbour Freight (invented) is starting an order-tracking service in Go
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
| Devon | Python claimed only | 5 | 25 h | 19 h 45 min / 26 h 25 min / 39 h 40 min | 1 h 25 min short | May fit (the lower estimate fits; baseline and upper do not) |

What the differences come from, all visible on the page:
- **Transfer.** Avery's Java knowledge lets Go concept learning start at level 1
  (Go: 10 h against 11 h for Blake). The page says it is a starting point, not
  proof. Python has no listed transfer to Go, and the page says nothing is credited.
- **Assessable claim.** Avery's SQL is claimed, not assessed: 20 minutes for a
  check remain. Blake's SQL passed a check: nothing remains.
- **Completed activity.** Blake's finished Docker exercise shortens Docker (7 h
  against 9 h for Devon) but is not an assessment, so it is labelled as such.
- **Passed check.** Casey's Docker check removes the Docker work entirely.

**Requirement sensitivity** (links on the brief table; hypothetical, nothing saved):

| If this mandatory requirement were desirable | Devon mandatory baseline | Devon label | Casey mandatory baseline | Casey label |
|---|---|---|---|---|
| Docker | 26 h 25 min to 17 h 25 min (margin 1 h 25 min short to 7 h 35 min spare) | May fit | unchanged (Docker already passed) | May fit |
| SQL | 26 h 25 min to 20 h | May fit | 16 h 25 min to 10 h | Fits estimated learning budget |
| Golang | 26 h 25 min to 15 h 25 min | Fits estimated learning budget | 16 h 25 min to 6 h 25 min | Fits estimated learning budget |

The page recomputes every developer with the real planner and shows before and
after. "Reset" returns to the original brief.

## Part 2: the developer workspace

Fictional developer Jordan Example: 7 years, Python 3/3 claimed, SQL practice 2
claimed, Docker practice 1 claimed, 5 hours a week. Goal text: "Fictional Harbour
Freight order-tracking service. Written in Golang, with SQL, Docker and PostgreSQL."
Decide Golang mandatory 2/2, SQL mandatory practice 2, Docker mandatory 1/2,
PostgreSQL nice 1/1, confirm, calculate the path, then set the preparation deadline.
Simulated date for the figures: 14 December 2026.

| Step | What to do | Result from the engine |
|---|---|---|
| 1 | Deadline 2027-01-04 (21 days, 900 min at 5 h a week) | Mandatory 830 / 1100 / 1640 min; baseline 200 min short; "May fit — estimation uncertainty remains" |
| 2 | Deadline Unblocker | More time: 390 min a week (+90) for the baseline, 570 (+270) for the upper estimate. Later start: 2027-01-09 or 2027-01-22. Docker desirable: 1100 to 680 min, fits baseline, not upper. Golang desirable: 1100 to 440. SQL desirable: only 20 min, still 180 over |
| 3 | Take the SQL practice 2 assessment (answer three right) | The SQL check closes; path version 2; mandatory baseline 1100 to 1080 |
| 4 | Complete the Docker concept step | Completed learning is not an assessment, but shortens the work; path version 3; baseline 1040, still 140 short |
| 5 | Move the deadline to 2027-01-18 (1500 min) | Baseline 460 spare, upper 50 short: still "May fit" |

Nothing in either part claims anyone is ready, ranks anyone, or shows that
learning effort predicts hiring outcomes. Browser acceptance of these pages is
still outstanding (see STATUS).
