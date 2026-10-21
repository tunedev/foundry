# foundry autopilot — Design

> Governed by `../../../CLAUDE.md`. Refines [the foundry work design](2026-10-15-foundry-work-design.md);
> where they differ, this document wins. Covers roadmap items `foundry/feature-lane`,
> `foundry/parallel` and `foundry/grants` (`atlas/docs/plans/2026-10-17-roadmap.md`, stage 1).
> Agreed in conversation on 2026-10-20.

## Goal

`foundry work` works the human's roadmap items beside friction, on every opted-in repo at once,
and the human lifts a limit for one item with one label instead of a config change.

Success is the three checks in [Success](#success), in order.

## Decisions

| Decision | Choice | Rejected |
|---|---|---|
| Feature input | Issues labelled `work:ready`, opened by the repo owner, worked beside friction | A roadmap file foundry parses (a second source of truth beside the issues) |
| Ordering between items | `Needs: <component>/<item>[, ...]` lines; an item waits until every needed item's issue is closed | A dependency graph in config |
| One-way doors | A spec PR first; implementation after the human merges it. Two-way items ship as one PR with the plan in its body | Every item spec-first (ceremony on reversible work) |
| Concurrency | Up to `max_parallel` (default 10) repos at once, one agent per repo; the timer fires every 30 minutes | One global lock, repos in turn every 2 hours |
| Lifting a limit | The repo owner labels the issue or PR `grant:rounds+N` or `grant:turns+N`; honoured once, then removed | A `foundry grant` command (the human is on the phone, where GitHub labels already work) |
| Default `max_review_rounds` | 7 | 3 (friction #9: valid findings arrive over 8 rounds) |

## Delivery

Three pull requests, one item each, in this order, so each adds one unknown:

1. **`foundry/grants`**: the claim comment's `branch:` line and release reading it, the grant labels,
   resuming a stuck branch, the new round default.
2. **`foundry/feature-lane`**: lanes, `Item:`, `Needs:` and `Door:`, the spec phase and its path rule.
3. **`foundry/parallel`**: per-repo locks, `foundry work --all`, the 30-minute timer.

README and `skills/foundry-ship/SKILL.md` change in the same pull request as the behaviour they
describe.

## Lanes

A lane is a row, not a branch in the code: adding a lane (stage 7's `foundry/sources`) adds a row.

| Lane | Ready label | State labels | Trusted authors | Branch | Order |
|---|---|---|---|---|---|
| friction | `friction:ready` | `friction:in-progress`, `friction:stuck`, `friction:needs-decision` | bot, repo owner | `friction/<n>-<run>` | hits, then oldest |
| work | `work:ready` | `work:in-progress`, `work:stuck`, `work:needs-decision` | repo owner | `work/<n>-<run>`, spec phase `work/<n>-spec-<run>` | oldest |

Release, pick, claim, run and outcome are the existing steps, run per lane with that lane's labels.
A repo's run picks friction first, then work, up to `max_issues_per_run` in all.

The claim comment gains a second line naming the branch, `branch: <name>` (delivered with grants).
Release reads the branch from it, so a lane or phase never has to be re-derived; a claim without the
line names the friction branch, as today.

The repo owner is the first segment of the repo id, as today, and must be a user account: an
organisation never opens an issue or adds a label, so on an org-owned repo the work lane, needs and
grants would never match. Each repo run reads the owner's account type
(`gh api users/<owner> --jq .type`, classified and retried once like every forge call). An
organisation makes `foundry work` exit 2; under `--all` that repo is skipped and logged, and the
others run.

### Declaring an item

A `work:ready` issue body may carry these lines, each on its own line, case-sensitive key:

```
Item: atlas/search
Needs: atlas/consumers, nerve/postings-index
Door: one-way
```

- **`Item: <component>/<item>`** names the issue as a roadmap item. `<component>` is the repo's
  name under its owner and must match the repo the issue is in. Optional: an issue without it
  cannot be needed by another.
- **`Needs:`** may appear on several lines; the needs are their union.
- **`Door: one-way | two-way`**. Absent means one-way.

An item id is `[a-z0-9-]+/[a-z0-9-]+`. A malformed line, or an `Item:` whose component is not this
repo, sends the issue to `work:needs-decision` with a comment naming the line.

### Resolving a need

For need `c/i`, foundry looks in repo `<owner>/c`, where `<owner>` is the owner of the repo being
worked, and asks the forge for issues in any state whose body mentions `Item: c/i`
(`gh issue list -R <owner>/c --state all --search '"Item: c/i" in:body' --json number,state,stateReason,author,body`).
The search only narrows; the core parses each body and keeps issues whose `Item:` line is exactly
`c/i` and whose author is the repo owner, so nobody else can satisfy or block a need.

| Matching issues | Result |
|---|---|
| one, closed as completed | met |
| one, open | waiting: the item is skipped this run, silently |
| none, more than one, or one closed as not planned | unresolvable: `work:needs-decision` with a comment naming the need |

Needs are resolved once per run and cached for it. A cycle is two items that wait forever; it is
not detected. The bot token must be able to read every component repo; one it cannot read resolves
as none.

### Door and phase

The phase is read from the forge each time the item is picked, never stored:

| Door | Merged PR on `work/<n>-spec-*` | Phase | Agent delivers | Links |
|---|---|---|---|---|
| two-way | — | implement | one PR; the plan under the recap's `What and why` | `Closes #<n>` |
| one-way | no | spec | `docs/specs/<date>-<item>-design.md` only (`<item>` is `issue-<n>` without an `Item:` line), in the repo's spec voice | `Refs #<n>` |
| one-way | yes | implement | the change the merged spec describes | `Closes #<n>` |

Release learns a spec merged: when the claim's branch is a spec branch and its PR is `MERGED`, the
claim is released with a comment linking the PR, and the issue keeps `work:ready`, so the next pick
starts the implement phase. ship enforces the spec phase before it pushes: on a branch named
`<prefix>/<n>-spec-<run>`, a diff against base touching any path outside `docs/specs/` stops at
preflight with the paths named. A spec PR closed unmerged goes to `work:needs-decision`, as a rejected
friction PR does. The implement prompt names the merged spec PR and its files under `docs/specs/`,
read from the forge, because the agent has no `gh`.

## Parallel runs

```
foundry work           # the repo checked out in the current directory
foundry work --all     # every checkout under ~/.foundry/checkouts, up to max_parallel at once
```

- **Repo lock.** Each repo run takes an exclusive, non-blocking `flock` on
  `~/.foundry/locks/<owner>/<name>.lock`. Held means another run has the repo: skip it and log.
  The global `work.lock` goes. The kernel still releases a dead holder's lock.
- **Cap.** `--all` fans out over the checkouts with at most `max_parallel` repo runs at a time; each
  repo run works its issues one at a time, as today. Claims keep two runs off one issue; the repo
  lock keeps two runs off one checkout.
- **Timer.** `OnCalendar=*:00/30`. The service runs `foundry work --all`; systemd starts no second
  instance while one is active, so a long run delays the next tick rather than overlapping it.
- **Per-repo state.** The agent home becomes `~/.foundry/agent/<owner>/<name>`, so concurrent Claude
  Code sessions never share a `.claude.json`. Rounds, friction answers and run records are already
  keyed by repo and branch; `runs.jsonl` and the log are appended one line per write.
- **Summary.** One Discord message per repo run, as today. `--all` exits 1 if any repo run stopped.

## Grants

The repo owner adds a label to the item's issue, or to the PR on its current claim's branch:

| Label | Effect on the item's branch, from the next attempt on |
|---|---|
| `grant:rounds+N` | that branch's review limit becomes `max_review_rounds + N` |
| `grant:turns+N` | `claude -p --max-turns` becomes `max_turns + N` |

`N` is 1 to 99. Several grant labels add up.

- **Who.** For each grant label, foundry reads the issue's events, every page
  (`gh api --paginate repos/<repo>/issues/<n>/events`; a PR is an issue there), and takes the newest
  `labeled` event for that label across all pages. The grant is honoured only when its actor is the repo owner;
  otherwise the label is removed with a comment saying so.
- **Re-queue.** At release, an item labelled `<lane>:stuck` with an honoured grant loses `stuck`
  and is picked again.
- **Resume.** A granted pick of a stuck item continues the current claim's branch: the runner adds
  the worktree on that existing local branch, and the new claim comment names it. The runner keeps
  local branches when it removes a worktree, so a stuck branch survives to be resumed. A pick
  without a stuck branch starts a fresh branch as today, with the grant applied to it.
- **Consumed.** Before the agent starts, for each honoured grant work comments
  `foundry: grant rounds+N used by run <run> on <branch> (event <id>)`, then adds it to the branch's
  rounds record (`granted_rounds`, `granted_turns`), then removes the label. The comment always goes
  on the item's issue, whether the label sat on the issue or on the PR, and dedupe always reads the
  issue's comments. A grant whose event id already appears there is not honoured, on any branch, and
  its label is removed quietly, so a crash never applies one twice. A crash after the comment loses
  that grant; once its label is gone, the owner adds it again, which is a new event. The comments are
  the grant log.
- **Applied.** The record is keyed by branch, so a grant lasts for that branch, not just one
  attempt, and never passes through the agent's environment. ship stops when
  `count >= max_review_rounds + granted_rounds`, and its round write reads the record and keeps the
  grant fields. work runs the agent with `AgentJob.MaxTurns = max_turns + granted_turns`.
- **Interactive.** ship's `review did not converge` stop names both ways to allow more: the owner's
  grant label for a `foundry work` branch, and `FOUNDRY_MAX_REVIEW_ROUNDS` for any other.
  `skills/foundry-ship/SKILL.md` says the same.

With a default of 7 rounds and grants for the rest, this closes friction #9.

## Configuration

Additions, with the existing precedence and startup validation:

| Key | Default | Notes |
|---|---|---|
| `max_parallel` | 10 | at least 1; read by `--all` |
| `max_review_rounds` | 7 | was 3 |

Labels, lane rows and the `Item:`, `Needs:`, `Door:` keys are contracts, not config.

## Telemetry

- `--all` starts the trace: `foundry.work.all` with one `foundry.work` child per repo run. A single
  `foundry work` starts its own trace, as today.
- `foundry.issue` gains `lane`, `phase` and `grant.rounds`, `grant.turns`.
- `foundry_issue_outcomes_total` gains a `lane` label. New: `foundry_grants_used_total{repo,kind}`.

## Testing

End to end, as before: real git against a local origin, fake `gh`, `vouch` and `claude`.

| Test | Proves |
|---|---|
| `work:ready` two-way item | one PR with `Closes #n`, the plan under `What and why` |
| One-way item | spec PR on `work/<n>-spec-*` with `Refs #n`, nothing outside `docs/specs/` |
| Spec PR merged | released, picked again, implement prompt names the spec, `Closes #n` |
| Spec PR closed unmerged | `work:needs-decision`, PR linked |
| Spec-phase branch changes a file outside `docs/specs/` | ship stops at preflight naming it; no push |
| `work:ready` opened by the bot | never picked |
| Need open, in another repo | skipped, no writes |
| Need closed as completed | picked |
| Need with no issue, two issues, not planned, or only a non-owner's issue | `work:needs-decision`, need named |
| `Item:` naming another repo | `work:needs-decision`, line named |
| Friction and work both ready | friction first, `max_issues_per_run` counted across both |
| `--all` over three repos, `max_parallel` 2 | at most two runs at once; all three run |
| `foundry work` in a repo `--all` is running | skips that repo, no writes |
| Repo lock left by a killed run | next run takes it |
| Concurrent repo runs | separate agent homes; every `runs.jsonl` line parses |
| Stuck on rounds, owner adds `grant:rounds+3` | re-queued, resumes the same branch, ship allows 3 more rounds, label removed, grant comment posted |
| Owner adds `grant:turns+50` on the PR | `--max-turns` raised by 50 for the next attempt |
| Grant label added by someone else | not honoured, label removed, comment says why |
| Grant used | a later stuck run is not re-queued |
| Crash after the grant comment, before the label is removed, on a resumed and on a fresh branch, label on the issue or on the PR | next run honours nothing and removes the label; limit raised at most once |
| ship records a round after a grant | `granted_rounds` kept |
| One-way item without `Item:` | spec file named `issue-<n>` |
| Grant label's event is past the first page of events | actor still found and checked |
| Repo owned by an organisation | `foundry work` exits 2; `--all` skips it and runs the rest |

Unit tests for the pure rules: parsing `Item:`, `Needs:`, `Door:`; need resolution; phase; grant
labels and their sum; lane ordering.

## Success

1. **Grants:** a sandbox item stuck at the round limit resumes and reaches `ready for human` after
   the owner adds `grant:rounds+2`.
2. **Feature lane:** a one-way sandbox item yields a spec PR; after the human merges it, the next
   run opens the implementation PR. A two-way item that needs it waits until it closes.
3. **Parallel:** one 30-minute tick works `foundry-sandbox` and `atlas` at once, each to its own
   outcome and summary.

## Not built

| Item | Revisit when |
|---|---|
| A cross-process cap on `max_parallel` (two `--all` runs can exceed it, never one per repo) | Manual `--all` runs overlap the timer in practice |
| Refilling a slot as soon as a repo run ends | Ticks are regularly delayed by one long repo run |
| Pruning kept local branches | The dedicated clones' branch counts get in the way |
| Cycle detection in `Needs:` | An item waits on a cycle |
| A `grant` command | The human wants grants from somewhere labels do not reach |
| Components outside the repo owner's account | A component repo lives elsewhere |
| Org-owned repos, with a configured owner login | A repo moves to an organisation |

## Decisions for the reviewer

1. Items declare their id with an `Item: <component>/<item>` body line, not a title prefix; titles stay
   free text, and all three keys parse the same way.
2. Needs resolve with `gh issue list --search` as a narrowing step and the core parser as the judge;
   only owner-authored issues count, and only `closed as completed` meets a need.
3. An unresolvable need (none, several, not planned) goes to `work:needs-decision`; an open need is
   skipped silently.
4. `Door:` absent means one-way.
5. The spec phase is derived from a merged PR on `work/<n>-spec-*`, never stored in a label.
6. The two-way plan goes under the recap's `What and why`, so ship's recap contract is unchanged.
7. The feature lane gets its own `work:*` state labels; lanes are rows sharing one code path.
8. Friction is picked before work within a repo; `max_issues_per_run` covers both.
9. The claim comment's second line names the branch; it ships with grants, which need it first.
10. Parallelism is one `foundry work --all` process fanning out under `max_parallel`, with per-repo
    `flock`s; no cross-process slot locks.
11. The agent home is per repo, so concurrent Claude Code sessions never share state.
12. Grants re-queue stuck items and resume the stuck branch; the runner keeps local branches for it.
13. Grants are stored on the branch's rounds record and last for that branch; the bot's grant
    comment, carrying the label event id, is the consumed marker, so a crash can lose a grant but
    never doubles one.
14. A grant label from anyone but the repo owner is removed with a comment.
15. Default `max_review_rounds` rises to 7; with grants this closes friction #9.
16. ship enforces the spec phase's `docs/specs/`-only rule by branch name, before push.
17. The repo owner must be a user account; an org-owned repo is refused, and skipped under `--all`.
18. A one-way item without `Item:` names its spec `issue-<n>` rather than being refused.
