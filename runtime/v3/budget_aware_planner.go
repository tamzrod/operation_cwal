package v3

import (
	"fmt"
	"sort"
)

// PlanningOperation represents a single load or unload operation in the execution plan.
type PlanningOperation int

const (
	// OpLoad indicates the entry should be loaded into active context.
	OpLoad PlanningOperation = iota
	
	// OpUnload indicates the entry should be unloaded from active context.
	OpUnload
	
	// OpRetain indicates the entry remains in its current state (no action).
	OpRetain
)

// String returns a human-readable representation of the planning operation.
func (op PlanningOperation) String() string {
	switch op {
	case OpLoad:
		return "LOAD"
	case OpUnload:
		return "UNLOAD"
	case OpRetain:
		return "RETAIN"
	default:
		return "UNKNOWN"
	}
}

// PlannedAction represents a concrete action to take on a working-set entry.
type PlannedAction struct {
	// EntryID is the identifier of the working-set entry.
	EntryID string
	
	// Operation is the action to perform (LOAD, UNLOAD, RETAIN).
	Operation PlanningOperation
	
	// Category is the context category of the entry.
	Category ContextCategory
	
	// TokenCost is the token cost of the entry.
	TokenCost int
	
	// Mandatory indicates whether this entry is mandatory and cannot be unloaded.
	Mandatory bool
	
	// Reason explains why this action was chosen.
	Reason string
}

// BudgetAwarePlan represents the complete execution plan with budget enforcement.
type BudgetAwarePlan struct {
	// Actions contains all planned actions in deterministic execution order.
	Actions []*PlannedAction
	
	// OperationalUsage is the projected operational context usage after execution.
	OperationalUsage int
	
	// ProjectUsage is the projected project context usage after execution.
	ProjectUsage int
	
	// Blocked indicates whether planning was blocked by budget or constraint violations.
	Blocked bool
	
	// BlockReason explains why planning was blocked (empty if not blocked).
	BlockReason string
	
	// UnresolvedEntryIDs lists entries that require manual resolution.
	UnresolvedEntryIDs []string
}

// BudgetAwarePlannerConfig holds configuration for budget-aware planning.
type BudgetAwarePlannerConfig struct {
	// AccountingConfig holds the budget targets and limits.
	AccountingConfig *ContextAccountingConfig
	
	// CurrentOperationalUsage is the current operational context usage in tokens.
	CurrentOperationalUsage int
	
	// CurrentProjectUsage is the current project context usage in tokens.
	CurrentProjectUsage int
	
	// OverheadTokens represents harness/tool schemas and framing overhead.
	// This is tracked separately but not enforced in this slice.
	OverheadTokens int
}

// PlanBudgetAwareExecution computes a budget-aware execution plan from a delta plan.
// This is a pure function that does not mutate inputs or produce side effects.
// Returns an error if inputs are invalid; returns a blocked plan if budget or constraints prevent execution.
func PlanBudgetAwareExecution(
	deltaPlan *DeltaPlan,
	currentState *WorkingSet,
	config *BudgetAwarePlannerConfig,
) (*BudgetAwarePlan, error) {
	if deltaPlan == nil {
		return nil, fmt.Errorf("delta plan cannot be nil")
	}
	if currentState == nil {
		return nil, fmt.Errorf("current state cannot be nil")
	}
	if config == nil || config.AccountingConfig == nil {
		return nil, fmt.Errorf("config and accounting config cannot be nil")
	}
	
	// Check for unresolved entries first; these block planning.
	if deltaPlan.HasUnresolved {
		unresolvedIDs := make([]string, 0)
		for _, entry := range deltaPlan.GetUnresolvedEntries() {
			unresolvedIDs = append(unresolvedIDs, entry.ID)
		}
		
		return &BudgetAwarePlan{
			Blocked:            true,
			BlockReason:        fmt.Sprintf("delta plan contains %d unresolved entries requiring manual resolution", len(unresolvedIDs)),
			UnresolvedEntryIDs: unresolvedIDs,
		}, nil
	}
	
	// Build a map of current state for quick lookup.
	currentEntries := make(map[string]*WorkingSetEntry)
	for _, entry := range currentState.ListEntries() {
		currentEntries[entry.ID] = entry
	}
	
	// Track projected usage by category.
	projectedOperational := config.CurrentOperationalUsage
	projectedProject := config.CurrentProjectUsage
	
	// Collect all actions to perform.
	actions := make([]*PlannedAction, 0)
	
	// Process delta entries in deterministic order (already sorted by ID).
	for _, deltaEntry := range deltaPlan.Entries {
		action := planDeltaEntry(deltaEntry, currentEntries, projectedOperational, projectedProject, config.AccountingConfig)
		
		if action == nil {
			// Planning blocked by budget or constraint violation.
			return &BudgetAwarePlan{
				Blocked:            true,
				BlockReason:        fmt.Sprintf("cannot plan entry %s: budget or constraint violation", deltaEntry.ID),
				UnresolvedEntryIDs: collectUnresolvedIDs(deltaPlan),
			}, nil
		}
		
		actions = append(actions, action)
		
		// Update projected usage based on the action.
		switch action.Operation {
		case OpLoad:
			// A REPLACE loads the new version in place of the prior entry:
			// free the prior cost from its category before charging the new
			// cost, so projected usage reflects net membership instead of
			// double-counting the replaced entry. Callers are expected to
			// include loaded prior entries in Current*Usage; an inconsistent
			// baseline can drive a projection negative, which is reported as
			// computed rather than silently clamped.
			if deltaEntry.Action == DeltaReplace && deltaEntry.PriorEntry != nil {
				switch deltaEntry.PriorEntry.Category {
				case CategoryOperational:
					projectedOperational -= deltaEntry.PriorEntry.TokenCost
				case CategoryProject:
					projectedProject -= deltaEntry.PriorEntry.TokenCost
				}
			}
			switch action.Category {
			case CategoryOperational:
				projectedOperational += action.TokenCost
			case CategoryProject:
				projectedProject += action.TokenCost
			}
		case OpUnload:
			switch action.Category {
			case CategoryOperational:
				projectedOperational -= action.TokenCost
			case CategoryProject:
				projectedProject -= action.TokenCost
			}
		case OpRetain:
			// No change to usage.
		}
	}
	
	// Sort actions for deterministic execution order:
	// 1. Unloads first (free up space)
	// 2. Retains (no action, but listed for completeness)
	// 3. Loads last (consume available space)
	sortActionsForExecution(actions)
	
	return &BudgetAwarePlan{
		Actions:            actions,
		OperationalUsage:   projectedOperational,
		ProjectUsage:       projectedProject,
		Blocked:            false,
		BlockReason:        "",
		UnresolvedEntryIDs: nil,
	}, nil
}

// planDeltaEntry determines the concrete action for a single delta entry.
// Returns nil if the action would violate budget or constraints.
func planDeltaEntry(
	deltaEntry *DeltaEntry,
	currentEntries map[string]*WorkingSetEntry,
	projectedOperational, projectedProject int,
	accountingConfig *ContextAccountingConfig,
) *PlannedAction {
	switch deltaEntry.Action {
	case DeltaAdd:
		return planAdd(deltaEntry.DesiredEntry, projectedOperational, projectedProject, accountingConfig)
		
	case DeltaRemove:
		return planRemove(deltaEntry.PriorEntry)
		
	case DeltaRetain:
		return planRetain(deltaEntry.DesiredEntry)
		
	case DeltaReplace:
		return planReplace(deltaEntry.PriorEntry, deltaEntry.DesiredEntry, projectedOperational, projectedProject, accountingConfig)
		
	case DeltaRevalidate:
		return planRevalidate(deltaEntry.DesiredEntry)
		
	case DeltaUnresolved:
		// Should not reach here; unresolved entries block planning earlier.
		return nil
		
	default:
		return nil
	}
}

// planAdd determines the action for adding a new entry.
func planAdd(
	entry *WorkingSetEntry,
	projectedOperational, projectedProject int,
	accountingConfig *ContextAccountingConfig,
) *PlannedAction {
	if entry == nil {
		return nil
	}
	
	// Check budget before adding.
	if err := checkBudgetForLoad(entry.Category, entry.TokenCost, projectedOperational, projectedProject, accountingConfig); err != nil {
		return nil // Blocked
	}
	
	return &PlannedAction{
		EntryID:   entry.ID,
		Operation: OpLoad,
		Category:  entry.Category,
		TokenCost: entry.TokenCost,
		Mandatory: entry.Mandatory,
		Reason:    "new entry; loading into context",
	}
}

// planRemove determines the action for removing an entry.
func planRemove(entry *WorkingSetEntry) *PlannedAction {
	if entry == nil {
		return nil
	}
	
	// Mandatory entries cannot be removed.
	if entry.Mandatory {
		return nil // Blocked; should not reach here due to delta planner check
	}
	
	return &PlannedAction{
		EntryID:   entry.ID,
		Operation: OpUnload,
		Category:  entry.Category,
		TokenCost: entry.TokenCost,
		Mandatory: false,
		Reason:    "entry removed from desired state; unloading from context",
	}
}

// planRetain determines the action for retaining an entry.
func planRetain(entry *WorkingSetEntry) *PlannedAction {
	if entry == nil {
		return nil
	}
	
	return &PlannedAction{
		EntryID:   entry.ID,
		Operation: OpRetain,
		Category:  entry.Category,
		TokenCost: entry.TokenCost,
		Mandatory: entry.Mandatory,
		Reason:    "entry unchanged; retaining in current state",
	}
}

// planReplace determines the action for replacing an entry.
func planReplace(
	priorEntry, desiredEntry *WorkingSetEntry,
	projectedOperational, projectedProject int,
	accountingConfig *ContextAccountingConfig,
) *PlannedAction {
	if priorEntry == nil || desiredEntry == nil {
		return nil
	}
	
	// If category changed, need to unload old and load new.
	if priorEntry.Category != desiredEntry.Category {
		// Check if we can afford the new entry in its category. The prior
		// entry's cost is freed from its own category (handled by the caller
		// when projecting usage), so it does not offset the new category.
		if err := checkBudgetForLoad(desiredEntry.Category, desiredEntry.TokenCost, projectedOperational, projectedProject, accountingConfig); err != nil {
			return nil // Blocked
		}
		
		// The plan loads the new version; the caller frees the prior cost
		// from the prior category so projected usage reflects net membership.
		return &PlannedAction{
			EntryID:   desiredEntry.ID,
			Operation: OpLoad,
			Category:  desiredEntry.Category,
			TokenCost: desiredEntry.TokenCost,
			Mandatory: desiredEntry.Mandatory,
			Reason:    "entry replaced with different category; loading new version",
		}
	}
	
	// Same category; check if new version fits in budget under net accounting:
	// the replaced entry leaves context as its new version loads, so the prior
	// cost is freed before the new cost is charged (no double-count).
	if err := checkBudgetForReplace(desiredEntry.Category, priorEntry.TokenCost, desiredEntry.TokenCost, projectedOperational, projectedProject, accountingConfig); err != nil {
		return nil // Blocked
	}
	
	return &PlannedAction{
		EntryID:   desiredEntry.ID,
		Operation: OpLoad,
		Category:  desiredEntry.Category,
		TokenCost: desiredEntry.TokenCost,
		Mandatory: desiredEntry.Mandatory,
		Reason:    "entry content changed; loading updated version",
	}
}

// planRevalidate determines the action for revalidating an entry.
func planRevalidate(entry *WorkingSetEntry) *PlannedAction {
	if entry == nil {
		return nil
	}
	
	// Revalidation doesn't change context membership; just retain.
	return &PlannedAction{
		EntryID:   entry.ID,
		Operation: OpRetain,
		Category:  entry.Category,
		TokenCost: entry.TokenCost,
		Mandatory: entry.Mandatory,
		Reason:    "entry dependencies changed; retaining pending revalidation",
	}
}

// checkBudgetForLoad verifies that loading an entry of the given category and cost
// would not exceed the budget targets.
func checkBudgetForLoad(
	category ContextCategory,
	tokenCost int,
	projectedOperational, projectedProject int,
	accountingConfig *ContextAccountingConfig,
) error {
	if tokenCost < 0 {
		return fmt.Errorf("token cost cannot be negative")
	}
	
	switch category {
	case CategoryOperational:
		newUsage := projectedOperational + tokenCost
		if newUsage > accountingConfig.OperationalTargetTokens {
			return fmt.Errorf("operational budget exceeded: %d + %d > %d",
				projectedOperational, tokenCost, accountingConfig.OperationalTargetTokens)
		}
		
	case CategoryProject:
		newUsage := projectedProject + tokenCost
		if newUsage > accountingConfig.ProjectTargetTokens {
			return fmt.Errorf("project budget exceeded: %d + %d > %d",
				projectedProject, tokenCost, accountingConfig.ProjectTargetTokens)
		}
		
	case CategoryOverhead, CategoryUnknown:
		// Overhead and unknown categories are not enforced in this slice.
		// They are tracked but do not block planning.
	}
	
	return nil
}

// checkBudgetForReplace verifies that replacing an entry within the same
// category fits under net accounting: the prior version's cost is freed as the
// new version loads, so only the net change is charged against the budget.
// Charging the full new cost on top of usage that still includes the prior
// entry would double-count the replaced entry and block plans that fit.
func checkBudgetForReplace(
	category ContextCategory,
	priorTokenCost, tokenCost int,
	projectedOperational, projectedProject int,
	accountingConfig *ContextAccountingConfig,
) error {
	if tokenCost < 0 {
		return fmt.Errorf("token cost cannot be negative")
	}
	
	switch category {
	case CategoryOperational:
		netUsage := projectedOperational - priorTokenCost + tokenCost
		if netUsage > accountingConfig.OperationalTargetTokens {
			return fmt.Errorf("operational budget exceeded after replace: %d - %d + %d > %d",
				projectedOperational, priorTokenCost, tokenCost, accountingConfig.OperationalTargetTokens)
		}
		
	case CategoryProject:
		netUsage := projectedProject - priorTokenCost + tokenCost
		if netUsage > accountingConfig.ProjectTargetTokens {
			return fmt.Errorf("project budget exceeded after replace: %d - %d + %d > %d",
				projectedProject, priorTokenCost, tokenCost, accountingConfig.ProjectTargetTokens)
		}
		
	case CategoryOverhead, CategoryUnknown:
		// Overhead and unknown categories are not enforced in this slice.
		// They are tracked but do not block planning.
	}
	
	return nil
}

// sortActionsForExecution sorts actions for deterministic execution order:
// 1. Unloads first (free up space)
// 2. Retains (no action, but listed for completeness)
// 3. Loads last (consume available space)
// Within each group, maintain deterministic order by entry ID.
func sortActionsForExecution(actions []*PlannedAction) {
	sort.SliceStable(actions, func(i, j int) bool {
		opI, opJ := actions[i].Operation, actions[j].Operation
		
		// Unloads come first.
		if opI == OpUnload && opJ != OpUnload {
			return true
		}
		if opI != OpUnload && opJ == OpUnload {
			return false
		}
		
		// Retains come before loads.
		if opI == OpRetain && opJ == OpLoad {
			return true
		}
		if opI == OpLoad && opJ == OpRetain {
			return false
		}
		
		// Within the same operation type, sort by entry ID for determinism.
		return actions[i].EntryID < actions[j].EntryID
	})
}

// collectUnresolvedIDs returns all unresolved entry IDs from a delta plan.
func collectUnresolvedIDs(deltaPlan *DeltaPlan) []string {
	ids := make([]string, 0)
	for _, entry := range deltaPlan.GetUnresolvedEntries() {
		ids = append(ids, entry.ID)
	}
	return ids
}

// String returns a human-readable summary of the budget-aware plan.
func (p *BudgetAwarePlan) String() string {
	if p.Blocked {
		return fmt.Sprintf("Budget-Aware Plan: BLOCKED\nReason: %s\nUnresolved entries: %v",
			p.BlockReason, p.UnresolvedEntryIDs)
	}
	
	result := "Budget-Aware Plan:\n"
	result += fmt.Sprintf("  Projected operational usage: %d tokens\n", p.OperationalUsage)
	result += fmt.Sprintf("  Projected project usage: %d tokens\n", p.ProjectUsage)
	result += fmt.Sprintf("  Total actions: %d\n", len(p.Actions))
	
	// Count by operation type.
	loadCount, unloadCount, retainCount := 0, 0, 0
	for _, action := range p.Actions {
		switch action.Operation {
		case OpLoad:
			loadCount++
		case OpUnload:
			unloadCount++
		case OpRetain:
			retainCount++
		}
	}
	
	result += fmt.Sprintf("  LOAD: %d, UNLOAD: %d, RETAIN: %d\n", loadCount, unloadCount, retainCount)
	
	return result
}