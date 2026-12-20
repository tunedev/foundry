# Agent in auto mode

**Pattern.** The agent runs in Claude Code's auto mode instead of `dontAsk` with an allowlist. The
old allow rules stay only as a fallback for a session where auto mode is unavailable, and the agent is
no longer told a list. The deny rules stay; they match prefixes, so the classifier is the real boundary.

**Surprise.** The allowlist was Go-shaped without saying so. On `tunedev/me`, the first non-Go repo,
the agent wrote a correct fix but could not run `npm ci`, so `npm run build` failed with
`next: not found` and both issues ended `friction:stuck`.

**Differently.** A per-repo `setup` command run before the agent would also have worked; it keeps
the list narrow but makes every new toolchain a config change. Auto mode removes the list instead.

**Still open.** How often auto mode's classifier blocks a command a repo needs, and whether a
blocked call should surface in the run summary.
