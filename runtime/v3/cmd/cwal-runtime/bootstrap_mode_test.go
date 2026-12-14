package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// withStubbedBootstrap replaces the bootstrap call seam for one test and
// returns the configuration the CLI passed to it.
func withStubbedBootstrap(t *testing.T, packet *v3.BootstrapPacket, callErr error) *v3.BootstrapConfig {
	t.Helper()

	original := bootstrapCall
	t.Cleanup(func() { bootstrapCall = original })

	captured := &v3.BootstrapConfig{}
	bootstrapCall = func(_ context.Context, config *v3.BootstrapConfig) (*v3.BootstrapPacket, error) {
		if config != nil {
			*captured = *config
		}
		return packet, callErr
	}

	return captured
}

func bootstrapModeConfig() *RuntimeConfig {
	return &RuntimeConfig{
		PackageID:       "V3-P001",
		Branch:          "v3-preparation",
		TrustedUpstream: "origin/v3-preparation",
		TargetTokens:    20000,
		WarningTokens:   16000,
		SessionID:       "ses_test",
	}
}

// TestRunBootstrapModeReady verifies the single-call entry point prints the
// packet and maps the runtime configuration without extra analysis.
func TestRunBootstrapModeReady(t *testing.T) {
	packet := &v3.BootstrapPacket{
		Status:     "READY",
		Repository: "tamzrod/operation_cwal",
		Branch:     "v3-preparation",
	}
	captured := withStubbedBootstrap(t, packet, nil)

	var out bytes.Buffer
	if err := runBootstrapMode(bootstrapModeConfig(), &out); err != nil {
		t.Fatalf("runBootstrapMode failed: %v", err)
	}

	if captured.PackageID != "V3-P001" ||
		captured.Branch != "v3-preparation" ||
		captured.TrustedUpstream != "origin/v3-preparation" ||
		captured.TargetTokens != 20000 ||
		captured.WarningTokens != 16000 ||
		captured.SessionID != "ses_test" {
		t.Errorf("bootstrap config not mapped from runtime config: %+v", captured)
	}

	var decoded v3.BootstrapPacket
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out.String())
	}
	if decoded.Status != "READY" || decoded.Repository != "tamzrod/operation_cwal" {
		t.Errorf("unexpected packet output: %+v", decoded)
	}
}

// TestRunBootstrapModeBlocked verifies a BLOCKED packet is still printed and
// reported as an error carrying the precise reason.
func TestRunBootstrapModeBlocked(t *testing.T) {
	packet := &v3.BootstrapPacket{
		Status: "BLOCKED",
		Reason: "working tree is dirty",
	}
	withStubbedBootstrap(t, packet, nil)

	var out bytes.Buffer
	err := runBootstrapMode(bootstrapModeConfig(), &out)
	if err == nil {
		t.Fatal("expected BLOCKED status to return an error")
	}
	if !strings.Contains(err.Error(), "working tree is dirty") {
		t.Errorf("error %q does not carry the blocker reason", err)
	}
	if !strings.Contains(out.String(), `"status": "BLOCKED"`) {
		t.Errorf("BLOCKED packet not printed: %s", out.String())
	}
}

// TestRunBootstrapModeCallError verifies a bootstrap call failure produces no
// packet output and a wrapped error.
func TestRunBootstrapModeCallError(t *testing.T) {
	withStubbedBootstrap(t, nil, errors.New("git unavailable"))

	var out bytes.Buffer
	err := runBootstrapMode(bootstrapModeConfig(), &out)
	if err == nil || !strings.Contains(err.Error(), "git unavailable") {
		t.Fatalf("expected wrapped call error, got %v", err)
	}
	if out.Len() != 0 {
		t.Errorf("no packet should be printed on call error: %s", out.String())
	}
}

// TestRunBootstrapModeNilPacket verifies a nil packet without an error is
// treated as a failure rather than silently succeeding.
func TestRunBootstrapModeNilPacket(t *testing.T) {
	withStubbedBootstrap(t, nil, nil)

	var out bytes.Buffer
	err := runBootstrapMode(bootstrapModeConfig(), &out)
	if err == nil || !strings.Contains(err.Error(), "no packet") {
		t.Fatalf("expected nil-packet error, got %v", err)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}

// TestRunBootstrapModeWriteError verifies an unwritable output stream is not
// reported as a successful bootstrap.
func TestRunBootstrapModeWriteError(t *testing.T) {
	withStubbedBootstrap(t, &v3.BootstrapPacket{Status: "READY"}, nil)

	err := runBootstrapMode(bootstrapModeConfig(), failingWriter{})
	if err == nil || !strings.Contains(err.Error(), "failed to write bootstrap packet") {
		t.Fatalf("expected write error, got %v", err)
	}
}
