package main

import "testing"

func TestRepoPathsAreKeyedByOwnerAndName(t *testing.T) {
	if got := repoLockPath("/h", "acme/widget"); got != "/h/locks/acme/widget.lock" {
		t.Errorf("lock %q", got)
	}
	if got := agentHomePath("/h", "acme/widget"); got != "/h/agent/acme/widget" {
		t.Errorf("home %q", got)
	}
	if repoLockPath("/h", "other/widget") == repoLockPath("/h", "acme/widget") ||
		agentHomePath("/h", "other/widget") == agentHomePath("/h", "acme/widget") {
		t.Error("same name under two owners shares a path")
	}
}
