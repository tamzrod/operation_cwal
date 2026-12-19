package v3

import (
	"testing"
)

// TestDefaultContextAccountingConfig tests that default config has reasonable values.
func TestDefaultContextAccountingConfig(t *testing.T) {
	config := DefaultContextAccountingConfig()
	
	if config.OperationalTargetTokens <= 0 {
		t.Errorf("OperationalTargetTokens should be positive, got %d", config.OperationalTargetTokens)
	}
	
	if config.ProjectTargetTokens != 20000 {
		t.Errorf("ProjectTargetTokens should be 20000 per owner clarification, got %d", config.ProjectTargetTokens)
	}
	
	if config.ProjectWarningTokens != 16000 {
		t.Errorf("ProjectWarningTokens should be 16000 per owner clarification, got %d", config.ProjectWarningTokens)
	}
	
	if config.ModelLimit <= 0 {
		t.Errorf("ModelLimit should be positive, got %d", config.ModelLimit)
	}
	
	if config.GenerationReserve < 0 {
		t.Errorf("GenerationReserve cannot be negative, got %d", config.GenerationReserve)
	}
}

// TestValidateBootstrapBudgets_ValidConfig tests that valid configuration passes validation.
func TestValidateBootstrapBudgets_ValidConfig(t *testing.T) {
	config := DefaultContextAccountingConfig()
	
	err := ValidateBootstrapBudgets(config)
	if err != nil {
		t.Errorf("ValidateBootstrapBudgets() failed for valid config: %v", err)
	}
}

// TestValidateBootstrapBudgets_InvalidOperationalTarget tests invalid operational target detection.
func TestValidateBootstrapBudgets_InvalidOperationalTarget(t *testing.T) {
	config := DefaultContextAccountingConfig()
	config.OperationalTargetTokens = 0
	
	err := ValidateBootstrapBudgets(config)
	if err == nil {
		t.Error("ValidateBootstrapBudgets() should have failed for zero operational target")
	}
}

// TestValidateBootstrapBudgets_InvalidOperationalWarning tests invalid operational warning detection.
func TestValidateBootstrapBudgets_InvalidOperationalWarning(t *testing.T) {
	config := DefaultContextAccountingConfig()
	config.OperationalWarningTokens = config.OperationalTargetTokens // Warning >= target
	
	err := ValidateBootstrapBudgets(config)
	if err == nil {
		t.Error("ValidateBootstrapBudgets() should have failed for warning >= target")
	}
}

// TestValidateBootstrapBudgets_InvalidProjectTarget tests invalid project target detection.
func TestValidateBootstrapBudgets_InvalidProjectTarget(t *testing.T) {
	config := DefaultContextAccountingConfig()
	config.ProjectTargetTokens = -1
	
	err := ValidateBootstrapBudgets(config)
	if err == nil {
		t.Error("ValidateBootstrapBudgets() should have failed for negative project target")
	}
}

// TestValidateBootstrapBudgets_InvalidModelLimit tests invalid model limit detection.
func TestValidateBootstrapBudgets_InvalidModelLimit(t *testing.T) {
	config := DefaultContextAccountingConfig()
	config.ModelLimit = 0
	
	err := ValidateBootstrapBudgets(config)
	if err == nil {
		t.Error("ValidateBootstrapBudgets() should have failed for zero model limit")
	}
}

// TestValidateBootstrapBudgets_NegativeGenerationReserve tests negative reserve detection.
func TestValidateBootstrapBudgets_NegativeGenerationReserve(t *testing.T) {
	config := DefaultContextAccountingConfig()
	config.GenerationReserve = -100
	
	err := ValidateBootstrapBudgets(config)
	if err == nil {
		t.Error("ValidateBootstrapBudgets() should have failed for negative generation reserve")
	}
}

// TestCalculatePhysicalCapacity tests physical capacity calculation.
func TestCalculatePhysicalCapacity(t *testing.T) {
	tests := []struct {
		name              string
		modelLimit        int
		generationReserve int
		expected          int
	}{
		{
			name:              "normal case",
			modelLimit:        128000,
			generationReserve: 4000,
			expected:          124000,
		},
		{
			name:              "zero reserve",
			modelLimit:        100000,
			generationReserve: 0,
			expected:          100000,
		},
		{
			name:              "reserve exceeds limit",
			modelLimit:        10000,
			generationReserve: 15000,
			expected:          0,
		},
		{
			name:              "zero model limit",
			modelLimit:        0,
			generationReserve: 1000,
			expected:          0,
		},
	}
	
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := &ContextAccountingConfig{
				ModelLimit:        tt.modelLimit,
				GenerationReserve: tt.generationReserve,
			}
			
			result := CalculatePhysicalCapacity(config)
			if result != tt.expected {
				t.Errorf("CalculatePhysicalCapacity() = %d, expected %d", result, tt.expected)
			}
		})
	}
}

// TestValidateCombinedCapacity tests combined capacity validation.
func TestValidateCombinedCapacity(t *testing.T) {
	tests := []struct {
		name        string
		config      *ContextAccountingConfig
		shouldPass  bool
	}{
		{
			name: "fits within capacity",
			config: &ContextAccountingConfig{
				OperationalTargetTokens: 8000,
				ProjectTargetTokens:     20000,
				ModelLimit:              128000,
				GenerationReserve:       4000,
			},
			shouldPass: true,
		},
		{
			name: "exceeds capacity",
			config: &ContextAccountingConfig{
				OperationalTargetTokens: 80000,
				ProjectTargetTokens:     60000,
				ModelLimit:              128000,
				GenerationReserve:       4000,
			},
			shouldPass: false,
		},
	}
	
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateCombinedCapacity(tt.config)
			
			if tt.shouldPass && err != nil {
				t.Errorf("ValidateCombinedCapacity() should have passed: %v", err)
			}
			
			if !tt.shouldPass && err == nil {
				t.Error("ValidateCombinedCapacity() should have failed")
			}
		})
	}
}

// TestEvaluateContextBudget_WithinBudget tests within-budget evaluation.
func TestEvaluateContextBudget_WithinBudget(t *testing.T) {
	config := DefaultContextAccountingConfig()
	
	accounting := EvaluateContextBudget(config, 4000, 10000)
	
	if accounting.OperationalStatus != "WITHIN_BUDGET" {
		t.Errorf("Expected operational WITHIN_BUDGET, got %s", accounting.OperationalStatus)
	}
	
	if accounting.ProjectStatus != "WITHIN_BUDGET" {
		t.Errorf("Expected project WITHIN_BUDGET, got %s", accounting.ProjectStatus)
	}
	
	if accounting.CombinedUsage != 14000 {
		t.Errorf("Expected combined usage 14000, got %d", accounting.CombinedUsage)
	}
}

// TestEvaluateContextBudget_Warning tests warning threshold evaluation.
func TestEvaluateContextBudget_Warning(t *testing.T) {
	config := DefaultContextAccountingConfig()
	
	accounting := EvaluateContextBudget(config, 7000, 17000)
	
	if accounting.OperationalStatus != "WARNING" {
		t.Errorf("Expected operational WARNING, got %s", accounting.OperationalStatus)
	}
	
	if accounting.ProjectStatus != "WARNING" {
		t.Errorf("Expected project WARNING, got %s", accounting.ProjectStatus)
	}
}

// TestEvaluateContextBudget_Tripped tests trip threshold evaluation.
func TestEvaluateContextBudget_Tripped(t *testing.T) {
	config := DefaultContextAccountingConfig()
	
	accounting := EvaluateContextBudget(config, 9000, 21000)
	
	if accounting.OperationalStatus != "TRIPPED" {
		t.Errorf("Expected operational TRIPPED, got %s", accounting.OperationalStatus)
	}
	
	if accounting.ProjectStatus != "TRIPPED" {
		t.Errorf("Expected project TRIPPED, got %s", accounting.ProjectStatus)
	}
}

// TestEvaluateContextBudget_Unknown tests unknown usage evaluation.
func TestEvaluateContextBudget_Unknown(t *testing.T) {
	config := DefaultContextAccountingConfig()
	
	accounting := EvaluateContextBudget(config, -1, -1)
	
	if accounting.OperationalStatus != "UNKNOWN" {
		t.Errorf("Expected operational UNKNOWN, got %s", accounting.OperationalStatus)
	}
	
	if accounting.ProjectStatus != "UNKNOWN" {
		t.Errorf("Expected project UNKNOWN, got %s", accounting.ProjectStatus)
	}
}

// TestEvaluateContextBudget_PhysicalCapacity tests physical capacity remaining calculation.
func TestEvaluateContextBudget_PhysicalCapacity(t *testing.T) {
	config := DefaultContextAccountingConfig()
	
	accounting := EvaluateContextBudget(config, 4000, 10000)
	
	physicalAvailable := CalculatePhysicalCapacity(config)
	expectedRemaining := physicalAvailable - 14000
	
	if accounting.PhysicalCapacityRemaining != expectedRemaining {
		t.Errorf("Expected physical capacity remaining %d, got %d", 
			expectedRemaining, accounting.PhysicalCapacityRemaining)
	}
}

// TestContextAccounting_GetOperationalBudgetInfo tests conversion to BudgetInfo.
func TestContextAccounting_GetOperationalBudgetInfo(t *testing.T) {
	config := DefaultContextAccountingConfig()
	accounting := EvaluateContextBudget(config, 4000, 10000)
	
	budgetInfo := accounting.GetOperationalBudgetInfo(config)
	
	if budgetInfo.TargetTokens != config.OperationalTargetTokens {
		t.Errorf("Expected target %d, got %d", config.OperationalTargetTokens, budgetInfo.TargetTokens)
	}
	
	if budgetInfo.WarningTokens != config.OperationalWarningTokens {
		t.Errorf("Expected warning %d, got %d", config.OperationalWarningTokens, budgetInfo.WarningTokens)
	}
	
	if budgetInfo.CurrentUsage != 4000 {
		t.Errorf("Expected usage 4000, got %d", budgetInfo.CurrentUsage)
	}
	
	if budgetInfo.Status != "WITHIN_BUDGET" {
		t.Errorf("Expected status WITHIN_BUDGET, got %s", budgetInfo.Status)
	}
}

// TestContextAccounting_GetPhysicalCapacityInfo tests conversion to CapacityInfo.
func TestContextAccounting_GetPhysicalCapacityInfo(t *testing.T) {
	config := DefaultContextAccountingConfig()
	config.PhysicalCapacityVerified = true
	accounting := EvaluateContextBudget(config, 4000, 10000)
	
	capacityInfo := accounting.GetPhysicalCapacityInfo(config)
	
	if capacityInfo.ModelLimit != config.ModelLimit {
		t.Errorf("Expected model limit %d, got %d", config.ModelLimit, capacityInfo.ModelLimit)
	}
	
	if capacityInfo.GenerationReserve != config.GenerationReserve {
		t.Errorf("Expected generation reserve %d, got %d", config.GenerationReserve, capacityInfo.GenerationReserve)
	}
	
	expectedAvailable := CalculatePhysicalCapacity(config)
	if capacityInfo.AvailableForUse != expectedAvailable {
		t.Errorf("Expected available %d, got %d", expectedAvailable, capacityInfo.AvailableForUse)
	}
	
	if !capacityInfo.Verified {
		t.Error("Expected verified capacity info")
	}
	
	if capacityInfo.Status != "VERIFIED" {
		t.Errorf("Expected status VERIFIED, got %s", capacityInfo.Status)
	}
}

// TestDifferentOperationalSizes tests that project warning/trip behavior remains correct
// with different operational sizes (per task acceptance criteria).
func TestDifferentOperationalSizes(t *testing.T) {
	tests := []struct {
		name                  string
		operationalTarget     int
		operationalWarning    int
		projectUsage          int
		expectedProjectStatus string
	}{
		{
			name:                  "small operational budget",
			operationalTarget:     4000,
			operationalWarning:    3200,
			projectUsage:          17000,
			expectedProjectStatus: "WARNING",
		},
		{
			name:                  "large operational budget",
			operationalTarget:     16000,
			operationalWarning:    12800,
			projectUsage:          17000,
			expectedProjectStatus: "WARNING",
		},
		{
			name:                  "project tripped with small operational",
			operationalTarget:     4000,
			operationalWarning:    3200,
			projectUsage:          21000,
			expectedProjectStatus: "TRIPPED",
		},
	}
	
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := &ContextAccountingConfig{
				OperationalTargetTokens:  tt.operationalTarget,
				OperationalWarningTokens: tt.operationalWarning,
				ProjectTargetTokens:      20000,
				ProjectWarningTokens:     16000,
				ModelLimit:               128000,
				GenerationReserve:        4000,
			}
			
			accounting := EvaluateContextBudget(config, tt.operationalTarget/2, tt.projectUsage)
			
			if accounting.ProjectStatus != tt.expectedProjectStatus {
				t.Errorf("Expected project status %s, got %s", 
					tt.expectedProjectStatus, accounting.ProjectStatus)
			}
		})
	}
}

// TestMissingAttribution tests behavior when attribution is unknown.
func TestMissingAttribution(t *testing.T) {
	config := DefaultContextAccountingConfig()
	config.AttributionMode = AttributionUnknown
	
	accounting := EvaluateContextBudget(config, -1, -1)
	
	if accounting.AttributionMode != AttributionUnknown {
		t.Errorf("Expected AttributionUnknown, got %v", accounting.AttributionMode)
	}
	
	if accounting.OperationalStatus != "UNKNOWN" {
		t.Errorf("Expected operational UNKNOWN when attribution missing, got %s", accounting.OperationalStatus)
	}
	
	if accounting.ProjectStatus != "UNKNOWN" {
		t.Errorf("Expected project UNKNOWN when attribution missing, got %s", accounting.ProjectStatus)
	}
}

// TestPhysicalCapacityExhaustion tests behavior when physical capacity is exhausted.
func TestPhysicalCapacityExhaustion(t *testing.T) {
	config := &ContextAccountingConfig{
		OperationalTargetTokens:  8000,
		OperationalWarningTokens: 6400,
		ProjectTargetTokens:     20000,
		ProjectWarningTokens:     16000,
		ModelLimit:               30000, // Small model limit
		GenerationReserve:        2000,
	}
	
	// Combined budget (28000) equals physical capacity (28000) - this is allowed
	err := ValidateCombinedCapacity(config)
	if err != nil {
		t.Errorf("ValidateCombinedCapacity() should pass when combined budget equals capacity: %v", err)
	}
	
	// Test with usage that exceeds capacity
	config.ProjectTargetTokens = 25000 // Now combined is 33000 > 28000
	err = ValidateCombinedCapacity(config)
	if err == nil {
		t.Error("ValidateCombinedCapacity() should have failed when combined budget exceeds capacity")
	}
	
	// Test with usage that exhausts capacity
	config.ProjectTargetTokens = 20000 // Reset to 28000 total
	accounting := EvaluateContextBudget(config, 10000, 20000) // Usage is 30000 > 28000 available
	
	if accounting.PhysicalCapacityRemaining >= 0 {
		t.Errorf("Expected negative physical capacity remaining when exhausted, got %d", 
			accounting.PhysicalCapacityRemaining)
	}
}