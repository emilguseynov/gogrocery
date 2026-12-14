---
name: dev-loop
description: Runs up to five rounds of the GroceryGo development loop (explorer, test-writer, developer) for the current stage. Use when the user asks to implement remaining work, continue the stage, run the development loop, or keep going until requirements are met.
---

# Development loop

Keep this loop small. One unmet requirement per round. You are the only orchestrator. Roles do not launch each other.

Read [requirements.md](../../../requirements.md) and [docs/progress.md](../../../docs/progress.md) before the first round.

## Stop when

Stop and wait. Report what is still open.

- The stage verdict is `done` and `go test ./...` passes.
- Two rounds in a row end with the same item verdict `not done`. Include the last test output.
- Round 5 has finished.
- A role returns `blocked`, or a handoff is still missing a required section after one retry.
- The item verdict is `done` and `go test ./...` fails.

## How to launch

Use the Task tool. One call at a time. Set `subagent_type` to `explorer`, `test-writer`, or `developer`. Set `run_in_background` to false. Wait for the handoff before the next call.

Each role starts with a clean context. Use this prompt and nothing else:

```text
Stage: <stage>
Item: <one item>
Files: <paths>
Previous: <latest handoff only>
Tests: <failing lines, or none>
Ask: <pick the next item | judge this item>
```

Keep one line per finished round: `Round 1. Name search. not done.`

A reply is usable only when it has its required sections. Explorer needs `Item verdict` and `Stage verdict`. Test-writer needs `Result`. Developer needs `Tests`. Resume that role once and quote the missing section. Then stop if it is still missing.

## Round

Start at round 1. A round ends at the last explorer verdict of that round. The next round would be round 6: stop. After a round that does not stop, start again at step 1.

1. Launch `explorer` with `Ask: pick the next item`. The next item is the first `[ ]` in the current stage, top to bottom, including a child under a checked parent.
2. If the stage verdict is `done`, run `go test ./...` and stop. Report the failure when the suite fails.
3. If the item verdict is `done`, run `go test ./...`. Accept the item when the suite passes. Stop and report the failure when it does not. The round is over. Do not continue to step 4.
4. Launch `test-writer` with the explorer handoff. Stop and report why when `Result` is `blocked`.
5. When `Result` is `failing`, launch `developer` with that handoff and the failing lines. When `Result` is `already passing`, skip the developer.
6. Run `go test ./...`.
7. Launch `explorer` with `Ask: judge this item` and the test output from step 6.
8. When the item verdict is `done` and the suite passed, accept the item.
9. When the item verdict is `done` and the suite failed, stop and report the failure.
10. When the item verdict is `not done`, reject the item. Stop and report the last test output when the previous round also ended `not done` on this same item.

The round is over. Start the next round at step 1 unless a stop condition applies. Step 1 picks the next open item, which stays this item when it was rejected.

## Accept and reject

Accept and reject are the only edits to [docs/progress.md](../../../docs/progress.md).

- **Accept.** Check the item. Leave its parent open until every child is `[x]`. Rewrite **Now:** to the stage and the next open item.
- **Reject.** Leave an open box open. Uncheck a box that is `[x]`, and point **Now:** at that item.

## Limits

- Stay inside the current stage.
- Do not add later-stage infrastructure.
- The explorer decides whether an item is done. A checkbox does not.
- Do not commit.
