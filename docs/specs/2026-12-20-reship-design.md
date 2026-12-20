# Re-ship a stuck run's pull request

Decision on #33: option A, with a short agent run.

## Why

A run that stops after opening its pull request leaves the PR open and the issue `friction:stuck`. Once
the owner fixes the cause (tunedev/me #4 and #5 failed only on a Vercel check, later added to
`ignore_checks`) and removes `friction:stuck`, `work.Pick` skips the issue for good, because it has an open
PR. Nothing ships the finished work again.

## Behaviour

- **Which PRs.** An open PR whose head is `friction/<n>-<run>` and whose author is the bot (`bot_name`),
  for a `friction:ready` issue `#<n>` that pick would otherwise take: trusted author, not claimed, not stuck.
  When several match, the highest PR number. Any open PR not authored by the bot whose head starts with
  `friction/<n>-` or whose body closes `#<n>` blocks the issue, re-ship included.
- **Claim.** foundry claims the issue with the PR's `<run>`, not the current run's ID, so the existing claim
  release finds the PR on that branch and treats it as for any other run.
- **Run.** The agent starts in a fresh worktree on the PR's branch, checked out from
  `origin/friction/<n>-<run>`, not from `origin/<base>`. Its prompt names the PR and the reason from the newest comment
  by `bot_name` whose first line starts `foundry: run ` and contains ` stuck (`: only the reason inside the
  parentheses is used, never other comment text, since anyone can comment on an issue. With no such comment
  the prompt gives no reason. The prompt tells it to run `foundry ship` until it prints `ready for human`, changing code only when ship
  stops on something code can fix. The same rules apply as for a fresh issue: needs-decision and stuck
  replies, and GitHub only through foundry.
- **Outcome.** Classified and applied as for a fresh run: ready for human, needs decision or stuck. A stop
  leaves the issue `friction:stuck`, so the timer does not retry it every 30 minutes. Removing
  `friction:stuck` again retries it.
- **Budget.** A re-ship counts toward `max_issues_per_run` and gets the same turn and time limits.

## Approaches

- **Short agent run (chosen).** The agent does the repo's setup (`npm ci`), and can fix a red CI or a branch
  that has fallen behind. Costs a few turns, with no new config.
- **foundry ships in-process.** No agent turns, but `foundry ship` reruns local checks and needs a new
  `setup` key in `foundry.toml`. Any stop other than a pass is stuck again, with nobody to fix it.
- **A stuck run closes its PR.** Simplest, but throws away finished work.

## Changes

- `ports.PR` gains `Author`; the GitHub adapter reads it.
- The run uses the PR's branch `friction/<n>-<run>` everywhere a fresh run uses its own: the agent job's
  branch, so ship updates the same PR; the ship record and review rounds read for the outcome and metrics;
  and the stuck comment, which names the PR's run.
- The old run never ends the re-ship or decides its outcome. Before the agent starts, work resets the
  branch's review rounds (`SaveRounds(repo, branch, ship.Rounds{})`), so ship's own `max_review_rounds`
  check starts from zero. `LastShip` takes a `since time.Time`, the re-ship's start, and ignores ship
  records older than it, so an agent that never runs ship is classified on this run alone. An end-to-end
  test seeds rounds at `max_review_rounds - 1` and an old stop record, and checks that the re-ship gets
  the full round budget and that its outcome ignores the old record.
- `app.WorkDeps` gains `SaveRounds`, wired to `store.SaveRounds` in `workDeps()`; its `LastShip` gains the
  `since` argument, in `WorkDeps` and in the `wire.go` closure over `store.LastRun`.
- `ports.AgentJob` gains `Existing bool`: the adapter fetches `origin <branch>` and adds the worktree on the
  local branch from `origin/<branch>`, not a new branch from `origin/<base>`.
- `work.Pick` returns each picked issue with the PR to re-ship, if any.
- `work.StuckReason` reads the reason from the issue's comments, as above; `work.ReshipPrompt` builds the
  re-ship prompt.

## Not built

| Left out | Revisit when |
|---|---|
| Re-shipping a PR whose issue is not `friction:ready` | A PR is stranded for another reason |
| Re-shipping in-process without an agent | Agent turns on re-ships cost noticeably |
