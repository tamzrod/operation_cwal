package v3

import (
	"context"
	"testing"
)

// TestNewBootstrapContextAccountingConfigUsesConfiguredBudget verifies that the
// separate project budget is derived from the bootstrap configuration. Before
// the correction, Phase 6 always used DefaultContextAccountingConfig, so a
// custom target was never validated or reported against the values the caller
// supplied.
func TestNewBootstrapContextAccountingConfigUsesConfiguredBudget(t *testing.T) {
	config := &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
		PackageID:     "V3-P001",
		TargetTokens:  32000,
		WarningTokens: 24000,
	}

	contextConfig := newBootstrapContextAccountingConfig(config)

	if contextConfig.ProjectTargetTokens != 32000 {
		t.Errorf("project target = %d, want 32000", contextConfig.ProjectTargetTokens)
	}
	if contextConfig.ProjectWarningTokens != 24000 {
		t.Errorf("project warning = %d, want 24000", contextConfig.ProjectWarningTokens)
	}

	defaults := DefaultContextAccountingConfig()
	if contextConfig.OperationalTargetTokens != defaults.OperationalTargetTokens {
		t.Errorf("operational target = %d, want default %d",
			contextConfig.OperationalTargetTokens, defaults.OperationalTargetTokens)
	}
	if contextConfig.OperationalWarningTokens != defaults.OperationalWarningTokens {
		t.Errorf("operational warning = %d, want default %d",
			contextConfig.OperationalWarningTokens, defaults.OperationalWarningTokens)
	}
	if contextConfig.PhysicalCapacityVerified {
		t.Error("bootstrap capacity must remain unverified until measured")
	}
}

// TestValidateBootstrapBudgets_UnverifiedCapacityDoesNotGate is the regression
// test for using the placeholder model limit as an enforcement bound. With the
// default 128000/4000 placeholder, a configured 200000-token project budget has
// a combined 208000 tokens and used to be rejected as incoherent even though
// physical capacity is explicitly UNKNOWN (CP90).
func TestValidateBootstrapBudgets_UnverifiedCapacityDoesNotGate(t *testing.T) {
	config := DefaultContextAccountingConfig()
	config.ProjectTargetTokens = 200000
	config.ProjectWarningTokens = 160000

	if err := ValidateBootstrapBudgets(config); err != nil {
		t.Fatalf("unverified capacity must not gate configured budget: %v", err)
	}

	combined := config.OperationalTargetTokens + config.ProjectTargetTokens
	if combined <= CalculatePhysicalCapacity(config) {
		t.Fatalf("test premise invalid: combined %d does not exceed placeholder capacity %d",
			combined, CalculatePhysicalCapacity(config))
	}
}

// TestValidateBootstrapBudgets_VerifiedCapacityGates verifies that a measured
// capacity is still enforced: unknown capacity is not a gate, but known
// capacity is.
func TestValidateBootstrapBudgets_VerifiedCapacityGates(t *testing.T) {
	config := DefaultContextAccountingConfig()
	config.ProjectTargetTokens = 200000
	config.ProjectWarningTokens = 160000
	config.PhysicalCapacityVerified = true

	if err := ValidateBootstrapBudgets(config); err == nil {
		t.Fatal("verified capacity must reject a combined budget that exceeds it")
	}
}

// TestBootstrapFixtureLargeConfiguredBudgetUnknownCapacity runs the production
// bootstrap path with a configured project budget above the unverified
// placeholder capacity. It must reach READY, carry the configured project
// thresholds, and keep physical capacity explicit UNKNOWN rather than blocking
// on or certifying a fabricated limit.
func TestBootstrapFixtureLargeConfiguredBudgetUnknownCapacity(t *testing.T) {
	runner, _ := newReadyBootstrapFixture(t)

	config := fixtureBootstrapConfig()
	config.TargetTokens = 200000
	config.WarningTokens = 160000

	packet, err := bootstrapWithRunner(context.Background(), config, runner)
	if err != nil {
		t.Fatalf("bootstrapWithRunner failed: %v", err)
	}
	if packet.Status != "READY" {
		t.Fatalf("status = %q, reason = %q", packet.Status, packet.Reason)
	}

	if packet.ProjectBudget.TargetTokens != 200000 || packet.ProjectBudget.WarningTokens != 160000 {
		t.Errorf("project budget targets not carried from config: %+v", packet.ProjectBudget)
	}
	if packet.ProjectBudget.Status != "UNKNOWN" || packet.ProjectBudget.CurrentUsage != UnknownUsage {
		t.Errorf("unavailable telemetry must be explicit UNKNOWN: %+v", packet.ProjectBudget)
	}
	if packet.PhysicalCapacity.Verified {
		t.Error("unverified capacity must not be reported as verified")
	}
	if packet.PhysicalCapacity.Status != "UNKNOWN" || packet.PhysicalCapacity.AvailableForUse != UnknownUsage {
		t.Errorf("unverified capacity must be explicit UNKNOWN: %+v", packet.PhysicalCapacity)
	}
}
