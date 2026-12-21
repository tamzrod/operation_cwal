package v3

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleaseRoadmap(t *testing.T) {
	root := t.TempDir()
	mt07WriteFile(t, root, "workflow/v3/state.md", "Scope: V3-ROAD-099; test\n## CURRENT\n")
	mt07WriteFile(t, root, "planning/V3-RUNTIME-FIRST-ROADMAP.md", "decoy")
	if _, err := roadmapReference(root); err == nil {
		t.Fatal("accepted missing scoped roadmap")
	}
	path := "roadmap/V3-ROAD-099-DEMO.md"
	mt07WriteFile(t, root, path, "# V3-ROAD-099 — demo")
	if got, err := roadmapReference(root); err != nil || got != filepath.Join(root, path) {
		t.Fatalf("roadmap %q: %v", got, err)
	}
	mt07WriteFile(t, root, "roadmap/V3-ROAD-099-DECOY.md", "decoy")
	if _, err := roadmapReference(root); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatal("ambiguous roadmap")
	}
}
func TestReleasePublicationTarget(t *testing.T) {
	root, remote := mt07FixtureRepo(t)
	ac := NewAtomicCheckpoint(NewController("release"), nil, nil, nil)
	ac.SetRepoRoot(root)
	if _, err := ac.getRemoteGitSHA(); err == nil {
		t.Fatal("missing target")
	}
	for _, pair := range [][2]string{{"", "x"}, {"origin", "bad:ref"}, {"--all", "x"}, {"origin", "refs/heads/x"}, {"../remote", "x"}, {"origin", "a..b"}} {
		if ac.SetPublicationTarget(pair[0], pair[1]) == nil {
			t.Fatal(pair)
		}
	}
	if err := ac.SetPublicationTarget("origin", "release/demo"); err != nil {
		t.Fatal(err)
	}
	if err := ac.SetPublicationTarget("origin", "wrong"); err == nil {
		t.Fatal("pin changed")
	}
	sha := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	if _, err := os.Stat(remote); err != nil {
		t.Fatal(err)
	}
	mt07RunGit(t, root, "push", "origin", sha+":refs/heads/decoy/release/demo")
	ac.mu.Lock()
	defer ac.mu.Unlock()
	if _, err := ac.getRemoteGitSHA(); err == nil {
		t.Fatal("decoy accepted")
	}
	if err := ac.pushPinnedCommit(sha); err != nil {
		t.Fatal(err)
	}
	if got, err := ac.getRemoteGitSHA(); got != sha || err != nil {
		t.Fatalf("wrong ref %s %v", got, err)
	}
}
