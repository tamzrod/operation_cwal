package v3

import "testing"

// TestEvaluateContextBudget_UnknownOperationalDoesNotInflateCapacity is the
// regression test for treating an unknown operational measurement as zero.
// Before the correction, operational=-1 project=10000 produced CombinedUsage
// 9999 and PhysicalCapacityRemaining 114001, inventing both a total and free
// headroom from unavailable data.
func TestEvaluateContextBudget_UnknownOperationalDoesNotInflateCapacity(t *testing.T) {
	config := DefaultContextAccountingConfig()

	accounting := EvaluateContextBudget(config, UnknownUsage, 10000)

	if accounting.OperationalStatus != "UNKNOWN" {
		t.Errorf("expected operational UNKNOWN, got %s", accounting.OperationalStatus)
	}
	if accounting.CombinedUsage != UnknownUsage {
		t.Errorf("expected UNKNOWN combined usage, got %d", accounting.CombinedUsage)
	}
	if accounting.PhysicalCapacityRemaining != UnknownUsage {
		t.Errorf("expected UNKNOWN physical capacity remaining, got %d",
			accounting.PhysicalCapacityRemaining)
	}
}

// TestEvaluateContextBudget_UnknownProjectDoesNotInflateCapacity covers the
// symmetric case where project attribution is unavailable.
func TestEvaluateContextBudget_UnknownProjectDoesNotInflateCapacity(t *testing.T) {
	config := DefaultContextAccountingConfig()

	accounting := EvaluateContextBudget(config, 4000, UnknownUsage)

	if accounting.ProjectStatus != "UNKNOWN" {
		t.Errorf("expected project UNKNOWN, got %s", accounting.ProjectStatus)
	}
	if accounting.CombinedUsage != UnknownUsage {
		t.Errorf("expected UNKNOWN combined usage, got %d", accounting.CombinedUsage)
	}
	if accounting.PhysicalCapacityRemaining != UnknownUsage {
		t.Errorf("expected UNKNOWN physical capacity remaining, got %d",
			accounting.PhysicalCapacityRemaining)
	}
}

// TestEvaluateContextBudget_BothUnknownNoFabricatedCapacity verifies the
// bootstrap default path, where extraction currently reports both categories
// as UNKNOWN. It must not claim negative usage or capacity above the limit.
func TestEvaluateContextBudget_BothUnknownNoFabricatedCapacity(t *testing.T) {
	config := DefaultContextAccountingConfig()

	accounting := EvaluateContextBudget(config, UnknownUsage, UnknownUsage)

	if accounting.CombinedUsage != UnknownUsage {
		t.Errorf("expected UNKNOWN combined usage, got %d", accounting.CombinedUsage)
	}
	if accounting.PhysicalCapacityRemaining != UnknownUsage {
		t.Errorf("expected UNKNOWN physical capacity remaining, got %d",
			accounting.PhysicalCapacityRemaining)
	}
	if accounting.PhysicalCapacityRemaining > CalculatePhysicalCapacity(config) {
		t.Errorf("unknown capacity must not exceed configured capacity: got %d > %d",
			accounting.PhysicalCapacityRemaining, CalculatePhysicalCapacity(config))
	}
}

// TestEvaluateContextBudget_KnownUsageStillComputed guards the measured path.
func TestEvaluateContextBudget_KnownUsageStillComputed(t *testing.T) {
	config := DefaultContextAccountingConfig()

	accounting := EvaluateContextBudget(config, 4000, 10000)

	if accounting.CombinedUsage != 14000 {
		t.Errorf("expected combined usage 14000, got %d", accounting.CombinedUsage)
	}
	expectedRemaining := CalculatePhysicalCapacity(config) - 14000
	if accounting.PhysicalCapacityRemaining != expectedRemaining {
		t.Errorf("expected remaining %d, got %d",
			expectedRemaining, accounting.PhysicalCapacityRemaining)
	}
}

// TestPhysicalCapacityInfo_UnverifiedIsExplicitUnknown verifies that the
// default placeholder model limit is not published as certified capacity.
func TestPhysicalCapacityInfo_UnverifiedIsExplicitUnknown(t *testing.T) {
	config := DefaultContextAccountingConfig()

	accounting := EvaluateContextBudget(config, UnknownUsage, UnknownUsage)
	info := accounting.GetPhysicalCapacityInfo(config)

	if info.Verified {
		t.Error("default capacity must not be marked verified")
	}
	if info.Status != "UNKNOWN" {
		t.Errorf("expected status UNKNOWN, got %s", info.Status)
	}
	if info.AvailableForUse != UnknownUsage {
		t.Errorf("expected UNKNOWN available capacity, got %d", info.AvailableForUse)
	}
}

// TestPhysicalCapacityInfo_VerifiedExposesComputedHeadroom verifies the
// certified path still reports computed availability.
func TestPhysicalCapacityInfo_VerifiedExposesComputedHeadroom(t *testing.T) {
	config := DefaultContextAccountingConfig()
	config.PhysicalCapacityVerified = true

	accounting := EvaluateContextBudget(config, 4000, 10000)
	info := accounting.GetPhysicalCapacityInfo(config)

	if !info.Verified {
		t.Error("expected verified capacity")
	}
	if info.Status != "VERIFIED" {
		t.Errorf("expected status VERIFIED, got %s", info.Status)
	}
	if info.AvailableForUse != CalculatePhysicalCapacity(config) {
		t.Errorf("expected available %d, got %d",
			CalculatePhysicalCapacity(config), info.AvailableForUse)
	}
}
