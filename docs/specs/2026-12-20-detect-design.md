# foundry detect — Design

> Governed by `../../../CLAUDE.md`. Covers roadmap item `foundry/sources`
> (`atlas/docs/plans/2026-10-17-roadmap.md`, stage 7) for one source: probes of the live system.
> Brought forward ahead of stage order to serve `tunedev/me`, foundry's first non-Go repo.
> Agreed in conversation on 2026-12-20.

## Goal

On a schedule, foundry checks each opted-in repo's live system and files one GitHub issue per new
finding, through the friction path, so `foundry work` can fix it unattended.

The first user is `tunedev/me` at `https://me.tunedev.co`: broken links, console errors,
accessibility, performance and domain redirects.

Success is the three checks in [Success](#success), in order.

## Decisions

| Decision | Choice | Rejected |
|---|---|---|
| Who inspects | Deterministic probes; same site, same findings | A scheduled `claude -p` with a browser (costs per run, findings drift between runs, hard to dedupe); a later lane |
| Probe shape | A probe is a command in `foundry.toml` that prints findings as JSON lines | A Go interface per check kind (a new kind would need foundry code) |
| Site checks | A built-in probe, `foundry probe site`, in Go | Node tools (linkinator, axe CLI, Lighthouse) glued by a script (Go end to end; three output formats to map) |
| Browser | `chromedp` driving the installed headless Chrome, with axe-core injected | Playwright (Node); Lighthouse (Node, slow, noisy scores) |
| Issue path | The friction issue path: `friction` + `friction:<kind>` labels, plus `source:detect` | A separate issue type (`foundry work` would need a second lane to pick them up) |
| Dedupe | A stable finding key in a marker comment in the issue body; an open issue with the key means seen | `friction.Similar` on titles (two broken links on different pages read alike) |
| Repeat sightings | Silent; counted in the run summary | A "hit again" comment each run (one comment every tick per open finding) |
| Schedule | `foundry-detect.timer`, every 6 hours, every checkout in turn | Folding detection into `foundry work` (one slow site would delay the fix loop) |

## Delivery

Two pull requests, one unknown each:

1. **Runner and HTTP checks.** `foundry detect`, the finding contract, dedupe and filing, the timer,
   the summary (a `Detect` section on `ports.Summary`, rendered by the Discord adapter), a new
   `Forge.LabelledIssues(ctx, dir, label)` listing issues in all states with body, state,
   `stateReason` and `closedAt`, paginated with `gh api --paginate` (the open-only listing friction
   uses stays as it is), and `foundry probe site` with `links` and `redirects`, which need only `net/http`.
   README documents `[[probe]]`, a `foundry.toml` for a Node/Next.js repo, and the vouch init steps.
2. **Browser checks.** `console`, `a11y` and `perf` in `foundry probe site` through `chromedp`.

README and `skills/foundry-ship/SKILL.md` change in the same pull request as the behaviour they
describe.

## Configuration in `foundry.toml`

```toml
[[probe]]
name = "site"
run = "foundry probe site https://me.tunedev.co --redirect http://me.tunedev.co=https://me.tunedev.co"
kind = "ready"          # friction kind for its findings; default ready
timeout = "5m"          # default 5m
```

- `name` is unique in the file, `[a-z0-9-]+`, and part of every finding key.
- `run` runs with `sh -c` in the repo's checkout, like `checks`.
- `kind` must parse with `friction.ParseKind`; anything else is a config error, exit 2.
- A repo without `[[probe]]` is skipped by `foundry detect`.

## The finding contract

A probe writes one JSON object per line to stdout and exits 0, whether or not it found anything:

```json
{"key":"links:/about->/cv.pdf","title":"Broken link to /cv.pdf on /about","body":"GET https://me.tunedev.co/cv.pdf returned 404, linked from /about.","kind":"ready"}
```

| Field | Rule |
|---|---|
| `key` | Required, at most 200 characters, stable across runs for the same fault |
| `title` | Required, one line, at most 120 characters |
| `body` | Required markdown: what was seen, where, and how to reproduce |
| `kind` | Optional; overrides the probe's `kind`. Must parse with `friction.ParseKind` |

A non-zero exit, a timeout, or a line that does not parse fails that probe: no findings from it are
filed, and the summary names it. Other probes still run. Stderr goes to the log.

The issue key is `<probe>:<key>`. The issue body is the friction body with foundry's headings,
filled from the finding, ending with the marker:

| Heading | Content |
|---|---|
| `What slowed me down` | the finding's `body` |
| `Cost` | `Seen on the live system by probe <name>.` |
| `Proposed fix` | `Fix the cause; the next detect run confirms it.` |
| `Cleanup` | `none` |
| `Source` | `foundry detect run <run>` |

`<!-- foundry:finding <probe>:<key> -->` closes the body. `friction.Unsafe` applies, so a finding
carrying an email or a token is dropped and logged, never posted.

## foundry detect

```
foundry detect          # the repo checked out in the current directory
foundry detect --all    # every checkout under ~/.foundry/checkouts, one at a time
```

Per repo: take the lock `foundry work` takes (today the global `work.lock`; the per-repo lock once
the autopilot spec's parallel item lands), non-blocking, so probes never run while work changes the
checkout. A held lock skips the repo, and the summary names it skipped. Detect holds the lock only
while it reads `foundry.toml` and runs probes, and releases it before listing and filing; a work
tick that falls in that window is skipped, which is accepted while probes take minutes. Make
sure the `source:detect` label exists beside the friction labels. List every issue labelled
`source:detect`, in all states and every page, through `Forge.LabelledIssues`, parse the marker
from each body, and compare keys exactly; issue search is not used. Run each probe, collapse
its findings by issue key (the first wins, the rest count as seen), then for each finding, against
the newest issue with its key:

| Newest issue with the key | Action |
|---|---|
| none | filed |
| open | seen: nothing written |
| closed as not planned or as duplicate | suppressed: nothing written, counted |
| closed as completed, or with no or any other reason, less than `regression_grace` ago | seen: nothing written (the fix may not be deployed yet) |
| closed as completed, or with no or any other reason, longer ago | filed, body links the closed issue as a regression |

A retry of a create repeats the listing first, as friction filing does, so a retried create never
files a key twice. The owner silences a false positive by closing its issue as not planned.

At most `max_findings_per_run` (default 5) issues are filed per repo run; the rest are counted in
the summary and filed by later runs. Issues are opened as the bot, so `foundry work` trusts them.
Findings that stop appearing are not closed; the fix's PR closes its issue.

The summary goes to Discord through the existing `Notifier`, one message per repo run: filed, seen,
suppressed, held back by the cap, skipped, and failed probes. A detect summary carries only its
`Detect` section; the Discord adapter renders that section alone, and the work fields are not filled. Exit 0 when every probe ran, 1 when any failed, 2 on a
config error.

## foundry probe site

```
foundry probe site <url> [--check links,redirects,console,a11y,perf] [--redirect from=to ...]
                         [--max-pages 50]
```

Default `--check` is every check the binary has. Only `http` and `https` links and assets are
checked; `mailto:`, `tel:`, `javascript:` and other schemes are ignored. Pages are the start URL and same-host links found
from it, breadth first, up to `--max-pages`.

| Check | Finding | Key |
|---|---|---|
| `links` | a link or asset on a page answers 4xx or 5xx, or fails to connect, after one retry | `links:<page path>-><target>` |
| `redirects` | each `--redirect from=to` does not end at `to` with a 301 or 308 on the first hop | `redirects:<from>` |
| `console` | an error-level console message or uncaught exception on load | `console:<page path>:<message with digits removed>` |
| `a11y` | an axe-core violation of impact serious or critical | `a11y:<page path>:<rule id>` |
| `perf` | LCP over 2.5s or CLS over 0.1 on load, the Web Vitals "good" bounds, median of three loads | `perf:<page path>:<metric>` |

If the start URL itself fails, the probe prints one finding, key `site:unreachable`, title `<url> unreachable`, and stops, so
an outage files one issue, not one per link.

Keys are normalised so they are stable across deploys and within the contract: query strings are
dropped, path segments holding a run of 8 or more hex characters become `*`, digits are removed
from console messages, and any key part over 80 characters is replaced by the first 12 hex
characters of its SHA-256. External link targets are fetched with `HEAD`, falling
back to `GET`; every request has a timeout and the user agent `foundry-probe`.

## Configuration

`~/.foundry/config.toml`, with the existing precedence and startup validation:

| Key | Default | Notes |
|---|---|---|
| `max_findings_per_run` | 5 | at least 1 |
| `regression_grace` | 24h | how long a completed issue's key stays quiet, to cover merge to deploy |
| `probe_timeout` | 5m | default for a probe without `timeout` |

## A Node/Next.js repo

Documented in the README; `tunedev/me` is the example.

```toml
base = "main"
checks = ["npm ci", "npm run lint", "npm run build"]
verify = ["npm run lint", "npm run build"]
```

Then `vouch init` in the repo, and `vouch rules accept` in a terminal. `foundry work`'s agent may
run only `go`, `git`, `foundry` and `vouch` plus the exact `verify` lines; widening that to the
repo's own tools is a separate item, needed before `foundry work` runs on `tunedev/me`.

## Telemetry

- `foundry.detect` span per repo run, a `foundry.probe` child per probe with `probe`, `findings`,
  `exit`.
- `foundry_findings_total{repo,probe,result}`, result `filed`, `seen`, `suppressed`, `capped` or `unsafe`.

## Testing

End to end, as before: real git against a local origin, fake `gh`, and a local `httptest` site.

| Test | Proves |
|---|---|
| Probe prints two findings, on a repo without the `source:detect` label | label created; two issues, labels `friction`, `friction:ready`, `source:detect`, marker in body |
| Same run again | nothing written; summary counts two seen |
| Finding whose issue closed as completed over `regression_grace` ago | new issue linking the closed one |
| Finding whose issue closed as completed within `regression_grace` | nothing written |
| Finding whose issue closed as not planned, or as duplicate | nothing written; counted suppressed |
| Probe prints two lines with the same key | one issue |
| Probe with `kind = "bug"` in `foundry.toml` | exit 2 |
| Key's issue on the second page of the listing | seen, not refiled |
| Create fails after GitHub made the issue, then retried | one issue |
| Six findings, cap 5 | five filed, one capped |
| Probe exits 1, prints a bad line, or a line with `"kind":"bug"` | nothing filed from it; others filed; exit 1 |
| Finding with an email in its body | not filed; counted unsafe |
| Repo with no `[[probe]]` | skipped |
| Site with a 404 link, a 500 asset and a `mailto:` link | two `links` findings with their pages; none from the `mailto:` |
| `--redirect` answered by a 302, or ending elsewhere | one `redirects` finding each |
| Start URL refuses connections | exactly one `unreachable` finding |
| Asset `/_next/static/chunks/a3f9c0d1e2.js` 404s, then `b7e2...js` after a redeploy | one key across both; a 300-character URL yields a key within 200 |
| Page logging an error, and a page with a missing `alt` (increment 2) | one `console`, one `a11y` finding |

Unit tests for the pure rules: the finding contract, key and marker, the dedupe table, the cap.

## Success

1. **HTTP checks:** a sandbox repo whose test site has a broken link gets one issue; the next run
   files nothing.
2. **Live:** `foundry detect` on `tunedev/me` files one issue per real finding on
   `https://me.tunedev.co` and its redirects, or none, and a second run files nothing.
3. **Loop:** `foundry work` fixes one detected issue to a green PR, and the detect run after the
   merge and deploy files nothing for it.

## Not built

| Item | Revisit when |
|---|---|
| Closing issues whose finding stopped appearing | Fixed findings stay open after their PR merges |
| Ending the silence of a key whose issue was closed as duplicate once the issue it duplicated closes | A fault comes back after the human issue it was folded into was fixed |
| An agent-driven exploratory probe | The deterministic checks run clean and real faults still reach users |
| Errors from telemetry, docs and test gardening, unused-code sweeps (rest of `foundry/sources`) | After autopilot lands |
| Probes in parallel across repos | Detect runs regularly overrun the 6-hour tick |
| Lighthouse scores | LCP and CLS miss a regression users notice |

## Decisions for the reviewer

1. Probes are commands printing finding lines; the site checks are one built-in probe, not a kind each.
2. Detected issues are friction issues with a `source:detect` label, so the existing work lane fixes them.
3. Dedupe is by a key in a body marker, matched exactly over a full listing, not by title similarity
   or issue search.
4. A repeat sighting writes nothing; only the summary counts it.
5. An unreachable start URL is one finding, never a cascade.
6. Closing an issue as not planned silences its key; a completed issue's key stays quiet for
   `regression_grace` before a sighting counts as a regression.
7. The cap holds extra findings for later runs instead of dropping them.
8. Browser checks use `chromedp` and the installed Chrome, keeping foundry in Go.
