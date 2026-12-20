# foundry decide — Design

> Governed by `../../../CLAUDE.md`. Refines [the autopilot design](2026-10-20-autopilot-design.md):
> adds a lane, and lands the lane rows that design describes. Covers the decisions record
> (`atlas/decisions` in `atlas/docs/plans/2026-10-17-roadmap.md`, stage 1) on foundry's side.
> Agreed in conversation on 2026-12-20.

## Goal

An issue waiting on a human decision does not sit idle. On the work timer an agent briefs it: checks
whether the repo already decided it, lays out the options with their implications and tradeoffs, and
recommends one, as a decision record in a pull request. The human decides by merging, and the issue
returns to its lane's ready label so the work continues. A daily Discord message lists every open
decision until it is made.

Success is the three checks in [Success](#success), in order.

## Decisions

| Decision | Choice | Rejected |
|---|---|---|
| How the human decides | Merge a PR adding `docs/decisions/NNNN-<slug>.md`; merging accepts its recommendation | A `decide:<n>` label on the issue, foundry writing the record (the record lands unreviewed) |
| Choosing another option | Close the PR with a comment naming the choice; the next run writes a new record from that comment | Revising the open PR from review comments (needs review-thread handling, slice S2) |
| Already decided | Still a PR, citing the spec or record that settled it | Relabelling without a PR (an agent's misreading would go unreviewed) |
| Where it runs | A `decide` lane in `foundry work`, the same claim, release and outcome steps | A separate command and timer (a second copy of the work loop) |
| Record status | None in the file: a merged record is a decision, an open PR is a proposal | A `Status:` line (stale the moment the PR merges) |
| Numbering | foundry passes the agent the next free number | The agent picking it (it cannot see other open decision PRs) |
| Nudge | `foundry nudge`, daily, one Discord message listing open decisions, oldest first | A message per decision (noise); nudging from every work run (every 30 minutes) |

## Delivery

Two pull requests, one unknown each:

1. **Lanes and the decide lane.** The lane rows the autopilot design describes, with `friction` and
   `decide` as the first two rows; the decide prompt, the `docs/decisions/`-only rule, release on
   merge and on close, and the work prompt reading `docs/decisions/`.
2. **Nudge.** `foundry nudge`, `foundry-nudge.timer`, and the digest message.

The autopilot design's `work` lane becomes a third row when the feature lane lands. README and
`skills/foundry-ship/SKILL.md` change in the same pull request as the behaviour they describe.

## The decide lane

| Lane | Ready labels | State labels | Trusted authors | Branch | Order |
|---|---|---|---|---|---|
| decide | `friction:needs-decision`, `work:needs-decision` | `decision:in-progress`, `decision:proposed`, `decision:stuck` | bot, repo owner | `decision/<n>-<run>` | oldest |

A repo's run picks friction first, then work, then decide, up to `max_issues_per_run` in all. An issue
is picked when it carries exactly one ready label and no decide state label; that label names the
lane it returns to. An issue carrying both goes to `decision:stuck` with a comment saying so.

### Briefing

The agent gets the issue, the next free decision number, and the repo owner's comments made since
the last brief, on the issue and on any closed decision PR for it. It must:

1. Read `docs/decisions/`, `docs/specs/` and `docs/plans/` for anything that already settles the
   question.
2. Write `docs/decisions/NNNN-<slug>.md` and nothing else, then ship it.

The record:

```
# NNNN. <the question, as a decision>

Issue: <owner>/<repo>#<n>
Outcome: proceed | close
Supersedes: NNNN            (only when this record replaces one)

## Context
## Options
### 1. <option>
Implications, tradeoffs.
### 2. <option>
## Decision
The recommended option and why. When already decided: which document settled it, quoted.
## Revisit if
```

`Outcome` says what merging does to the issue: `proceed` returns it to its lane's ready label,
`close` closes it as not planned (the decision is no). When the issue went to needs-decision because
a change would contradict a record, the agent either supersedes that record (`Supersedes:`, and the
new record's decision is the one agents follow) or recommends `close`; citing the same record
unchanged with `proceed` would loop, and ship refuses it: when the issue's needs-decision
comment carries a `Record: NNNN` line, a `proceed` record must carry `Supersedes: NNNN`. Every path that moves an existing issue
to a needs-decision label (for example the agent's needs-decision outcome, a rejected PR, an
unresolvable need) goes through one helper that applies the label and posts a comment ending with the
marker `<!-- foundry:needs-decision -->`, so no later lane can leave the marker out. An issue filed
already labelled, as `foundry friction file --kind needs-decision` does, has no such comment. The
needs-decision comment is the newest bot comment carrying the marker; other comments, the owner's
included, are never read for `Record:`. No such comment, or one without that line, constrains nothing.

The PR carries the recap headings plus `## Recommendation`, whose first line is the one-line
recommendation the nudge shows. Its Links section says `Refs #<n>`.

ship enforces the lane on a branch named `decision/<n>-<run>`: a diff against base touching any path
outside `docs/decisions/`, more than one new file, or a number already used on base or on another
remote `decision/*` branch stops at preflight with the cause named; a record without a valid `Outcome:` line stops at preflight; a body
without `## Recommendation` stops at push-pr. The rules live in `internal/core`; the skill names the
new stops. Preflight reads the issue's comments and the remote branches through the forge with the
configured timeout and `run.Classify`; a failed read stops the run as transient, never passes the rule.

The next free number is one more than the highest `NNNN` among `docs/decisions/` on base and on
every remote `decision/*` branch, with or without a PR, starting at `0001`.

### Outcomes

| Event | Issue after | Comment |
|---|---|---|
| PR ready for human | `decision:proposed` | links the PR |
| Agent stuck | `decision:stuck` | the reason, as today |
| PR merged, `Outcome: proceed` | loses its needs-decision label and `decision:*`, gains the lane's ready label (`friction:ready` or `work:ready`) | links the merged record |
| PR merged, `Outcome: close` | closed as not planned | links the merged record |
| PR closed with an owner comment after its last commit | loses `decision:proposed`; picked again | links the closed PR |
| PR closed with no owner comment | `decision:stuck` | says to comment on the closed PR or the issue to brief again |

Release reads the PR's state from the forge on each run, as the spec phase does; nothing is stored.
A `decision:stuck` issue loses the label and is picked again when the owner comments after the stuck
comment, on the issue or on its closed decision PR; the brief carries that comment.

### Agents read decisions

Every lane's prompt gains these lines: read `docs/decisions/` before changing anything, and stay
inside what it decides; records `<list>` are superseded and no longer apply; a change that would
contradict a record ends as needs-decision with a line `Record: NNNN`. foundry computes the superseded
list from the `Supersedes:` lines on base, and copies the agent's `Record: NNNN` line into the
needs-decision comment it posts.

## foundry nudge

```
foundry nudge --all     # every checkout under ~/.foundry/checkouts
```

Lists, per repo, open PRs on `decision/*` branches and issues carrying a needs-decision label with no
such PR. Sends one Discord message for all repos, oldest first:

```
3 decisions waiting
- foundry#25 (4d): Raise max_review_rounds to 7 and add grants. Recommend: option 1, already decided in 2026-10-20-autopilot-design.
- me#7 (1d): Host the CV as a PDF or a page. Recommend: page.
- atlas#40 (1d): no brief yet (decision:stuck)
```

Nothing waiting sends nothing. The timer runs daily at 09:00 local. The digest is a second method on
the `Notifier` port, `Digest(ctx, []Waiting)`, which the Discord adapter implements; a run summary is
unchanged.

## Configuration

No new keys. The nudge time lives in the timer unit. Labels, the lane row and the record's headings
are contracts, not config.

## Telemetry

- `foundry.issue` gains `lane=decide`; `foundry_issue_outcomes_total{lane="decide"}`.
- `foundry.nudge` span with `waiting`; `foundry_decisions_waiting{repo}` gauge set by each nudge.

## Testing

End to end, as before: real git against a local origin, fake `gh`, `vouch` and `claude`.

| Test | Proves |
|---|---|
| `friction:needs-decision` issue | decision PR with one file under `docs/decisions/`, `Refs #n`, issue `decision:proposed` |
| Decision PR merged | issue loses needs-decision, gains `friction:ready`, comment links the record |
| Same for `work:needs-decision` | gains `work:ready` |
| PR closed with an owner comment | picked again; prompt carries the comment; new PR |
| PR closed with only a bot comment, or none | `decision:stuck` |
| Owner comments on a `decision:stuck` issue | picked again; prompt carries the comment |
| Owner comments "option 2" on the closed PR of a `decision:stuck` issue | picked again; prompt carries the comment |
| Merged record with `Outcome: close` | issue closed as not planned |
| Issue's needs-decision comment has `Record: 0003`; record says `proceed` without `Supersedes: 0003` | ship stops at preflight |
| Needs-decision comment with no `Record:` line; record says `proceed` | shipped |
| Owner comment containing `Record: 0003` after foundry's needs-decision comment without one | guard unchanged; shipped |
| Earlier round's comment has `Record: 0003`; a later work PR is closed without merging; record says `proceed` without `Supersedes:` | shipped (the rejection comment is the newest marked one) |
| Issue with both `friction:needs-decision` and `work:needs-decision` | `decision:stuck`, comment says why |
| Work agent ends needs-decision with `Record: 0003` | foundry's comment carries `Record: 0003` |
| After 0006 with `Supersedes: 0003` merges | every lane's prompt lists 0003 as superseded |
| `0004` already on another remote `decision/*` branch | ship stops at preflight |
| Forge read fails during the decision preflight | stop as transient; no push |
| Same, record supersedes 0003 with `proceed` | shipped; on merge the issue is ready |
| Record without `Outcome:`, or two new files, or reusing `0002` from base | ship stops at preflight |
| A remote `decision/*` branch without a PR holds `0004` | prompt names `0005` |
| Decision branch touches a file outside `docs/decisions/` | ship stops at preflight naming it; no push |
| Decision PR body without `## Recommendation` | ship stops at push-pr |
| `0002` on base, `0003` on an open decision PR | prompt names `0004` |
| Friction, work and decide all ready, cap 2 | friction and work picked, decide waits |
| needs-decision issue opened by someone else | never picked |
| Nudge with two open decision PRs and one stuck issue | one message, three lines, oldest first |
| Nudge with nothing waiting | no message |

Unit tests for the pure rules: lane order, next number, release table, digest order.

## Success

1. **Brief:** foundry#9 gets a decision PR citing the autopilot design; merging it sends #9 to
   `friction:ready`.
2. **Choose otherwise:** closing a sandbox decision PR with "option 2" yields a new PR recommending
   option 2.
3. **Nudge:** the 09:00 message lists every open decision across `foundry`, `atlas` and `me`.

## Not built

| Item | Revisit when |
|---|---|
| Web research for the briefing agent (WebFetch and WebSearch stay denied) | Briefs miss facts only the web has |
| Revising an open decision PR from review comments | Slice S2 lands review threads |
| A share of `max_issues_per_run` reserved for decide (it is picked last) | `foundry_decisions_waiting` shows decisions never briefed |
| Escalating a decision ignored for N days | Decisions wait over a week in practice |

## Decisions for the reviewer

1. The human decides by merging a record PR, or by closing it with a comment naming another choice.
2. Already-decided questions still get a PR, citing their source.
3. The decide lane is a row in `foundry work`, and this design lands the lane rows.
4. Records carry no status line; merge is the status. `Outcome: proceed | close` says what merging
   does to the issue, and `Supersedes:` replaces an earlier record, so a record never loops an issue.
5. foundry, not the agent, picks the next decision number.
6. Every lane's prompt tells the agent to read `docs/decisions/` and stay inside it.
7. One daily digest for all repos; nothing waiting sends nothing.
