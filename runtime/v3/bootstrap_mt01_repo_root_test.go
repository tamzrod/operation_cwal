package v3

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	mt01AttemptID = "mt01-attempt-1"
	mt01WriterID  = "mt01-writer-a"
)

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeMT01State(t *testing.T, repoRoot string) {
	t.Helper()
	stateDir := filepath.Join(repoRoot, "workflow", "v3")
	if err := os.MkdirAll(filepath.Join(stateDir, "tasks"), 0o755); err != nil {
		t.Fatalf("mkdir state dir: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(repoRoot, "planning"), 0o755); err != nil {
		t.Fatalf("mkdir planning: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(repoRoot, "versions", "v3"), 0o755); err != nil {
		t.Fatalf("mkdir versions: %v", err)
	}
	state := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Execution: ARMED_AUTONOMOUS
Checkpoint: 139
Target repository: tamzrod/operation_cwal
Branch: v3-preparation
Trusted upstream: origin/v3-preparation
## CURRENT
Task: V3-P001-PRODUCTION-PATH-INTEGRATION
Status: IN_PROGRESS
Task record: workflow/v3/tasks/V3-P001-PRODUCTION-PATH-INTEGRATION.md
Role: bounded implementer
Microtask: MT01 — Repository-root and provenance integrity
Attempt: 1 (registered under V3-P001-PRODUCTION-PATH-INTEGRATION; idempotent resume for this attempt)
Next action: execute registered MT01 attempt 1
HEAD: deadbeef
## Queued objectives
- none
`
	if err := os.WriteFile(filepath.Join(stateDir, "state.md"), []byte(state), 0o644); err != nil {
		t.Fatalf("write state: %v", err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "tasks", "V3-P001-PRODUCTION-PATH-INTEGRATION.md"), []byte("# V3-P001-PRODUCTION-PATH-INTEGRATION\nPackage: V3-P001\nStatus: IN_PROGRESS\n## Dependencies\n- [x] V3-P001-TRANSITION-INTEGRATION\n"), 0o644); err != nil {
		t.Fatalf("write task: %v", err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "tasks", "V3-P001-TRANSITION-INTEGRATION.md"), []byte("# dep\nPackage: V3-P001\nStatus: COMPLETE\n"), 0o644); err != nil {
		t.Fatalf("write dep task: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repoRoot, "planning", "V3-RUNTIME-FIRST-ROADMAP.md"), []byte("# roadmap\n"), 0o644); err != nil {
		t.Fatalf("write roadmap: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repoRoot, "versions", "v3", "EXECUTE.md"), []byte("# execute\n"), 0o644); err != nil {
		t.Fatalf("write execute: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repoRoot, ".gitignore"), []byte(".cwal/\n"), 0o644); err != nil {
		t.Fatalf("write gitignore: %v", err)
	}
}

func setupMT01Repo(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
 	remote := filepath.Join(base, "tamzrod", "operation_cwal.git")
	if err := os.MkdirAll(filepath.Dir(remote), 0o755); err != nil {
		t.Fatalf("mkdir remote parent: %v", err)
	}
	runGit(t, base, "init", "--bare", remote)

	repoRoot := filepath.Join(base, "repo")
	if err := os.MkdirAll(repoRoot, 0o755); err != nil {
		t.Fatalf("mkdir repo: %v", err)
	}
	runGit(t, repoRoot, "init")
	runGit(t, repoRoot, "config", "user.email", "test@example.com")
	runGit(t, repoRoot, "config", "user.name", "Test User")
	runGit(t, repoRoot, "checkout", "-b", "v3-preparation")
	writeMT01State(t, repoRoot)
	runGit(t, repoRoot, "add", ".")
	runGit(t, repoRoot, "commit", "-m", "baseline")
	runGit(t, repoRoot, "remote", "add", "origin", remote)
	runGit(t, repoRoot, "push", "-u", "origin", "v3-preparation")
	// Ensure nested directory exists for nested-cwd runs.
	if err := os.MkdirAll(filepath.Join(repoRoot, "workflow"), 0o755); err != nil {
		t.Fatalf("mkdir nested: %v", err)
	}
	return repoRoot
}

type mt01Result struct {
	OK            bool             `json:"ok"`
	Error         string           `json:"error,omitempty"`
	Packet        *BootstrapPacket `json:"packet,omitempty"`
	Cwd           string           `json:"cwd"`
	RepoRootFound string           `json:"repo_root_found"`
}

func runBootstrapSubprocess(t *testing.T, cwd, attemptID, writerID string) mt01Result {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=TestMT01BootstrapHelperProcess", "--")
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(),
		"MT01_HELPER=1",
		"MT01_ATTEMPT_ID="+attemptID,
		"MT01_WRITER_ID="+writerID,
		"MT01_CWD="+cwd,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		// Helper may exit nonzero on bootstrap error; still parse JSON if present.
		// Fall through to parse.
		_ = err
	}
	// Find JSON line in output.
	var result mt01Result
	lines := strings.Split(string(out), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if strings.HasPrefix(line, "{") && strings.HasSuffix(line, "}") {
			if jsonErr := json.Unmarshal([]byte(line), &result); jsonErr == nil {
				return result
			}
		}
	}
	t.Fatalf("helper process did not return JSON (cwd=%s): %s", cwd, string(out))
	return result
}

func TestMT01BootstrapHelperProcess(t *testing.T) {
	if os.Getenv("MT01_HELPER") != "1" {
		return
	}
	attemptID := os.Getenv("MT01_ATTEMPT_ID")
	writerID := os.Getenv("MT01_WRITER_ID")
	cwd, _ := os.Getwd()
	res := mt01Result{Cwd: cwd}
	// Expose resolved root for diagnostics.
	if out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output(); err == nil {
		res.RepoRootFound = strings.TrimSpace(string(out))
	}
	packet, err := Bootstrap(context.Background(), &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
		PackageID:       "V3-P001",
		Branch:          "v3-preparation",
		TrustedUpstream: "origin/v3-preparation",
		TargetTokens:    20000,
		WarningTokens:   16000,
		SessionID:       "sess-mt01",
		WriterID:        writerID,
		AttemptID:       attemptID,
	})
 	if err != nil {
		res.OK = false
		res.Error = err.Error()
		b, _ := json.Marshal(res)
		fmt.Println(string(b))
		return
	}
	res.Packet = packet
	res.OK = packet != nil && packet.Status == "READY"
	if !res.OK && packet != nil {
		res.Error = packet.Reason
	}
	b, _ := json.Marshal(res)
	fmt.Println(string(b))
}

func TestMT01RepositoryRootProvenanceIntegrity(t *testing.T) {
	t.Run("root_then_nested_same_identity_no_nested_writes", func(t *testing.T) {
		repoRoot := setupMT01Repo(t)
		nested := filepath.Join(repoRoot, "workflow")

		// Seed a nested decoy store to prove production path ignores it.
		decoyPath := filepath.Join(nested, ".cwal", "attempts", mt01AttemptID+".json")
		if err := os.MkdirAll(filepath.Dir(decoyPath), 0o755); err != nil {
			t.Fatalf("mkdir decoy: %v", err)
		}
		decoy := []byte(`{"attempt_id":"mt01-attempt-1","writer_id":"decoy","status":"IN_PROGRESS"}`)
		if err := os.WriteFile(decoyPath, decoy, 0o644); err != nil {
			t.Fatalf("write decoy: %v", err)
		}

		rootRes := runBootstrapSubprocess(t, repoRoot, mt01AttemptID, mt01WriterID)
		if !rootRes.OK {
			t.Fatalf("root run failed: %s", rootRes.Error)
		}
		if rootRes.Packet == nil || rootRes.Packet.Status != "READY" {
			t.Fatalf("root run not READY: %+v", rootRes.Packet)
		}

		nestedRes := runBootstrapSubprocess(t, nested, mt01AttemptID, mt01WriterID)
		if !nestedRes.OK {
			t.Fatalf("nested run failed: %s", nestedRes.Error)
		}
		if nestedRes.Packet == nil || nestedRes.Packet.Status != "READY" {
			t.Fatalf("nested run not READY: %+v", nestedRes.Packet)
		}

		// One root record.
		rootRecord := filepath.Join(repoRoot, ".cwal", "attempts", mt01AttemptID+".json")
		rootBytes, err := os.ReadFile(rootRecord)
		if err != nil {
			t.Fatalf("root attempt record missing: %v", err)
		}
		// No nested record.
		nestedRecord := filepath.Join(nested, ".cwal", "attempts", mt01AttemptID+".json")
		if _, err := os.Stat(nestedRecord); err == nil {
			// nested/.cwal/attempts/<id>.json may exist because we seeded a decoy;
			// the real assertion is that it was not mutated and no root-identity store was created elsewhere.
			// Check decoy unchanged.
			got, readErr := os.ReadFile(nestedRecord)
			if readErr != nil {
				t.Fatalf("read nested decoy: %v", readErr)
			}
			if string(got) != string(decoy) {
				t.Fatalf("nested decoy was mutated: %s", string(got))
			}
		}
		// Also ensure no other .cwal dirs were created under nested workflow paths except our decoy.
		// The decoy directory exists because we created it; ensure no additional attempt files appeared.
		entries, err := os.ReadDir(filepath.Join(nested, ".cwal", "attempts"))
		if err != nil {
			t.Fatalf("read decoy attempts dir: %v", err)
		}
		if len(entries) != 1 || entries[0].Name() != mt01AttemptID+".json" {
			names := make([]string, 0, len(entries))
			for _, e := range entries {
				names = append(names, e.Name())
			}
			t.Fatalf("nested attempts dir mutated, entries=%v", names)
		}

		// Identity/references identical.
		var rec AttemptProvenance
		if err := json.Unmarshal(rootBytes, &rec); err != nil {
			t.Fatalf("unmarshal root record: %v", err)
		}
		if rec.AttemptID != mt01AttemptID || rec.WriterID != mt01WriterID {
			t.Fatalf("unexpected identity: attempt=%q writer=%q", rec.AttemptID, rec.WriterID)
		}
		if rec.TaskID != "V3-P001-PRODUCTION-PATH-INTEGRATION" {
			t.Fatalf("unexpected task id: %q", rec.TaskID)
		}
		if rec.PackageID != "V3-P001" {
			t.Fatalf("unexpected package id: %q", rec.PackageID)
		}
		if rec.Branch != "v3-preparation" || rec.Repository != "tamzrod/operation_cwal" {
			t.Fatalf("unexpected repo refs: repo=%q branch=%q", rec.Repository, rec.Branch)
		}
		if rec.BaselineSHA == "" {
			t.Fatalf("baseline sha empty")
		}

		// Same publication target / identity across root and nested runs.
		if rootRes.Packet.Repository != nestedRes.Packet.Repository ||
			rootRes.Packet.Branch != nestedRes.Packet.Branch ||
			rootRes.Packet.Upstream != nestedRes.Packet.Upstream ||
			rootRes.Packet.Checkpoint != nestedRes.Packet.Checkpoint ||
			rootRes.Packet.CurrentTask != nestedRes.Packet.CurrentTask ||
			rootRes.Packet.Authority != nestedRes.Packet.Authority {
			t.Fatalf("root/nested packets differ: root=%+v nested=%+v", rootRes.Packet, nestedRes.Packet)
		}

		// No nested writes outside our seeded decoy: ensure no .cwal at other nested locations.
		if _, err := os.Stat(filepath.Join(repoRoot, "workflow", "v3", ".cwal")); err == nil {
			t.Fatalf("unexpected nested .cwal created under workflow/v3")
		}
	})

	t.Run("reverse_nested_then_root_same_identity", func(t *testing.T) {
		repoRoot := setupMT01Repo(t)
		nested := filepath.Join(repoRoot, "workflow")

		nestedRes := runBootstrapSubprocess(t, nested, mt01AttemptID, mt01WriterID)
		if !nestedRes.OK {
			t.Fatalf("nested run failed: %s", nestedRes.Error)
		}
		rootRes := runBootstrapSubprocess(t, repoRoot, mt01AttemptID, mt01WriterID)
		if !rootRes.OK {
			t.Fatalf("root run failed: %s", rootRes.Error)
		}

		rootRecord := filepath.Join(repoRoot, ".cwal", "attempts", mt01AttemptID+".json")
		if _, err := os.Stat(rootRecord); err != nil {
			t.Fatalf("root attempt record missing: %v", err)
		}
		if _, err := os.Stat(filepath.Join(nested, ".cwal")); err == nil {
			t.Fatalf("nested .cwal created")
		}
		if nestedRes.Packet.Repository != rootRes.Packet.Repository || nestedRes.Packet.CurrentTask != rootRes.Packet.CurrentTask {
			t.Fatalf("packets differ: nested=%+v root=%+v", nestedRes.Packet, rootRes.Packet)
		}
	})

	t.Run("writer_mismatch_rejected_without_mutation", func(t *testing.T) {
		repoRoot := setupMT01Repo(t)
		nested := filepath.Join(repoRoot, "workflow")

		first := runBootstrapSubprocess(t, repoRoot, mt01AttemptID, mt01WriterID)
		if !first.OK {
			t.Fatalf("first run failed: %s", first.Error)
		}
		rootRecord := filepath.Join(repoRoot, ".cwal", "attempts", mt01AttemptID+".json")
		before, err := os.ReadFile(rootRecord)
		if err != nil {
			t.Fatalf("read record: %v", err)
		}

		second := runBootstrapSubprocess(t, nested, mt01AttemptID, "mt01-writer-b")
		if second.OK {
			t.Fatalf("expected writer mismatch failure, got success: %+v", second.Packet)
		}
		if !strings.Contains(strings.ToLower(second.Error+" "+packetReason(second.Packet)), "conflict") &&
			!strings.Contains(strings.ToLower(second.Error+" "+packetReason(second.Packet)), "writer") {
			t.Fatalf("expected conflict/writer error, got: err=%q packet=%+v", second.Error, second.Packet)
		}

		after, err := os.ReadFile(rootRecord)
		if err != nil {
			t.Fatalf("read record after: %v", err)
		}
		if string(before) != string(after) {
			t.Fatalf("record mutated on writer mismatch")
		}
		if _, err := os.Stat(filepath.Join(nested, ".cwal")); err == nil {
			t.Fatalf("nested .cwal created on mismatch")
		}
	})

	t.Run("missing_root_references_no_fallback", func(t *testing.T) {
		repoRoot := setupMT01Repo(t)
		nested := filepath.Join(repoRoot, "workflow")
		// Remove required root reference.
		if err := os.Remove(filepath.Join(repoRoot, "workflow", "v3", "state.md")); err != nil {
			t.Fatalf("remove state: %v", err)
		}

		res := runBootstrapSubprocess(t, nested, mt01AttemptID, mt01WriterID)
		if res.OK && res.Packet != nil && res.Packet.Status == "READY" {
			t.Fatalf("expected failure for missing root reference, got READY")
		}
		reason := strings.ToLower(res.Error + " " + packetReason(res.Packet))
		if !strings.Contains(reason, "state") && !strings.Contains(reason, "read") {
			t.Fatalf("expected specific missing-input failure, got: err=%q packet=%+v", res.Error, res.Packet)
		}
		// No fallback nested record.
		if _, err := os.Stat(filepath.Join(nested, ".cwal")); err == nil {
			t.Fatalf("nested .cwal created on missing reference")
		}
		if _, err := os.Stat(filepath.Join(repoRoot, ".cwal")); err == nil {
			t.Fatalf("root .cwal created despite missing required reference")
		}
	})

	t.Run("outside_git_fails_without_fallback", func(t *testing.T) {
		dir := t.TempDir() // not a git repo
		// Provide a state file so only git-root resolution is the missing piece.
		if err := os.MkdirAll(filepath.Join(dir, "workflow", "v3", "tasks"), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		res := runBootstrapSubprocess(t, dir, mt01AttemptID, mt01WriterID)
		if res.OK && res.Packet != nil && res.Packet.Status == "READY" {
			t.Fatalf("expected failure outside git, got READY")
		}
		reason := strings.ToLower(res.Error + " " + packetReason(res.Packet))
		if !strings.Contains(reason, "repository root") && !strings.Contains(reason, "git") {
			t.Fatalf("expected specific git/root failure, got: err=%q packet=%+v", res.Error, res.Packet)
		}
		if _, err := os.Stat(filepath.Join(dir, ".cwal")); err == nil {
			t.Fatalf("fallback .cwal created outside git")
		}
	})
}

func packetReason(p *BootstrapPacket) string {
	if p == nil {
		return ""
	}
	return p.Reason
}
