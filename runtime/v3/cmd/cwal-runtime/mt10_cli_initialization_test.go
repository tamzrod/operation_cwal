package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// MT10 — the CLI controller consumes exactly one consolidated initialization
// result. The injectable seam proves the single call is cached and that its
// resolved root, not an earlier independent resolution, anchors later phases.
func TestMT10RuntimeReconcileConsumesOneInitialization(t *testing.T) {
	root := t.TempDir()
	state := "# State\nPackage ID: V3-P001\nCheckpoint: 148\nExecution: ARMED_AUTONOMOUS\n## CURRENT\nTask: MT10-TASK\n"
	controller := v3.NewController("V3-P001")
	runtime := &Runtime{
		config:     &RuntimeConfig{PackageID: "V3-P001", TargetTokens: 20000, WarningTokens: 16000},
		controller: controller,
		checkpoint: v3.NewAtomicCheckpoint(controller, nil, nil, nil),
		// Deliberately stale: the consolidated result must win.
		repoRoot: filepath.Join(root, "stale"),
	}
	result := &v3.InitializationResult{
		RepoRoot:     root,
		Repository:   "tamzrod/operation_cwal",
		Branch:       "v3-preparation",
		Upstream:     "origin/v3-preparation",
		Clean:        true,
		Fetched:      true,
		HeadSHA:      "fixture-head-sha",
		StateContent: state,
		Authority:    v3.AuthorityArmedAutonomous,
	}
	calls := 0
	runtime.initialize = func(cfg *RuntimeConfig) (*v3.InitializationResult, error) {
		calls++
		return result, nil
	}

	if err := runtime.reconcile(); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if calls != 1 || runtime.initialization != result {
		t.Fatalf("initialization calls=%d cached=%t, want one call using the result", calls, runtime.initialization == result)
	}
	if runtime.repoRoot != root {
		t.Fatalf("repository root = %q, want consolidated %q", runtime.repoRoot, root)
	}
	if got := controller.InitializationStateContent(); got != state {
		t.Fatalf("controller consumed state = %q, want %q", got, state)
	}

	// A second reconcile in the same invocation must reuse the cached result.
	if err := runtime.reconcile(); err != nil {
		t.Fatalf("second reconcile: %v", err)
	}
	if calls != 1 {
		t.Fatalf("initialization called %d times, want exactly 1", calls)
	}
}

func TestMT10RuntimeReconcileBlocksOnInitializationError(t *testing.T) {
	controller := v3.NewController("V3-P001")
	runtime := &Runtime{
		config:     &RuntimeConfig{PackageID: "V3-P001", TargetTokens: 20000, WarningTokens: 16000},
		controller: controller,
		checkpoint: v3.NewAtomicCheckpoint(controller, nil, nil, nil),
	}
	runtime.initialize = func(cfg *RuntimeConfig) (*v3.InitializationResult, error) {
		return nil, errors.New("working tree is dirty: fixture")
	}

	err := runtime.reconcile()
	if err == nil || !strings.Contains(err.Error(), "consolidated initialization failed") || !strings.Contains(err.Error(), "working tree is dirty") {
		t.Fatalf("reconcile error = %v, want precise consolidated blocker", err)
	}
	if runtime.initialization != nil {
		t.Fatal("blocked initialization must not be cached as a result")
	}
	if got := controller.InitializationStateContent(); got != "" {
		t.Fatalf("controller consumed state on blocked initialization: %q", got)
	}
}
