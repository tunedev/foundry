package claude

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPrepareHomeMakesGitIgnoreTheRecapFile(t *testing.T) {
	home, repo := t.TempDir(), t.TempDir()
	if err := PrepareHome(home, Home{BotName: "bot", BotEmail: "bot@example.com", HooksPath: "/none", Secrets: []string{"/secrets/gh"}}); err != nil {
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
	if !strings.Contains(string(md), RecapFile) {
		t.Fatalf("CLAUDE.md lacks %q:\n%s", RecapFile, md)
	}
}

func TestPrepareHomeDeniesPushGhAndSecretReads(t *testing.T) {
	home := t.TempDir()
	if err := PrepareHome(home, Home{BotName: "bot", BotEmail: "bot@example.com", HooksPath: "/none", Secrets: []string{"/secrets/gh"}}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(home, ".claude", "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		AutoMode    struct{ ClassifyAllShell bool } `json:"autoMode"`
		Permissions struct{ Deny []string }         `json:"permissions"`
	}
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	if !s.AutoMode.ClassifyAllShell {
		t.Fatal("autoMode.classifyAllShell is off: the fallback allow rules would skip the classifier")
	}
	for _, want := range []string{"Bash(gh:*)", "Bash(git push:*)", "Bash(vouch ack:*)", "Read(//secrets/gh)"} {
		if !slices.Contains(s.Permissions.Deny, want) {
			t.Fatalf("deny lacks %q: %v", want, s.Permissions.Deny)
		}
	}
}
