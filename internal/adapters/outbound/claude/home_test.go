package claude

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrepareHomeMakesGitIgnoreTheRecapFile(t *testing.T) {
	home, repo := t.TempDir(), t.TempDir()
	if err := PrepareHome(home, Home{BotName: "bot", BotEmail: "bot@example.com", HooksPath: "/none"}); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		c := exec.Command("git", args...)
		c.Dir, c.Env = repo, []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	git("init", "-q")
	for _, f := range []string{RecapFile, "other.md"} {
		if err := os.WriteFile(filepath.Join(repo, f), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := strings.TrimSpace(git("status", "--porcelain")); got != "?? other.md" {
		t.Fatalf("status %q, want only other.md untracked", got)
	}
	md, _ := os.ReadFile(filepath.Join(home, ".claude", "CLAUDE.md"))
	if !strings.Contains(string(md), RecapFile) || !strings.Contains(string(md), "go, git, foundry, vouch") {
		t.Fatalf("CLAUDE.md does not state the Bash commands and %s:\n%s", RecapFile, md)
	}
}
