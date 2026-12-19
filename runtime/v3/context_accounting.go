package v3

import (
	"fmt"
)

// ContextAccountingConfig holds configuration for separate operational and project context budgets.
type ContextAccountingConfig struct {
	// Operational context budget (reusable CWAL principles, authority, execution methodology)
	OperationalTargetTokens  int
	OperationalWarningTokens int
	
	// Project context budget (project-specific task, architecture, source, documents)
	ProjectTargetTokens  int
	ProjectWarningTokens int
	
	// Physical capacity constraints
	ModelLimit        int // Model/engine limit (certified only when PhysicalCapacityVerified)
	GenerationReserve int // Reserve for generation
	
	// PhysicalCapacityVerified records whether ModelLimit and GenerationReserve
	// were verified against the actual engine. Unverified values are planning
	// placeholders and must not be reported as certified capacity.
	PhysicalCapacityVerified bool
	
	// Attribution mode
	AttributionMode AttributionMode
}

// AttributionMode defines how context tokens are attributed to operational vs project.
type AttributionMode int

const (
	// AttributionUnknown means we cannot attribute tokens to specific categories
	AttributionUnknown AttributionMode = iota
	
	// AttributionMeasured means we have actual measurements from prompt assembly
	AttributionMeasured
	
	// AttributionEstimated means we use conservative estimates
	AttributionEstimated
)

// UnknownUsage is the sentinel used when a token measurement is unavailable.
// It is never treated as zero: unknown attribution must not be silently
// converted into a measured combined usage or free physical capacity.
const UnknownUsage = -1

// ContextAccounting holds the actual accounting state for operational and project context.
type ContextAccounting struct {
	// Operational context usage
	OperationalUsage int
	OperationalStatus string // "WITHIN_BUDGET", "WARNING", "TRIPPED", "UNKNOWN"
	
	// Project context usage
	ProjectUsage int
	ProjectStatus string // "WITHIN_BUDGET", "WARNING", "TRIPPED", "UNKNOWN"
	
	// Combined physical capacity. Both fields are UnknownUsage when either
	// category is unknown, because a partial sum is not a verified total.
	CombinedUsage int
	PhysicalCapacityRemaining int
	
	// Attribution quality
	AttributionMode AttributionMode
	AttributionEvidence string // Description of how attribution was determined
}

// DefaultContextAccountingConfig returns a reasonable default configuration.
// These values should be verified against actual model limits and measured usage.
func DefaultContextAccountingConfig() *ContextAccountingConfig {
	return &ContextAccountingConfig{
		// Operational context: conservative estimate based on CWAL principles,
		// authority records, execution methodology, and ICC navigation overhead.
		// This should be measured in production and refined.
		OperationalTargetTokens:  8000,   // Conservative operational budget
		OperationalWarningTokens: 6400,   // 80% of target
		
		// Project context: the 20K target from owner clarification
		ProjectTargetTokens:  20000,
		ProjectWarningTokens: 16000,
		
		// Physical capacity: these must be verified against actual model limits
		// For now, use conservative values that should be updated with real measurements
		ModelLimit:        128000, // Conservative estimate; verify against actual model
		GenerationReserve: 4000,   // Reserve for generation
		
		AttributionMode: AttributionUnknown, // Cannot attribute without measurement
	}
}

// CalculatePhysicalCapacity computes the available physical capacity after reserves.
func CalculatePhysicalCapacity(config *ContextAccountingConfig) int {
	if config.ModelLimit <= 0 {
		return 0
	}
	
	available := config.ModelLimit - config.GenerationReserve
	if available < 0 {
		return 0
	}
	
	return available
}

// ValidateCombinedCapacity checks if operational + project budgets fit within physical capacity.
func ValidateCombinedCapacity(config *ContextAccountingConfig) error {
	operationalPlusProject := config.OperationalTargetTokens + config.ProjectTargetTokens
	physicalAvailable := CalculatePhysicalCapacity(config)
	
	if operationalPlusProject > physicalAvailable {
		return fmt.Errorf("combined budget %d exceeds physical capacity %d (model limit %d - reserve %d)",
			operationalPlusProject, physicalAvailable, config.ModelLimit, config.GenerationReserve)
	}
	
	return nil
}

// EvaluateContextBudget evaluates the context budget accounting and returns the current state.
func EvaluateContextBudget(config *ContextAccountingConfig, operationalUsage, projectUsage int) *ContextAccounting {
	accounting := &ContextAccounting{
		OperationalUsage:  operationalUsage,
		ProjectUsage:      projectUsage,
		CombinedUsage:     UnknownUsage,
		AttributionMode:   config.AttributionMode,
	}
	
	// Evaluate operational budget
	if operationalUsage < 0 {
		accounting.OperationalStatus = "UNKNOWN"
	} else if operationalUsage >= config.OperationalTargetTokens {
		accounting.OperationalStatus = "TRIPPED"
	} else if operationalUsage >= config.OperationalWarningTokens {
		accounting.OperationalStatus = "WARNING"
	} else {
		accounting.OperationalStatus = "WITHIN_BUDGET"
	}
	
	// Evaluate project budget
	if projectUsage < 0 {
		accounting.ProjectStatus = "UNKNOWN"
	} else if projectUsage >= config.ProjectTargetTokens {
		accounting.ProjectStatus = "TRIPPED"
	} else if projectUsage >= config.ProjectWarningTokens {
		accounting.ProjectStatus = "WARNING"
	} else {
		accounting.ProjectStatus = "WITHIN_BUDGET"
	}
	
	// Evaluate combined physical capacity. A partial sum would understate usage
	// and inflate remaining capacity, so unknown categories must remain unknown.
	if operationalUsage < 0 || projectUsage < 0 {
		accounting.CombinedUsage = UnknownUsage
		accounting.PhysicalCapacityRemaining = UnknownUsage
	} else {
		physicalAvailable := CalculatePhysicalCapacity(config)
		accounting.CombinedUsage = operationalUsage + projectUsage
		accounting.PhysicalCapacityRemaining = physicalAvailable - accounting.CombinedUsage
	}
	
	return accounting
}

// GetBootstrapBudgetInfo converts ContextAccounting to BudgetInfo for bootstrap packet.
func (ca *ContextAccounting) GetOperationalBudgetInfo(config *ContextAccountingConfig) BudgetInfo {
	return BudgetInfo{
		TargetTokens:  config.OperationalTargetTokens,
		WarningTokens: config.OperationalWarningTokens,
		CurrentUsage:  ca.OperationalUsage,
		Status:        ca.OperationalStatus,
	}
}

// GetBootstrapCapacityInfo converts ContextAccounting to CapacityInfo for bootstrap packet.
// Unverified capacity is reported as explicit UNKNOWN rather than certified headroom.
func (ca *ContextAccounting) GetPhysicalCapacityInfo(config *ContextAccountingConfig) CapacityInfo {
	info := CapacityInfo{
		ModelLimit:        config.ModelLimit,
		GenerationReserve: config.GenerationReserve,
		Verified:          config.PhysicalCapacityVerified,
		Status:            "UNKNOWN",
		AvailableForUse:   UnknownUsage,
	}
	
	if config.PhysicalCapacityVerified {
		info.Status = "VERIFIED"
		info.AvailableForUse = CalculatePhysicalCapacity(config)
	}
	
	return info
}

// ValidateBootstrapBudgets validates that bootstrap budgets are coherent. The
// combined physical capacity check applies only to verified capacity: an
// unverified model limit is a planning placeholder (CP90), so using it to
// reject a configured budget would turn unknown evidence into an enforcement
// bound.
func ValidateBootstrapBudgets(config *ContextAccountingConfig) error {
	if config.OperationalTargetTokens <= 0 {
		return fmt.Errorf("operational target tokens must be positive, got %d", config.OperationalTargetTokens)
	}
	
	if config.OperationalWarningTokens <= 0 || config.OperationalWarningTokens >= config.OperationalTargetTokens {
		return fmt.Errorf("operational warning tokens must be positive and less than target: warning=%d, target=%d",
			config.OperationalWarningTokens, config.OperationalTargetTokens)
	}
	
	if config.ProjectTargetTokens <= 0 {
		return fmt.Errorf("project target tokens must be positive, got %d", config.ProjectTargetTokens)
	}
	
	if config.ProjectWarningTokens <= 0 || config.ProjectWarningTokens >= config.ProjectTargetTokens {
		return fmt.Errorf("project warning tokens must be positive and less than target: warning=%d, target=%d",
			config.ProjectWarningTokens, config.ProjectTargetTokens)
	}
	
	if config.ModelLimit <= 0 {
		return fmt.Errorf("model limit must be positive, got %d", config.ModelLimit)
	}
	
	if config.GenerationReserve < 0 {
		return fmt.Errorf("generation reserve cannot be negative, got %d", config.GenerationReserve)
	}
	
	if !config.PhysicalCapacityVerified {
		// Capacity is unknown; coherence has been validated above and an
		// unverified placeholder must not gate a configured budget.
		return nil
	}
	
	return ValidateCombinedCapacity(config)
}