package claude

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/tunedev/foundry/skills"
)

// Home is what an agent's HOME holds: the bot's git identity, vouch's hooks, a git ignore file for
// RecapFile, Claude Code's permission rules, a user CLAUDE.md saying where the recap goes, and the
// foundry-ship skill. The agent runs in auto mode, where the allow rules are only a fallback for when
// auto mode is unavailable; the deny rules match command prefixes, so auto mode's classifier is the
// boundary for anything else; classifyAllShell sends every command through it, fallback allows included. Secrets are the absolute paths of foundry's secret files.
type Home struct {
	BotName, BotEmail, HooksPath string
	Verify, Secrets              []string
}

// PrepareHome writes the agent's .gitconfig, .gitignore-foundry, .claude/settings.json, .claude/CLAUDE.md
// and foundry-ship skill under dir, replacing what is there.
func PrepareHome(dir string, h Home) error {
	git := fmt.Sprintf(`[user]
	name = %s
	email = %s
[core]
	hooksPath = %s
	excludesFile = %s
[credential "https://github.com"]
	helper =
	helper = !gh auth git-credential
[url "https://github.com/"]
	insteadOf = git@github.com:
`, h.BotName, h.BotEmail, h.HooksPath, filepath.Join(dir, ".gitignore-foundry"))
	settings, err := json.MarshalIndent(map[string]any{"autoMode": map[string]any{"classifyAllShell": true}, "permissions": map[string]any{
		"allow": slices.Concat([]string{"Read", "Glob", "Grep", "Edit(./**)", "Write(./**)"}, bashPrefixRules(), bashRules(h.Verify)),
		"deny": append([]string{"Bash(gh:*)", "Bash(git push:*)", "Bash(git -c:*)", "Bash(vouch ack:*)", "Bash(vouch rules:*)",
			"WebFetch", "WebSearch"}, readRules(h.Secrets)...),
		"blockReadsOutsideWorkingDirectories": true,
	}}, "", "  ")
	if err != nil {
		return err
	}
	for path, content := range map[string][]byte{
		filepath.Join(dir, ".gitconfig"):                                    []byte(git),
		filepath.Join(dir, ".gitignore-foundry"):                            []byte("/" + RecapFile + "\n"),
		filepath.Join(dir, ".claude", "settings.json"):                      settings,
		filepath.Join(dir, ".claude", "CLAUDE.md"):                          []byte(recapNote + "\n"),
		filepath.Join(dir, ".claude", "skills", "foundry-ship", "SKILL.md"): skills.FoundryShip,
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(path, content, 0o600); err != nil {
			return err
		}
	}
	return nil
}

// readRules are Read rules for absolute paths, which Claude Code writes with a leading "//".
func readRules(paths []string) []string {
	out := make([]string, len(paths))
	for i, p := range paths {
		out[i] = "Read(/" + p + ")"
	}
	return out
}

// RecapFile is where the agent writes foundry ship's recap, at the worktree root; git ignores it, since
// the agent cannot write outside the worktree.
const RecapFile = ".foundry-recap.md"

// bashCommands are the programs the agent may run through Bash if auto mode is unavailable.
var bashCommands = []string{"go", "git", "foundry", "vouch"}

// recapNote tells the agent where the recap for foundry ship goes.
const recapNote = "Write the recap for foundry ship to " + RecapFile + " at the worktree root and pass --recap " + RecapFile +
	"; git ignores that file, so never commit it."

func bashPrefixRules() []string {
	out := make([]string, len(bashCommands))
	for i, c := range bashCommands {
		out[i] = "Bash(" + c + ":*)"
	}
	return out
}

func bashRules(cmds []string) []string {
	out := make([]string, len(cmds))
	for i, c := range cmds {
		out[i] = "Bash(" + c + ")"
	}
	return out
}
