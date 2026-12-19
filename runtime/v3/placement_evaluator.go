package v3

import (
	"fmt"
	"sort"
)

// PlacementFactor represents a factor considered in placement evaluation.
type PlacementFactor int

const (
	// FactorRelevance indicates how relevant the entry is to the current task.
	FactorRelevance PlacementFactor = iota
	
	// FactorAccessFrequency indicates how often the entry is accessed.
	FactorAccessFrequency
	
	// FactorModificationFrequency indicates how often the entry content changes.
	FactorModificationFrequency
	
	// FactorDependencyValidity indicates whether dependencies are stable.
	FactorDependencyValidity
	
	// FactorRetrievalCost indicates the token cost and complexity of retrieval.
	FactorRetrievalCost
	
	// FactorMandatoryConstraint indicates must-retain status.
	FactorMandatoryConstraint
)

// PlacementScore represents a computed placement score for an entry.
type PlacementScore struct {
	EntryID string
	Score   float64
	Factors map[PlacementFactor]float64
	Reason  string
}

// PlacementStrategy represents a strategy for ordering working-set entries.
type PlacementStrategy int

const (
	// StrategyRelevanceFirst places most relevant entries first.
	StrategyRelevanceFirst PlacementStrategy = iota
	
	// StrategyStablePrefix places stable operational context at prefix.
	StrategyStablePrefix
	
	// StrategyFrequentlyModifiedTail places frequently modified entries near tail.
	StrategyFrequentlyModifiedTail
	
	// StrategyMandatoryFirst places mandatory entries first, then by relevance.
	StrategyMandatoryFirst
	
	// StrategyBalanced uses weighted combination of all factors.
	StrategyBalanced
)

// PlacementEvaluator evaluates and orders working-set entries based on multiple factors.
type PlacementEvaluator struct {
	weights map[PlacementFactor]float64
	strategy PlacementStrategy
}

// NewPlacementEvaluator creates a new placement evaluator with the given strategy.
func NewPlacementEvaluator(strategy PlacementStrategy) *PlacementEvaluator {
	return &PlacementEvaluator{
		weights: defaultWeights(),
		strategy: strategy,
	}
}

// defaultWeights returns default weights for placement factors.
func defaultWeights() map[PlacementFactor]float64 {
	return map[PlacementFactor]float64{
		FactorRelevance:           0.30,
		FactorAccessFrequency:     0.20,
		FactorModificationFrequency: 0.15,
		FactorDependencyValidity:  0.15,
		FactorRetrievalCost:       0.10,
		FactorMandatoryConstraint: 0.10,
	}
}

// SetWeight sets the weight for a specific factor.
func (pe *PlacementEvaluator) SetWeight(factor PlacementFactor, weight float64) {
	if weight < 0 || weight > 1 {
		panic("weight must be between 0 and 1")
	}
	pe.weights[factor] = weight
}

// EvaluateEntry computes a placement score for a single entry.
func (pe *PlacementEvaluator) EvaluateEntry(entry *WorkingSetEntry, context *PlacementContext) (*PlacementScore, error) {
	if entry == nil {
		return nil, fmt.Errorf("entry cannot be nil")
	}
	if context == nil {
		return nil, fmt.Errorf("context cannot be nil")
	}

	factors := make(map[PlacementFactor]float64)
	
	// Evaluate relevance (0.0 to 1.0)
	factors[FactorRelevance] = pe.evaluateRelevance(entry, context)
	
	// Evaluate access frequency (normalized 0.0 to 1.0)
	factors[FactorAccessFrequency] = pe.evaluateAccessFrequency(entry, context)
	
	// Evaluate modification frequency (inverted: stable entries score higher)
	factors[FactorModificationFrequency] = pe.evaluateModificationFrequency(entry, context)
	
	// Evaluate dependency validity (valid=1.0, stale=0.5, invalid=0.0)
	factors[FactorDependencyValidity] = pe.evaluateDependencyValidity(entry)
	
	// Evaluate retrieval cost (lower cost = higher score)
	factors[FactorRetrievalCost] = pe.evaluateRetrievalCost(entry, context)
	
	// Evaluate mandatory constraint (mandatory=1.0, optional=0.0)
	factors[FactorMandatoryConstraint] = pe.evaluateMandatoryConstraint(entry)
	
	// Compute weighted score
	score := 0.0
	for factor, value := range factors {
		score += value * pe.weights[factor]
	}
	
	reason := pe.generateReason(entry, factors)
	
	return &PlacementScore{
		EntryID: entry.ID,
		Score:   score,
		Factors: factors,
		Reason:  reason,
	}, nil
}

// EvaluateWorkingSet evaluates all entries and returns them in placement order.
func (pe *PlacementEvaluator) EvaluateWorkingSet(ws *WorkingSet, context *PlacementContext) ([]*PlacementScore, error) {
	if ws == nil {
		return nil, fmt.Errorf("working set cannot be nil")
	}
	if context == nil {
		return nil, fmt.Errorf("context cannot be nil")
	}

	entries := ws.ListEntries()
	scores := make([]*PlacementScore, 0, len(entries))
	
	for _, entry := range entries {
		score, err := pe.EvaluateEntry(entry, context)
		if err != nil {
			return nil, fmt.Errorf("failed to evaluate entry %s: %w", entry.ID, err)
		}
		scores = append(scores, score)
	}
	
	// Sort by score according to strategy
	pe.sortScores(scores)
	
	return scores, nil
}

// sortScores sorts placement scores according to the configured strategy.
func (pe *PlacementEvaluator) sortScores(scores []*PlacementScore) {
	switch pe.strategy {
	case StrategyRelevanceFirst:
		sort.SliceStable(scores, func(i, j int) bool {
			return scores[i].Factors[FactorRelevance] > scores[j].Factors[FactorRelevance]
		})
	case StrategyStablePrefix:
		// Stable entries (high modification frequency score = low actual modifications) first
		sort.SliceStable(scores, func(i, j int) bool {
			return scores[i].Factors[FactorModificationFrequency] > scores[j].Factors[FactorModificationFrequency]
		})
	case StrategyFrequentlyModifiedTail:
		// Frequently modified entries last (low modification frequency score = high actual modifications)
		// Sort descending: high scores (stable) first, low scores (frequently modified) last
		sort.SliceStable(scores, func(i, j int) bool {
			return scores[i].Factors[FactorModificationFrequency] > scores[j].Factors[FactorModificationFrequency]
		})
	case StrategyMandatoryFirst:
		// Mandatory entries first, then by overall score
		sort.SliceStable(scores, func(i, j int) bool {
			iMandatory := scores[i].Factors[FactorMandatoryConstraint] > 0.5
			jMandatory := scores[j].Factors[FactorMandatoryConstraint] > 0.5
			if iMandatory != jMandatory {
				return iMandatory
			}
			return scores[i].Score > scores[j].Score
		})
	case StrategyBalanced:
		// Sort by overall weighted score
		sort.SliceStable(scores, func(i, j int) bool {
			return scores[i].Score > scores[j].Score
		})
	}
}

// evaluateRelevance evaluates how relevant an entry is to the current task.
func (pe *PlacementEvaluator) evaluateRelevance(entry *WorkingSetEntry, context *PlacementContext) float64 {
	// Check if entry is in the task's required set
	if context.RequiredEntries != nil {
		for _, reqID := range context.RequiredEntries {
			if reqID == entry.ID {
				return 1.0
			}
		}
	}
	
	// Check category relevance
	switch entry.Category {
	case CategoryOperational:
		// Operational context is always relevant for CWAL execution
		return 0.8
	case CategoryProject:
		// Project context relevance depends on task type
		if context.TaskType == TaskTypeImplementation {
			return 0.7
		}
		return 0.5
	case CategoryOverhead:
		// Overhead is necessary but not highly relevant
		return 0.3
	default:
		return 0.5
	}
}

// evaluateAccessFrequency evaluates how often an entry is accessed (normalized).
func (pe *PlacementEvaluator) evaluateAccessFrequency(entry *WorkingSetEntry, context *PlacementContext) float64 {
	if context.AccessCounts == nil {
		return 0.5 // Default when no data available
	}
	
	count, exists := context.AccessCounts[entry.ID]
	if !exists {
		return 0.0
	}
	
	// Normalize: assume max reasonable access is 100
	normalized := float64(count) / 100.0
	if normalized > 1.0 {
		normalized = 1.0
	}
	
	return normalized
}

// evaluateModificationFrequency evaluates how often content changes (inverted: stable scores higher).
func (pe *PlacementEvaluator) evaluateModificationFrequency(entry *WorkingSetEntry, context *PlacementContext) float64 {
	if context.ModificationCounts == nil {
		return 0.5 // Default when no data available
	}
	
	count, exists := context.ModificationCounts[entry.ID]
	if !exists {
		return 1.0 // Never modified = most stable = highest score
	}
	
	// Invert: fewer modifications = higher score (more stable)
	// Assume max reasonable modifications is 50
	normalized := float64(count) / 50.0
	if normalized > 1.0 {
		normalized = 1.0
	}
	
	return 1.0 - normalized
}

// evaluateDependencyValidity evaluates whether dependencies are stable.
func (pe *PlacementEvaluator) evaluateDependencyValidity(entry *WorkingSetEntry) float64 {
	switch entry.Valid {
	case ValidityValid:
		return 1.0
	case ValidityStale:
		return 0.5
	case ValidityInvalid:
		return 0.0
	default:
		return 0.5 // Unknown validity
	}
}

// evaluateRetrievalCost evaluates retrieval cost (lower cost = higher score).
func (pe *PlacementEvaluator) evaluateRetrievalCost(entry *WorkingSetEntry, context *PlacementContext) float64 {
	if entry.TokenCost <= 0 {
		return 1.0 // Zero cost is best
	}
	
	// Normalize: assume max reasonable cost is 50000 tokens (covers typical working set entries)
	normalized := float64(entry.TokenCost) / 50000.0
	if normalized > 1.0 {
		normalized = 1.0
	}
	
	// Invert: lower cost = higher score
	return 1.0 - normalized
}

// evaluateMandatoryConstraint evaluates mandatory status.
func (pe *PlacementEvaluator) evaluateMandatoryConstraint(entry *WorkingSetEntry) float64 {
	if entry.Mandatory {
		return 1.0
	}
	return 0.0
}

// generateReason generates a human-readable reason for the placement score.
func (pe *PlacementEvaluator) generateReason(entry *WorkingSetEntry, factors map[PlacementFactor]float64) string {
	reasons := []string{}
	
	if factors[FactorMandatoryConstraint] > 0.5 {
		reasons = append(reasons, "mandatory")
	}
	
	if factors[FactorRelevance] > 0.7 {
		reasons = append(reasons, "high relevance")
	} else if factors[FactorRelevance] < 0.3 {
		reasons = append(reasons, "low relevance")
	}
	
	if factors[FactorModificationFrequency] > 0.7 {
		reasons = append(reasons, "stable")
	} else if factors[FactorModificationFrequency] < 0.3 {
		reasons = append(reasons, "frequently modified")
	}
	
	if len(reasons) == 0 {
		return "balanced placement"
	}
	
	return fmt.Sprintf("%s entry", joinStrings(reasons, ", "))
}

// joinStrings joins strings with a separator.
func joinStrings(strs []string, sep string) string {
	if len(strs) == 0 {
		return ""
	}
	result := strs[0]
	for _, s := range strs[1:] {
		result += sep + s
	}
	return result
}

// PlacementContext provides context for placement evaluation.
type PlacementContext struct {
	// TaskType indicates the type of task being executed.
	TaskType TaskType
	
	// RequiredEntries is a list of entry IDs required by the current task.
	RequiredEntries []string
	
	// AccessCounts maps entry IDs to access counts.
	AccessCounts map[string]int
	
	// ModificationCounts maps entry IDs to modification counts.
	ModificationCounts map[string]int
	
	// BudgetConstraints provides budget information for integration.
	BudgetConstraints *BudgetConstraints
}

// TaskType represents the type of task being executed.
type TaskType int

const (
	// TaskTypeImplementation indicates implementation work.
	TaskTypeImplementation TaskType = iota
	
	// TaskTypeReview indicates review work.
	TaskTypeReview
	
	// TaskTypePlanning indicates planning work.
	TaskTypePlanning
	
	// TaskTypeValidation indicates validation work.
	TaskTypeValidation
)

// BudgetConstraints represents budget constraints for placement evaluation.
type BudgetConstraints struct {
	// ProjectTarget is the project context token target (e.g., 20000).
	ProjectTarget int
	
	// ProjectWarning is the project context warning threshold (e.g., 16000).
	ProjectWarning int
	
	// OperationalTarget is the operational context token target.
	OperationalTarget int
	
	// CombinedPhysicalLimit is the combined physical context limit.
	CombinedPhysicalLimit int
}

// DefaultBudgetConstraints returns default budget constraints from R4 configuration.
func DefaultBudgetConstraints() *BudgetConstraints {
	return &BudgetConstraints{
		ProjectTarget:         20000,
		ProjectWarning:        16000,
		OperationalTarget:     10000, // Placeholder; should be measured
		CombinedPhysicalLimit: 128000, // Model limit placeholder
	}
}