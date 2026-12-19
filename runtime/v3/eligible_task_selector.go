package v3

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// defaultTaskPriority ranks records without an explicit Priority field below
// every explicitly prioritized record. Ties between equal priorities are
// broken by task identifier so selection is invariant to input reordering.
const defaultTaskPriority = math.MaxInt32

// Task record control-field contract enforced by EligibleTaskSelector (MT03).
// Concrete promoted task records in workflow/v3/tasks/ may declare:
//
//	Status:   required for executability. PROMOTED and IN_PROGRESS are
//	          executable; BLOCKED, DEFERRED, COMPLETE, COMPLETED and DONE are
//	          excluded. Missing, unknown or conflicting values mean the record
//	          is not promoted and is excluded (fail closed).
//	Priority: optional non-negative integer. Lower numbers rank higher.
//	          Malformed values exclude the record.
//	Package:  optional package identity. When present it must equal the
//	          validated state's package; otherwise the record is unauthorized.
//
// Sections "## Gates", "## Dependencies" and "## Prerequisites" hold checkbox
// items ("- [ ] text" / "- [x] text"). Unchecked gate or dependency items block
// selection. Checked dependency items are verified against concrete records:
// the referenced record must exist, belong to the same package when it declares
// one, and be completed. A checked box alone is never evidence of completion.
// Cyclic dependencies (including self-dependencies) exclude every task in or
// reaching a cycle.

// TaskEligibility represents the eligibility status of a queued objective for
// execution as a concrete task.
type TaskEligibility struct {
	TaskID          string
	HasTaskRecord   bool
	TaskRecordPath  string
	Status          string
	IsCompleted     bool
	DependenciesMet bool
	Priority        int // Lower number = higher priority
	Blockers        []string
}

// EligibleTaskSelector provides deterministic next-task selection that requires
// concrete promoted task records with eligibility, dependencies and completion
// status. This corrects the previous selector that treated roadmap labels as
// executable tasks and trusted checked dependency boxes without verification.
type EligibleTaskSelector struct {
	// QueuedObjectives holds the ordered list of queued objectives from state.
	QueuedObjectives []string

	// RepositoryRoot is the root directory for resolving task record paths.
	RepositoryRoot string
}

// NewEligibleTaskSelector creates a new deterministic eligible-task selector.
func NewEligibleTaskSelector(repoRoot string) *EligibleTaskSelector {
	return &EligibleTaskSelector{
		QueuedObjectives: make([]string, 0),
		RepositoryRoot:   repoRoot,
	}
}

// SelectNextEligible deterministically selects the next eligible task from
// queued objectives based on validated package state. Returns an empty string
// when no eligible task is available or when selection is not authorized.
//
// Selection criteria:
//  1. Authority must permit execution (ARMED_AUTONOMOUS or higher)
//  2. Task must have a concrete promoted task record in workflow/v3/tasks/
//  3. Task status must be executable (PROMOTED or IN_PROGRESS); blocked,
//     deferred, completed, unpromoted and unauthorized records are excluded
//  4. Gates must be met and dependencies resolved against concrete same-package
//     completed records; missing, cyclic, stale or cross-package dependencies
//     are rejected even when their boxes are checked
//  5. Task must not be the current task
//  6. Among eligible tasks the highest explicit priority wins (lower number =
//     higher priority); ties break by task identifier so the result is
//     deterministic even on reordered input
func (s *EligibleTaskSelector) SelectNextEligible(state *PackageState) (string, error) {
	if state == nil {
		return "", fmt.Errorf("package state is nil")
	}

	// Only select when authority permits execution
	if state.Authority < AuthorityArmedAutonomous {
		return "", nil // Insufficient authority for autonomous selection
	}

	// If there are no queued objectives, return empty (no next task)
	if len(s.QueuedObjectives) == 0 {
		return "", nil
	}

	currentTask := state.CurrentTask

	// Collect unique valid candidates, excluding the current task.
	candidates := make([]string, 0, len(s.QueuedObjectives))
	seen := make(map[string]bool, len(s.QueuedObjectives))
	for _, taskID := range s.QueuedObjectives {
		if taskID == currentTask || seen[taskID] {
			continue
		}
		if !isValidTaskIdentifier(taskID) {
			continue // Skip invalid identifiers
		}
		seen[taskID] = true
		candidates = append(candidates, taskID)
	}

	if len(candidates) == 0 {
		return "", nil
	}

	// Reject tasks in or reaching a dependency cycle before eligibility checks.
	cyclic := cyclicTaskSet(s.buildDependencyGraph(candidates))

	type ranked struct {
		id       string
		priority int
	}
	eligibleList := make([]ranked, 0, len(candidates))

	for _, taskID := range candidates {
		if cyclic[taskID] {
			continue // Cyclic dependencies exclude the task
		}

		eligibility, err := s.CheckEligibility(state, taskID)
		if err != nil {
			return "", err // Fail closed on record read errors; no silent skips
		}

		if eligibility.IsEligible() {
			eligibleList = append(eligibleList, ranked{id: taskID, priority: eligibility.Priority})
		}
	}

	if len(eligibleList) == 0 {
		return "", nil
	}

	// Deterministic ranking: highest explicit priority first (lower number =
	// higher priority), stable tie handling by task identifier. This makes the
	// selection invariant to reordering of the queued objectives.
	sort.Slice(eligibleList, func(i, j int) bool {
		if eligibleList[i].priority != eligibleList[j].priority {
			return eligibleList[i].priority < eligibleList[j].priority
		}
		return eligibleList[i].id < eligibleList[j].id
	})

	return eligibleList[0].id, nil
}

// CheckEligibility evaluates whether a queued objective is eligible for
// execution as a concrete task against validated package state. This requires:
//  1. A concrete promoted task record exists in workflow/v3/tasks/
//  2. The record declares an executable status (PROMOTED or IN_PROGRESS)
//  3. Any explicit priority is well-formed and the record package, when
//     declared, matches the state package
//  4. All gates are checked
//  5. Dependencies resolve to concrete same-package completed records; checked
//     boxes without verified completion are rejected
func (s *EligibleTaskSelector) CheckEligibility(state *PackageState, taskID string) (*TaskEligibility, error) {
	return s.checkEligibility(state, taskID, nil)
}

// CURRENT may inherit its promotion from authoritative state. Queued
// objectives must still declare promotion in their own records.
func (s *EligibleTaskSelector) checkEligibility(state *PackageState, taskID string, currentStatus []string) (*TaskEligibility, error) {
	if state == nil {
		return nil, fmt.Errorf("package state is nil")
	}

	eligibility := &TaskEligibility{
		TaskID:          taskID,
		Blockers:        make([]string, 0),
		Priority:        defaultTaskPriority,
		DependenciesMet: true,
	}

	// Check for concrete task record
	taskRecordPath := s.taskRecordPath(taskID)
	eligibility.TaskRecordPath = taskRecordPath

	info, err := os.Stat(taskRecordPath)
	if err != nil {
		if os.IsNotExist(err) {
			// No task record - this is a roadmap label, not an executable task
			eligibility.HasTaskRecord = false
			eligibility.Blockers = append(eligibility.Blockers, "no concrete task record")
			return eligibility, nil
		}
		return nil, fmt.Errorf("failed to check task record %s: %w", taskRecordPath, err)
	}

	if info.IsDir() {
		eligibility.HasTaskRecord = false
		eligibility.Blockers = append(eligibility.Blockers, "task record path is a directory")
		return eligibility, nil
	}

	if info.Size() == 0 {
		eligibility.HasTaskRecord = false
		eligibility.Blockers = append(eligibility.Blockers, "task record is empty")
		return eligibility, nil
	}

	eligibility.HasTaskRecord = true

	// Read task record to check promotion status, priority, package, gates and dependencies
	content, err := os.ReadFile(taskRecordPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read task record %s: %w", taskRecordPath, err)
	}

	meta := parseTaskRecord(string(content))
	if len(meta.statusValues) == 0 {
		meta.statusValues = currentStatus
	}

	// Promotion status: only explicitly executable statuses qualify.
	switch classifyRecordStatus(meta.statusValues) {
	case statusExecutable:
		eligibility.Status = canonicalStatusValue(meta.statusValues)
	case statusCompleted:
		eligibility.IsCompleted = true
		eligibility.Status = canonicalStatusValue(meta.statusValues)
		eligibility.Blockers = append(eligibility.Blockers, "task marked as completed")
	case statusBlocked:
		eligibility.Status = "BLOCKED"
		eligibility.Blockers = append(eligibility.Blockers, "task is blocked")
	case statusDeferred:
		eligibility.Status = "DEFERRED"
		eligibility.Blockers = append(eligibility.Blockers, "task is deferred")
	case statusConflict:
		eligibility.Blockers = append(eligibility.Blockers, "conflicting status declarations")
	case statusUnknown:
		eligibility.Blockers = append(eligibility.Blockers, fmt.Sprintf("not promoted: unknown status %q", canonicalStatusValue(meta.statusValues)))
	case statusMissing:
		fallthrough
	default:
		eligibility.Blockers = append(eligibility.Blockers, "not promoted: missing status")
	}

	// Explicit priority must be a well-formed non-negative integer.
	if meta.hasPriority {
		priority, convErr := strconv.Atoi(strings.TrimSpace(meta.priorityRaw))
		if convErr != nil || priority < 0 {
			eligibility.Blockers = append(eligibility.Blockers, fmt.Sprintf("malformed explicit priority %q", strings.TrimSpace(meta.priorityRaw)))
		} else {
			eligibility.Priority = priority
		}
	}

	// Package authorization: authoritative package ownership is required.
	// Missing, ambiguous, or foreign ownership is rejected (MT15/S2-01).
	switch {
	case meta.packageAmbiguous:
		eligibility.Blockers = append(eligibility.Blockers, "unauthorized: ambiguous package ownership declaration")
	case !meta.packageDeclared || strings.TrimSpace(meta.packageID) == "":
		eligibility.Blockers = append(eligibility.Blockers, "unauthorized: missing package ownership")
	case meta.packageID != state.PackageID:
		eligibility.Blockers = append(eligibility.Blockers, fmt.Sprintf("unauthorized: record package %q does not match state package %q", meta.packageID, state.PackageID))
	}

	// Gates: every gate item must be checked.
	for _, gate := range meta.gates {
		if !gate.checked {
			eligibility.Blockers = append(eligibility.Blockers, "gated: unmet gate: "+gate.text)
		}
	}

	// Dependencies: resolve each declared dependency against concrete records.
	depsMet := true
	for _, dep := range meta.deps {
		if !dep.checked {
			depsMet = false
			eligibility.Blockers = append(eligibility.Blockers, "unmet dependency: "+dep.text)
			continue
		}

		// Checked box is a claim, not evidence: verify the referenced record.
		depID := extractDependencyID(dep.text)
		if depID == "" || !isValidTaskIdentifier(depID) {
			depsMet = false
			eligibility.Blockers = append(eligibility.Blockers, "malformed dependency entry: "+dep.text)
			continue
		}

		depContent, readErr := os.ReadFile(s.taskRecordPath(depID))
		if readErr != nil {
			if os.IsNotExist(readErr) {
				depsMet = false
				eligibility.Blockers = append(eligibility.Blockers, "missing dependency: "+depID+" (checked box is not evidence)")
				continue
			}
			return nil, fmt.Errorf("failed to read dependency record %s: %w", depID, readErr)
		}

		depMeta := parseTaskRecord(string(depContent))
		switch {
		case depMeta.packageAmbiguous:
			depsMet = false
			eligibility.Blockers = append(eligibility.Blockers, fmt.Sprintf("ambiguous dependency ownership: %s", depID))
			continue
		case !depMeta.packageDeclared || strings.TrimSpace(depMeta.packageID) == "":
			depsMet = false
			eligibility.Blockers = append(eligibility.Blockers, fmt.Sprintf("missing dependency ownership: %s", depID))
			continue
		case depMeta.packageID != state.PackageID:
			depsMet = false
			eligibility.Blockers = append(eligibility.Blockers, fmt.Sprintf("cross-package dependency: %s belongs to package %q", depID, depMeta.packageID))
			continue
		}

		if classifyRecordStatus(depMeta.statusValues) != statusCompleted {
			depsMet = false
			eligibility.Blockers = append(eligibility.Blockers, fmt.Sprintf("stale dependency claim: %s is not completed", depID))
		}
	}

	eligibility.DependenciesMet = depsMet

	return eligibility, nil
}

// IsEligible returns true if the task is eligible for execution.
func (e *TaskEligibility) IsEligible() bool {
	return e.HasTaskRecord && !e.IsCompleted && e.DependenciesMet && len(e.Blockers) == 0
}

// SetQueuedObjectives sets the ordered list of queued objectives from state.
func (s *EligibleTaskSelector) SetQueuedObjectives(objectives []string) {
	s.QueuedObjectives = make([]string, len(objectives))
	copy(s.QueuedObjectives, objectives)
}

// taskRecordPath resolves the concrete task record path for a task identifier.
func (s *EligibleTaskSelector) taskRecordPath(taskID string) string {
	return filepath.Join(s.RepositoryRoot, "workflow", "v3", "tasks", taskID+".md")
}

// buildDependencyGraph maps every reachable task record to its declared
// dependency identifiers. Traversal expands through any concrete record so
// cycles outside the queued set are still detected. Missing records contribute
// no edges; they are rejected as missing dependencies during eligibility.
func (s *EligibleTaskSelector) buildDependencyGraph(seeds []string) map[string][]string {
	graph := make(map[string][]string)
	visited := make(map[string]bool)

	var expand func(id string)
	expand = func(id string) {
		if visited[id] {
			return
		}
		visited[id] = true

		content, err := os.ReadFile(s.taskRecordPath(id))
		if err != nil {
			graph[id] = nil
			return
		}

		meta := parseTaskRecord(string(content))
		deps := make([]string, 0, len(meta.deps))
		for _, dep := range meta.deps {
			depID := extractDependencyID(dep.text)
			if depID == "" || !isValidTaskIdentifier(depID) {
				continue // Malformed entries are rejected during eligibility
			}
			deps = append(deps, depID)
			expand(depID)
		}
		graph[id] = deps
	}

	for _, seed := range seeds {
		expand(seed)
	}
	return graph
}

// cyclicTaskSet returns the set of tasks that are in a dependency cycle or can
// reach one. Traversal order is deterministic (sorted identifiers).
func cyclicTaskSet(graph map[string][]string) map[string]bool {
	const (
		unvisited = iota
		onStack
		done
	)
	color := make(map[string]int)
	inCycle := make(map[string]bool)
	stack := make([]string, 0)

	var visit func(id string)
	visit = func(id string) {
		color[id] = onStack
		stack = append(stack, id)
		for _, dep := range graph[id] {
			switch color[dep] {
			case unvisited:
				visit(dep)
			case onStack:
				// Back edge: mark the cycle segment from dep to the top of stack.
				for i := len(stack) - 1; i >= 0; i-- {
					inCycle[stack[i]] = true
					if stack[i] == dep {
						break
					}
				}
			}
		}
		stack = stack[:len(stack)-1]
		color[id] = done
	}

	ids := make([]string, 0, len(graph))
	for id := range graph {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if color[id] == unvisited {
			visit(id)
		}
	}

	// Taint propagation: any task that can reach a cyclic task is excluded.
	changed := true
	for changed {
		changed = false
		for id, deps := range graph {
			if inCycle[id] {
				continue
			}
			for _, dep := range deps {
				if inCycle[dep] {
					inCycle[id] = true
					changed = true
					break
				}
			}
		}
	}
	return inCycle
}

// Record status classification used by promotion enforcement.
type recordStatusClass int

const (
	statusMissing recordStatusClass = iota
	statusUnknown
	statusConflict
	statusExecutable
	statusCompleted
	statusBlocked
	statusDeferred
)

var executableStatuses = map[string]bool{"PROMOTED": true, "IN_PROGRESS": true}
var completedStatuses = map[string]bool{"COMPLETE": true, "COMPLETED": true, "DONE": true}

// classifyRecordStatus classifies the declared status values of a record.
// Conflicting declarations fail closed as statusConflict.
func classifyRecordStatus(values []string) recordStatusClass {
	distinct := make([]string, 0, len(values))
	seen := make(map[string]bool, len(values))
	for _, v := range values {
		if !seen[v] {
			seen[v] = true
			distinct = append(distinct, v)
		}
	}

	switch len(distinct) {
	case 0:
		return statusMissing
	case 1:
		v := distinct[0]
		switch {
		case executableStatuses[v]:
			return statusExecutable
		case completedStatuses[v]:
			return statusCompleted
		case v == "BLOCKED":
			return statusBlocked
		case v == "DEFERRED":
			return statusDeferred
		default:
			return statusUnknown
		}
	default:
		return statusConflict
	}
}

// canonicalStatusValue returns the single declared status value, or an empty
// string when none is declared.
func canonicalStatusValue(values []string) string {
	for _, v := range values {
		return v
	}
	return ""
}

// checkboxItem is a parsed "- [ ] text" / "- [x] text" list item.
type checkboxItem struct {
	checked bool
	text    string
}

// taskRecordMeta holds the control fields and section items of a task record.
type taskRecordMeta struct {
	statusValues     []string
	priorityRaw      string
	hasPriority      bool
	packageID        string
	packageDeclared  bool
	packageAmbiguous bool
	gates            []checkboxItem
	deps             []checkboxItem
}

// parseTaskRecord parses control fields (Status, Priority, Package) and the
// Gates/Dependencies/Prerequisites sections of a task record.
func parseTaskRecord(content string) taskRecordMeta {
	var meta taskRecordMeta
	section := ""

	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}

		if strings.HasPrefix(trimmed, "##") {
			section = classifySection(trimmed)
			continue
		}

		// Checkbox items belong to the current section; control fields are
		// recognized wherever they appear so field order does not matter.
		if section != "" {
			if item, ok := parseCheckboxItem(trimmed); ok {
				switch section {
				case "gates":
					meta.gates = append(meta.gates, item)
				case "deps":
					meta.deps = append(meta.deps, item)
				}
				continue
			}
		}

		if key, value, ok := parseControlField(trimmed); ok {
			switch strings.ToLower(key) {
			case "status":
				meta.statusValues = append(meta.statusValues, strings.ToUpper(value))
			case "priority":
				meta.priorityRaw = value
				meta.hasPriority = true
			case "package":
				if meta.packageDeclared && meta.packageID != value {
					meta.packageAmbiguous = true
					meta.packageID = ""
				} else if !meta.packageAmbiguous {
					meta.packageDeclared = true
					meta.packageID = value
				}
			}
		}
	}

	return meta
}

// classifySection maps a heading to the selector section it controls.
func classifySection(heading string) string {
	lower := strings.ToLower(heading)
	switch {
	case strings.Contains(lower, "gate"):
		return "gates"
	case strings.Contains(lower, "dependenc"), strings.Contains(lower, "prerequisit"):
		return "deps"
	default:
		return ""
	}
}

// parseCheckboxItem parses "- [x] text" and "* [x] text" list items.
func parseCheckboxItem(trimmed string) (checkboxItem, bool) {
	var rest string
	switch {
	case strings.HasPrefix(trimmed, "- "):
		rest = trimmed[2:]
	case strings.HasPrefix(trimmed, "* "):
		rest = trimmed[2:]
	default:
		return checkboxItem{}, false
	}

	if len(rest) < 4 || rest[0] != '[' || rest[2] != ']' {
		return checkboxItem{}, false
	}

	marker := rest[1]
	if marker != ' ' && marker != 'x' && marker != 'X' {
		return checkboxItem{}, false
	}

	return checkboxItem{checked: marker == 'x' || marker == 'X', text: strings.TrimSpace(rest[3:])}, true
}

// parseControlField parses a "Key: value" control field line. The key must be
// a bare identifier so prose lines never match.
func parseControlField(trimmed string) (key, value string, ok bool) {
	idx := strings.Index(trimmed, ":")
	if idx <= 0 {
		return "", "", false
	}

	key = trimmed[:idx]
	for _, r := range key {
		if !(r == '_' || r == '-' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')) {
			return "", "", false
		}
	}

	return key, strings.TrimSpace(trimmed[idx+1:]), true
}

// extractDependencyID extracts the referenced task identifier from a dependency
// entry text. The first whitespace-separated token is the reference; trailing
// punctuation is trimmed.
func extractDependencyID(text string) string {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return ""
	}
	return strings.TrimRight(fields[0], ":,.")
}

// ExtractQueuedObjectivesWithEligibility extracts the ordered list of queued
// objectives from state.md content and filters to only those that are fully
// eligible concrete promoted task records. Returns an empty slice when no
// eligible objectives are found.
func ExtractQueuedObjectivesWithEligibility(stateContent string, repoRoot string) []string {
	allObjectives := ExtractQueuedObjectives(stateContent)

	eligible := make([]string, 0)
	selector := NewEligibleTaskSelector(repoRoot)
	state := NewPackageState(extractBootstrapPackageID(stateContent))

	for _, taskID := range allObjectives {
		eligibility, err := selector.CheckEligibility(state, taskID)
		if err != nil {
			continue // Skip on record read error; selection fails closed elsewhere
		}

		if eligibility.IsEligible() {
			eligible = append(eligible, taskID)
		}
	}

	return eligible
}
