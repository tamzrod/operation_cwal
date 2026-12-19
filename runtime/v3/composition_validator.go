package v3

import (
	"fmt"
	"strings"
)

// CompositionValidationResult represents the outcome of validating working-set
// composition against OpenCode's request composition model.
type CompositionValidationResult struct {
	// Valid indicates whether the composition is valid according to OpenCode's model.
	Valid bool `json:"valid"`
	
	// InstructionOrderingValid indicates whether instruction ordering respects
	// OpenCode's cache-friendly stable-to-volatile strategy.
	InstructionOrderingValid bool `json:"instruction_ordering_valid"`
	
	// HistoryConsistent indicates whether working-set message deltas match
	// expected history changes.
	HistoryConsistent bool `json:"history_consistent"`
	
	// UnsupportedOperations lists operations that OpenCode does not support.
	UnsupportedOperations []string `json:"unsupported_operations,omitempty"`
	
	// Warnings lists non-blocking issues found during validation.
	Warnings []string `json:"warnings,omitempty"`
	
	// Errors lists blocking issues that prevent valid composition.
	Errors []string `json:"errors,omitempty"`
}

// CompositionValidator validates working-set composition against OpenCode v2.2.5
// request composition capabilities.
type CompositionValidator struct {
	// supportedInstructionTypes lists entry types that OpenCode supports.
	supportedInstructionTypes map[WorkingSetEntryType]bool
	
	// unsupportedOperations lists operations that are explicitly not supported.
	unsupportedOperations map[string]string
}

// NewCompositionValidator creates a validator for OpenCode v2.2.5 composition.
func NewCompositionValidator() *CompositionValidator {
	return &CompositionValidator{
		supportedInstructionTypes: map[WorkingSetEntryType]bool{
			EntryTypeICCNode:    true,
			EntryTypeSourceBlock: true,
			EntryTypeDocument:   true,
			EntryTypeWorkflow:   true,
		},
		unsupportedOperations: map[string]string{
			"kv_cache_mutation":    "OpenCode v2.2.5 does not expose arbitrary KV-cache mutation APIs",
			"physical_cache_control": "No explicit cache eviction/pinning APIs available",
			"partial_message_replacement": "Cannot replace individual messages in history",
			"cross_session_cache_transfer": "No mechanism to share physical cache state across sessions",
			"custom_prompt_injection": "No hook to inject arbitrary content into middle of transcript",
		},
	}
}

// ValidateComposition validates a working-set delta plan against OpenCode's
// composition model.
func (v *CompositionValidator) ValidateComposition(plan *DeltaPlan) *CompositionValidationResult {
	result := &CompositionValidationResult{
		Valid:                     true,
		InstructionOrderingValid: true,
		HistoryConsistent:         true,
		UnsupportedOperations:     []string{},
		Warnings:                  []string{},
		Errors:                    []string{},
	}

	// Validate instruction ordering if instructions are present
	if !v.validateInstructionOrdering(plan, result) {
		result.Valid = false
	}

	// Validate history consistency if messages are present
	if !v.validateHistoryConsistency(plan, result) {
		result.Valid = false
	}

	// Check for unsupported operations
	v.checkUnsupportedOperations(plan, result)

	return result
}

// validateInstructionOrdering checks whether instruction changes respect
// OpenCode's cache-friendly stable-to-volatile ordering.
func (v *CompositionValidator) validateInstructionOrdering(plan *DeltaPlan, result *CompositionValidationResult) bool {
	if plan == nil || len(plan.Entries) == 0 {
		return true
	}

	// OpenCode orders instructions from most to least shared:
	// 1. CodeModeInstructions (code mode catalog)
	// 2. MCP instructions
	// 3. Reference instructions
	// 4. Skill instructions
	// 5. Discovery instructions
	// 6. Built-in instructions
	// 7. Entry instructions (session-specific)
	
	// Check that ADD operations don't violate ordering
	for _, entry := range plan.Entries {
		if entry.Action == DeltaAdd && entry.DesiredEntry != nil {
			// New entries should be added at appropriate position
			// For now, we just validate that the type is supported
			if !v.isSupportedInstructionType(entry.DesiredEntry.Type) {
				result.Errors = append(result.Errors, 
					fmt.Sprintf("Unsupported entry type: %d", entry.DesiredEntry.Type))
				return false
			}
		}
	}

	// Check that REMOVE operations don't remove mandatory constraints
	for _, entry := range plan.Entries {
		if entry.Action == DeltaRemove && entry.PriorEntry != nil && 
		   entry.PriorEntry.Mandatory {
			result.Errors = append(result.Errors,
				fmt.Sprintf("Cannot remove mandatory entry: %s", entry.ID))
			return false
		}
	}

	return true
}

// validateHistoryConsistency checks whether message deltas are consistent
// with OpenCode's history model.
func (v *CompositionValidator) validateHistoryConsistency(plan *DeltaPlan, result *CompositionValidationResult) bool {
	if plan == nil || len(plan.Entries) == 0 {
		return true
	}

	// OpenCode loads full history; partial replacement is not supported
	for _, entry := range plan.Entries {
		if entry.Action == DeltaReplace && entry.DesiredEntry != nil {
			// REPLACE on entries may require full history reload
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("Entry REPLACE detected: %s (may require full history reload)", entry.ID))
		}
	}

	return true
}

// checkUnsupportedOperations identifies operations that OpenCode does not support.
func (v *CompositionValidator) checkUnsupportedOperations(plan *DeltaPlan, result *CompositionValidationResult) {
	if plan == nil {
		return
	}

	// For now, we don't have metadata fields in WorkingSetEntry to check for cache operation hints.
	// This would require extending the WorkingSetEntry structure or using a different mechanism.
	// The unsupported operations are documented in GetUnsupportedOperations() for reference.
	
	// Add general notice about physical cache control limitations
	result.Warnings = append(result.Warnings,
		"OpenCode v2.2.5 does not support arbitrary physical cache control; "+
			"logical composition only")
}

// isSupportedInstructionType checks whether an entry type is supported by OpenCode.
func (v *CompositionValidator) isSupportedInstructionType(entryType WorkingSetEntryType) bool {
	return v.supportedInstructionTypes[entryType]
}

// ValidateBootstrapIntegration validates that bootstrap context assembly can
// integrate with working-set delta planning.
func (v *CompositionValidator) ValidateBootstrapIntegration(priorSnapshot, desiredSnapshot *WorkingSet) *CompositionValidationResult {
	result := &CompositionValidationResult{
		Valid:                     true,
		InstructionOrderingValid: true,
		HistoryConsistent:         true,
		UnsupportedOperations:     []string{},
		Warnings:                  []string{},
		Errors:                    []string{},
	}

	if priorSnapshot == nil || desiredSnapshot == nil {
		result.Valid = false
		result.Errors = append(result.Errors, "Both prior and desired snapshots are required")
		return result
	}

	// Compute delta plan
	plan, err := PlanWorkingSetDelta(priorSnapshot, desiredSnapshot)
	if err != nil {
		result.Valid = false
		result.Errors = append(result.Errors, fmt.Sprintf("Failed to compute delta plan: %v", err))
		return result
	}

	// Validate the plan
	validationResult := v.ValidateComposition(plan)
	
	// Merge results
	result.Valid = validationResult.Valid
	result.InstructionOrderingValid = validationResult.InstructionOrderingValid
	result.HistoryConsistent = validationResult.HistoryConsistent
	result.UnsupportedOperations = validationResult.UnsupportedOperations
	result.Warnings = validationResult.Warnings
	result.Errors = validationResult.Errors

	return result
}

// GetUnsupportedOperations returns a list of operations that OpenCode does not support.
func (v *CompositionValidator) GetUnsupportedOperations() map[string]string {
	result := make(map[string]string)
	for k, v := range v.unsupportedOperations {
		result[k] = v
	}
	return result
}

// FormatValidationReport returns a human-readable validation report.
func (r *CompositionValidationResult) FormatValidationReport() string {
	var sb strings.Builder
	
	sb.WriteString("Composition Validation Report\n")
	sb.WriteString("==============================\n\n")
	
	if r.Valid {
		sb.WriteString("Status: VALID ✓\n\n")
	} else {
		sb.WriteString("Status: INVALID ✗\n\n")
	}
	
	if len(r.Errors) > 0 {
		sb.WriteString("Errors:\n")
		for _, err := range r.Errors {
			sb.WriteString(fmt.Sprintf("  - %s\n", err))
		}
		sb.WriteString("\n")
	}
	
	if len(r.Warnings) > 0 {
		sb.WriteString("Warnings:\n")
		for _, warn := range r.Warnings {
			sb.WriteString(fmt.Sprintf("  - %s\n", warn))
		}
		sb.WriteString("\n")
	}
	
	if len(r.UnsupportedOperations) > 0 {
		sb.WriteString("Unsupported Operations:\n")
		for _, op := range r.UnsupportedOperations {
			sb.WriteString(fmt.Sprintf("  - %s\n", op))
		}
		sb.WriteString("\n")
	}
	
	sb.WriteString(fmt.Sprintf("Instruction Ordering Valid: %v\n", r.InstructionOrderingValid))
	sb.WriteString(fmt.Sprintf("History Consistent: %v\n", r.HistoryConsistent))
	
	return sb.String()
}