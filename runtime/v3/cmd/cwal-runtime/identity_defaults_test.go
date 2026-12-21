package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestReleaseIdentityDefaults(t *testing.T) {
	root, _ := mt11FixtureRepo(t, "ARMED_AUTONOMOUS", true)
	nested := filepath.Join(root, "workflow", "v3")
	mt11WriteFile(t, root, "workflow/v3/workflow/v3/state.md", "Branch: decoy\n")
	t.Chdir(nested)
	var cfg RuntimeConfig
	if err := resolveIdentityDefaults(&cfg); err != nil || cfg.Branch != "v3-preparation" || cfg.PackageID != "V3-P001" || cfg.TrustedRepository != "tamzrod/operation_cwal" || cfg.TrustedUpstream != "origin/v3-preparation" {
		t.Fatalf("nested decoy selected: %+v %v", cfg, err)
	}
	for _, bad := range []RuntimeConfig{{Branch: "other"}, {PackageID: "different"}, {TrustedRepository: "other/repo"}, {TrustedUpstream: "origin/other"}} {
		if err := resolveIdentityDefaults(&bad); err == nil || !strings.Contains(err.Error(), "differs") {
			t.Fatalf("wrong identity accepted: %+v %v", bad, err)
		}
	}
	for _, text := range []string{"", "Branch: ", "Branch: a\nBranch: b"} {
		if _, err := stateField(text, "Branch"); err == nil {
			t.Fatal("missing or ambiguous identity accepted")
		}
	}
}
