# Agent in auto mode

**Pattern.** The agent's permissions moved from an allowlist of commands (`go`, `git`, `foundry`,
`vouch` plus the repo's exact `verify` lines) to Claude Code's auto mode. The deny rules stay: no
`gh`, no `git push`, no `vouch ack` or `vouch rules`, no reads of foundry's secret files.

**Surprise.** The allowlist was Go-shaped without saying so. On `tunedev/me`, the first non-Go repo,
the agent wrote a correct fix but could not run `npm ci`, so `npm run build` failed with
`next: not found` and both issues ended `friction:stuck`.

**Differently.** A per-repo `setup` command run before the agent would also have worked; it keeps
the list narrow but makes every new toolchain a config change. Auto mode removes the list instead.

**Still open.** How often auto mode's classifier blocks a command a repo needs, and whether a
blocked call should surface in the run summary.
