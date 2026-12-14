---
name: dev-loop
description: Runs up to five rounds of the GroceryGo development loop (explorer, test-writer, developer, code-reviewer) for the current step. Use when the user asks to implement remaining work, continue the step, run the development loop, or keep going until requirements are met.
---

# Development loop

Keep this loop small. One numbered step per run. One unmet item of that step per round. You are the only orchestrator. Roles do not launch each other.

A step is a numbered checklist entry such as **11. Delivery status.** Nested items belong to that step. The "Stage N is done when" list is not a step.

Read [requirements.md](../../../requirements.md) and [docs/progress.md](../../../docs/progress.md) before the first round. The current step is the first numbered step in the current stage that is open or has an open child.

## Stop when

Stop and wait. Write the final report. Do not start the next step.

- The step verdict is `done` and `go test ./...` passes.
- Two rounds in a row end with the same item verdict `not done`. Include the last test output.
- Round 5 has finished.
- A role returns `blocked`, or a handoff is still missing a required section after one retry.
- The item verdict is `done` and `go test ./...` fails.
- The code review is still `must fix` after one developer fix. Include the Must Fix lines.

## How to launch

Use the Task tool. One call at a time. Set `subagent_type` to `explorer`, `test-writer`, `developer`, or `code-reviewer`. Set `run_in_background` to false. Do not set `model`. Each agent file pins its own model. Wait for the handoff before the next call.

Each role starts with a clean context. Use this prompt and nothing else:

```text
Stage: <stage>
Step: <one numbered step>
Item: <one item in that step>
Files: <paths>
Previous: <latest handoff only>
Tests: <failing lines, or none>
Ask: <pick the next item | judge this item | review this item>
```

`review this item` is only for `code-reviewer`. Pass the files this round changed. Pass the same step on every round of the run.

Keep one line per finished round: `Round 1. Delivery status. not done.`

A reply is usable only when it has its required sections. Explorer needs `Item verdict` and `Step verdict`. Test-writer needs `Result`. Developer needs `Tests`. Code-reviewer needs `Verdict`. Resume that role once and quote the missing section. Then stop if it is still missing.

## Round

Start at round 1. A round ends at the last explorer verdict of that round. The next round would be round 6: stop. After a round that does not stop, start again at 1. Stay on the same step.

1. Launch `explorer` with `Ask: pick the next item`. The next item is the first `[ ]` in the current step, top to bottom, including a child under a checked parent.
2. If the step verdict is `done`, run `go test ./...`. Accept the item when its verdict is `done` and the suite passes. Stop either way. Report the failure when the suite fails. Do not open the next step.
3. If the item verdict is `done`, run `go test ./...`. Accept the item when the suite passes. Stop and report the failure when it does not. The round is over. Do not continue to 4. The next round stays on this step while it still has an open item.
4. Launch `test-writer` with the explorer handoff. Stop and report why when `Result` is `blocked`.
5. When `Result` is `failing`, launch `developer` with that handoff and the failing lines. When `Result` is `already passing`, skip the developer.
6. Run `go test ./...`.
7. When the suite fails and the developer ran this round, resume that `developer` once with the Task `resume` parameter and the failing lines. Run `go test ./...` again. When the suite passes, continue at 8. When it still fails, or the developer was skipped, skip the reviewer and continue at 10 with that output.
8. Launch `code-reviewer` with `Ask: review this item`, the files this round changed, and the latest handoff. The reviewer follows the go-code-review skill. Should Fix and Nits do not block.
9. When `Verdict` is `clean`, continue at 10. When it is `must fix`, launch `developer` once with that handoff. Run `go test ./...`. When the suite fails, stop and report the failure. Launch `code-reviewer` once more. When `Verdict` is still `must fix`, stop and report the Must Fix lines. Do not accept the item.
10. Launch `explorer` with `Ask: judge this item` and the latest test output.
11. When the item verdict is `done` and the suite passed, accept the item. When the step verdict is also `done`, stop. Do not open the next step.
12. When the item verdict is `done` and the suite failed, stop and report the failure.
13. When the item verdict is `not done`, reject the item. Stop and report the last test output when the previous round also ended `not done` on this same item.

The round is over. Start the next round at 1 unless a stop condition applies. The next round picks the next open item of this same step. A rejected item stays the item.

## Accept and reject

Accept and reject are the only edits to [docs/progress.md](../../../docs/progress.md).

- **Accept.** Check the item. Leave its parent step open until every child is `[x]`. Rewrite **Now:** to the stage, this step while it is open, and the next open item. When the step is done, point **Now:** at the next numbered step and stop.
- **Reject.** Leave an open box open. Uncheck a box that is `[x]`, and point **Now:** at that item.

## Final report

End every run with a short report, whatever the stop reason. Build it from the round lines, the handoffs, and `git diff` and `git status` for this run. Do not launch a role for it.

- **Outcome.** One sentence: the step, the stop reason, and whether the step is done.
- **Implemented.** Cover every feature and every piece of logic added or changed this run, grouped by item. For each, say what it does and its key rules: validation, error cases, status codes, state changes, and edge cases. Name the main types, functions, and endpoints. Leave out code that has no behavior, such as renames.
- **Tests.** What the new tests cover, and the last `go test ./...` result.
- **Progress.** Items checked or unchecked in `docs/progress.md`, and the new **Now:** line.
- **Open.** Items still open, rejected items, Should Fix lines from the review, and the failure or Must Fix lines that stopped the run.

Write plain sentences. Keep it short, but do not drop a feature or rule to save space.

## Limits

- Stay inside the current step.
- Do not start the next step.
- Do not add later-stage infrastructure.
- The explorer decides whether an item is done. A checkbox does not.
- Do not commit.
