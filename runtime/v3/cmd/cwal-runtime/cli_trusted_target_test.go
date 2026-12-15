package main

import "testing"

// TestCLIBootstrapTrustedRepositoryMapping verifies the trusted owner/repository
// target flows from CLI configuration into the bootstrap contract so trusted
// target validation is reachable through the production entry path.
func TestCLIBootstrapTrustedRepositoryMapping(t *testing.T) {
	config := &RuntimeConfig{
		PackageID:         "V3-P001",
		Branch:            "v3-preparation",
		TrustedRepository: "tamzrod/operation_cwal",
		TrustedUpstream:   "origin/v3-preparation",
		TargetTokens:      20000,
		WarningTokens:     16000,
	}

	bootstrapConfig := bootstrapConfigFromRuntime(config)
	if bootstrapConfig == nil {
		t.Fatalf("bootstrapConfigFromRuntime returned nil")
	}
	if bootstrapConfig.TrustedRepository != "tamzrod/operation_cwal" {
		t.Errorf("TrustedRepository not mapped: got %q", bootstrapConfig.TrustedRepository)
	}

	// Empty trusted repository stays unconstrained rather than inventing a target.
	config.TrustedRepository = ""
	if got := bootstrapConfigFromRuntime(config).TrustedRepository; got != "" {
		t.Errorf("expected empty TrustedRepository to stay empty, got %q", got)
	}
}