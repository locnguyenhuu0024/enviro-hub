---
name: ccb-report
description: Export CCB local task and attempt stats by time window; no unobserved token/quota guesses.
disable-model-invocation: true
argument-hint: "[planning-root] [since YYYY-MM-DD] [until YYYY-MM-DD]"
---
# CCB task report
Use `python3 scripts/ccb/task_ledger.py report --project "<owning-worktree>" --since YYYY-MM-DD --until YYYY-MM-DD --format json` from the installed project. Dates use UTC; omit dates to include all history. For per-model CSV use `--format csv` and redirect to a user-approved output path outside the writer checkout. This is separate from canonical OptCodex telemetry. Show unique tasks vs attempts, Claude work runs, final audit status and observed durations. Do not claim executor result REVIEW_REQUIRED equals audited PASS or invent quota/token figures. A task spanning period boundaries can appear partially.

For the Sol pilot show planning attempts/ready proposals by model separately from implementation task IDs, executor attempts and independently audited outcomes; no implied quota or token figures.

New v0.6 report columns are per-*audited attempt* and include `audit_pass`, `audit_rework`, `audit_blocked`, `first_attempt_audit_pass` per requested executor model/effort. Unknown/partial-window attempts stay unknown; do not estimate quota or cost.

Resolve the owning worktree and verify canonical artifact paths before status/resume. The external ledger aggregates the registered Git worktree family by its primary checkout identity; use unique plan IDs, do not duplicate tasks or rewrite historical events. Do not store reports for a work item in main when another worktree owns it.
