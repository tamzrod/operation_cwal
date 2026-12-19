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
	mt02AttemptID = "mt02-attempt-1"
	mt02WriterID  = "mt02-writer-a"
)

// TestValidateBootstrapTrustedTarget exercises the trusted-target validation
// contract directly: well-formed resolved identity, exact match against a
// configured trusted target, and fail-closed behavior for substituted,
// missing, ambiguous or malformed identities.
func TestValidateBootstrapTrustedTarget(t *testing.T) {
	repo := &RepositoryInfo{Repository: "tamzrod/operation_cwal", Branch: "v3-preparation"}

	tests := []struct {
		name        string
		config      *BootstrapConfig
		repo        *RepositoryInfo
		wantErrPart string
	}{
		{
			name:   "matching trusted target",
			config: &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal"},
			repo:   repo,
		},
		{
			name:        "missing trusted target blocks (S1-01)",
			config:      &BootstrapConfig{},
			repo:        repo,
			wantErrPart: "missing trusted target",
		},
		{
			name:        "substituted owner",
			config:      &BootstrapConfig{TrustedRepository: "evilowner/operation_cwal"},
			repo:        repo,
			wantErrPart: "unexpected repository",
		},
		{
			name:        "substituted repository",
			config:      &BootstrapConfig{TrustedRepository: "tamzrod/other_repo"},
			repo:        repo,
			wantErrPart: "unexpected repository",
		},
		{
			name:        "missing resolved identity",
			config:      &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal"},
			repo:        &RepositoryInfo{Repository: "", Branch: "v3-preparation"},
			wantErrPart: "missing or ambiguous repository identity",
		},
		{
			name:        "resolved identity without owner",
			config:      &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal"},
			repo:        &RepositoryInfo{Repository: "operation_cwal", Branch: "v3-preparation"},
			wantErrPart: "missing or ambiguous repository identity",
		},
		{
			name:        "resolved identity with nested segments",
			config:      &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal"},
			repo:        &RepositoryInfo{Repository: "group/sub/repo", Branch: "v3-preparation"},
			wantErrPart: "missing or ambiguous repository identity",
		},
		{
			name:        "malformed configured trusted target",
			config:      &BootstrapConfig{TrustedRepository: "tamzrod"},
			repo:        repo,
			wantErrPart: "ambiguous configured trusted target",
		},
		{
			name:        "configured trusted target with nested segments",
			config:      &BootstrapConfig{TrustedRepository: "group/sub/repo"},
			repo:        repo,
			wantErrPart: "ambiguous configured trusted target",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateBootstrapTrustedTarget(tt.config, tt.repo)
			if tt.wantErrPart == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected error containing %q", tt.wantErrPart)
			}
			if !strings.Contains(err.Error(), tt.wantErrPart) {
				t.Errorf("error %q does not contain %q", err.Error(), tt.wantErrPart)
			}
		})
	}

	if err := validateBootstrapTrustedTarget(nil, repo); err == nil {
		t.Error("expected error for nil config")
	}
	if err := validateBootstrapTrustedTarget(&BootstrapConfig{}, nil); err == nil {
		t.Error("expected error for nil repository identity")
	}
}

type mt02Result struct {
	OK     bool             `json:"ok"`
	Error  string           `json:"error,omitempty"`
	Packet *BootstrapPacket `json:"packet,omitempty"`
	Cwd    string           `json:"cwd"`
}

func runMT02BootstrapSubprocess(t *testing.T, cwd, attemptID, writerID, trustedRepo string) mt02Result {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=TestMT02BootstrapHelperProcess", "--")
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(),
		"MT02_HELPER=1",
		"MT02_ATTEMPT_ID="+attemptID,
		"MT02_WRITER_ID="+writerID,
		"MT02_TRUSTED_REPO="+trustedRepo,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		// Helper may exit nonzero on bootstrap error; still parse JSON if present.
		_ = err
	}
	var result mt02Result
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

func TestMT02BootstrapHelperProcess(t *testing.T) {
	if os.Getenv("MT02_HELPER") != "1" {
		return
	}
	cwd, _ := os.Getwd()
	res := mt02Result{Cwd: cwd}
	packet, err := Bootstrap(context.Background(), &BootstrapConfig{
		PackageID:         "V3-P001",
		Branch:            "v3-preparation",
		TrustedRepository: os.Getenv("MT02_TRUSTED_REPO"),
		TrustedUpstream:   "origin/v3-preparation",
		TargetTokens:      20000,
		WarningTokens:     16000,
		SessionID:         "sess-mt02",
		WriterID:          os.Getenv("MT02_WRITER_ID"),
		AttemptID:         os.Getenv("MT02_ATTEMPT_ID"),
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

// mt02AttemptRecordPath returns the root-anchored attempt record path.
func mt02AttemptRecordPath(repoRoot string) string {
	return filepath.Join(repoRoot, ".cwal", "attempts", mt02AttemptID+".json")
}

// TestMT02TrustedTargetValidationBeforeRegistration proves through the actual
// production bootstrap path in disposable fixtures that trusted-target
// validation happens before attempt registration: a validated trusted target
// permits registration, while substituted, missing or ambiguous identities
// block with no attempt write even when package, branch and upstream labels
// match.
func TestMT02TrustedTargetValidationBeforeRegistration(t *testing.T) {
	t.Run("configured_trusted_target_registers_after_validation", func(t *testing.T) {
		repoRoot := setupMT01Repo(t)

		res := runMT02BootstrapSubprocess(t, repoRoot, mt02AttemptID, mt02WriterID, "tamzrod/operation_cwal")
		if !res.OK {
			t.Fatalf("expected READY with matching trusted target: %s", res.Error)
		}
		if res.Packet.Repository != "tamzrod/operation_cwal" {
			t.Fatalf("packet repository = %q", res.Packet.Repository)
		}

		// Registration occurred only after identity validation passed.
		recordBytes, err := os.ReadFile(mt02AttemptRecordPath(repoRoot))
		if err != nil {
			t.Fatalf("attempt record missing after validated registration: %v", err)
		}
		var rec AttemptProvenance
		if err := json.Unmarshal(recordBytes, &rec); err != nil {
			t.Fatalf("unmarshal record: %v", err)
		}
		if rec.Repository != "tamzrod/operation_cwal" || rec.Branch != "v3-preparation" {
			t.Fatalf("record identity mismatch: repo=%q branch=%q", rec.Repository, rec.Branch)
		}
		if rec.AttemptID != mt02AttemptID || rec.WriterID != mt02WriterID {
			t.Fatalf("record attempt/writer mismatch: %+v", rec)
		}
	})

	negativeControls := []struct {
		name        string
		trustedRepo string
		mutate      func(t *testing.T, repoRoot string)
		wantReason  string
	}{
		{
			name:        "substituted_owner_blocked_no_attempt_write",
			trustedRepo: "evilowner/operation_cwal",
			wantReason:  "unexpected repository",
		},
		{
			name:        "substituted_repo_blocked_no_attempt_write",
			trustedRepo: "tamzrod/other_repo",
			wantReason:  "unexpected repository",
		},
		{
			name:        "malformed_trusted_target_blocked_no_attempt_write",
			trustedRepo: "tamzrod",
			wantReason:  "ambiguous configured trusted target",
		},
		{
			name:        "missing_identity_blocked_no_attempt_write",
			trustedRepo: "tamzrod/operation_cwal",
			mutate: func(t *testing.T, repoRoot string) {
				t.Helper()
				runGit(t, repoRoot, "remote", "remove", "origin")
			},
			wantReason: "failed to resolve repository identity",
		},
		{
			name:        "ambiguous_identity_blocked_no_attempt_write",
			trustedRepo: "tamzrod/operation_cwal",
			mutate: func(t *testing.T, repoRoot string) {
				t.Helper()
				runGit(t, repoRoot, "remote", "set-url", "origin", "https://example.com/group/sub/repo.git")
			},
			wantReason: "ambiguous remote URL",
		},
	}

	for _, tt := range negativeControls {
		t.Run(tt.name, func(t *testing.T) {
			repoRoot := setupMT01Repo(t)
			if tt.mutate != nil {
				tt.mutate(t, repoRoot)
			}

			res := runMT02BootstrapSubprocess(t, repoRoot, mt02AttemptID, mt02WriterID, tt.trustedRepo)
			if res.OK && res.Packet != nil && res.Packet.Status == "READY" {
				t.Fatalf("expected BLOCKED, got READY: %+v", res.Packet)
			}
			reason := res.Error + " " + packetReason(res.Packet)
			if !strings.Contains(reason, tt.wantReason) {
				t.Fatalf("reason %q does not contain %q", reason, tt.wantReason)
			}

			// No attempt write of any kind: the root store must not exist.
			if _, err := os.Stat(filepath.Join(repoRoot, ".cwal")); err == nil {
				t.Fatalf("attempt store created despite blocked trusted-target validation")
			}
			if _, err := os.Stat(mt02AttemptRecordPath(repoRoot)); err == nil {
				t.Fatalf("attempt record written despite blocked trusted-target validation")
			}
		})
	}
}