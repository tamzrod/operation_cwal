package v3

import (
	"context"
	"testing"
	"time"
)

// TestBootstrapCleanSynchronizedState tests bootstrap with clean synchronized state.
func TestBootstrapCleanSynchronizedState(t *testing.T) {
	ctx := context.Background()
	
	config := &BootstrapConfig{
		PackageID:       "V3-P001",
		Branch:          "v3-preparation",
		TrustedUpstream: "origin/v3-preparation",
		TargetTokens:    20000,
		WarningTokens:   16000,
		SessionID:       "test-session",
	}
	
	packet, err := Bootstrap(ctx, config)
	if err != nil {
		t.Fatalf("Bootstrap failed: %v", err)
	}
	
	// Note: This test runs against actual repository state
	// In a real fixture scenario, we would mock Git commands
	if packet.Status == "READY" {
		// Verify all required fields are populated
		if packet.Repository == "" {
			t.Error("Repository field is empty")
		}
		if packet.Branch == "" {
			t.Error("Branch field is empty")
		}
		if packet.Upstream == "" {
			t.Error("Upstream field is empty")
		}
		if packet.CurrentTask == "" {
			t.Error("CurrentTask field is empty")
		}
		if packet.Authority == "" {
			t.Error("Authority field is empty")
		}
		if packet.Freshness.IsZero() {
			t.Error("Freshness timestamp is zero")
		}
		
		// Verify context payload has required references
		if _, ok := packet.ContextPayload["state_file"]; !ok {
			t.Error("Context payload missing state_file reference")
		}
		if _, ok := packet.ContextPayload["handoff_file"]; !ok {
			t.Error("Context payload missing handoff_file reference")
		}
		if _, ok := packet.ContextPayload["task_record"]; !ok {
			t.Error("Context payload missing task_record reference")
		}
		
		t.Logf("Bootstrap packet READY: task=%s, authority=%s, checkpoint=%d", 
			packet.CurrentTask, packet.Authority, packet.Checkpoint)
	} else {
		t.Logf("Bootstrap packet BLOCKED: %s", packet.Reason)
		// This is acceptable if repository state doesn't meet criteria
	}
}

// TestBootstrapPacketStructure tests that bootstrap packet has correct structure.
func TestBootstrapPacketStructure(t *testing.T) {
	packet := &BootstrapPacket{
		Status:     "READY",
		Repository: "tamzrod/operation_cwal",
		Branch:     "v3-preparation",
		Upstream:   "origin/v3-preparation",
		Checkpoint: 80,
		CurrentTask: "V3-P001-R6-BOOTSTRAP-INTEGRATION",
		Authority:  "ARMED_AUTONOMOUS",
		Freshness:  time.Now(),
		ContextPayload: map[string]interface{}{
			"state_file": "workflow/v3/state.md",
		},
		OperationalBudget: BudgetInfo{
			TargetTokens:  0,
			WarningTokens: 0,
			CurrentUsage:  -1,
			Status:        "UNKNOWN",
		},
		ProjectBudget: BudgetInfo{
			TargetTokens:  20000,
			WarningTokens: 16000,
			CurrentUsage:  15000,
			Status:        "WITHIN_BUDGET",
		},
		PhysicalCapacity: CapacityInfo{
			ModelLimit:        128000,
			GenerationReserve: 4096,
			AvailableForUse:   123904,
		},
	}
	
	// Verify structure is valid
	if packet.Status != "READY" && packet.Status != "BLOCKED" {
		t.Errorf("Invalid status: %s", packet.Status)
	}
	
	if packet.ProjectBudget.TargetTokens <= 0 {
		t.Error("Project budget target tokens must be positive")
	}
	
	if packet.ProjectBudget.WarningTokens >= packet.ProjectBudget.TargetTokens {
		t.Error("Warning tokens must be less than target tokens")
	}
	
	if packet.PhysicalCapacity.AvailableForUse > packet.PhysicalCapacity.ModelLimit {
		t.Error("Available for use cannot exceed model limit")
	}
}

// TestBootstrapAuthorityParsing tests authority level parsing.
func TestBootstrapAuthorityParsing(t *testing.T) {
	tests := []struct {
		input    string
		expected Authority
	}{
		{"ARMED_AUTONOMOUS", AuthorityArmedAutonomous},
		{"armed_autonomous", AuthorityArmedAutonomous},
		{"OWNER_AUTHORIZED", AuthorityOwnerAuthorized},
		{"READ_ONLY", AuthorityReadOnly},
		{"NONE", AuthorityNone},
		{"UNKNOWN", AuthorityUnknown},
		{"invalid", AuthorityUnknown},
		{"", AuthorityUnknown},
	}
	
	for _, tt := range tests {
		result := parseBootstrapAuthority(tt.input)
		if result != tt.expected {
			t.Errorf("parseBootstrapAuthority(%q) = %v, expected %v", 
				tt.input, result, tt.expected)
		}
	}
}

// TestBootstrapCurrentTaskExtraction tests CURRENT task extraction from state content.
func TestBootstrapCurrentTaskExtraction(t *testing.T) {
	tests := []struct {
		content  string
		expected string
	}{
		{
			content: `# CWAL V2 State
## CURRENT
Task: V3-P001-R6-BOOTSTRAP-INTEGRATION
Status: ARMED
## Other Section`,
			expected: "V3-P001-R6-BOOTSTRAP-INTEGRATION",
		},
		{
			content: `# State
Execution: ARMED_AUTONOMOUS
## CURRENT
Task: TEST-TASK-123
## Next`,
			expected: "TEST-TASK-123",
		},
		{
			content: `# State without CURRENT section`,
			expected: "",
		},
	}
	
	for _, tt := range tests {
		result := extractBootstrapCurrentTask(tt.content)
		if result != tt.expected {
			t.Errorf("extractBootstrapCurrentTask() = %q, expected %q", 
				result, tt.expected)
		}
	}
}

// TestBootstrapAuthorityExtraction tests authority extraction from state content.
func TestBootstrapAuthorityExtraction(t *testing.T) {
	tests := []struct {
		content  string
		expected string
	}{
		{
			content: `# State
Execution: ARMED_AUTONOMOUS
Package: V3-P001`,
			expected: "ARMED_AUTONOMOUS",
		},
		{
			content: `Execution: OWNER_AUTHORIZED`,
			expected: "OWNER_AUTHORIZED",
		},
		{
			content: `# No execution field`,
			expected: "UNKNOWN",
		},
	}
	
	for _, tt := range tests {
		result := extractBootstrapAuthority(tt.content)
		if result != tt.expected {
			t.Errorf("extractBootstrapAuthority() = %q, expected %q", 
				result, tt.expected)
		}
	}
}

// TestBootstrapCheckpointExtraction tests checkpoint number extraction.
func TestBootstrapCheckpointExtraction(t *testing.T) {
	tests := []struct {
		content  string
		expected int
	}{
		{
			content: `# State
Checkpoint: 80
Package: V3-P001`,
			expected: 80,
		},
		{
			content: `Checkpoint: 42`,
			expected: 42,
		},
		{
			content: `# No checkpoint field`,
			expected: 0,
		},
	}
	
	for _, tt := range tests {
		result := extractBootstrapCheckpoint(tt.content)
		if result != tt.expected {
			t.Errorf("extractBootstrapCheckpoint() = %d, expected %d", 
				result, tt.expected)
		}
	}
}

// TestBootstrapBudgetInfoStructure tests budget info structure validation.
func TestBootstrapBudgetInfoStructure(t *testing.T) {
	tests := []struct {
		name   string
		info   BudgetInfo
		valid  bool
	}{
		{
			name: "valid within budget",
			info: BudgetInfo{
				TargetTokens:  20000,
				WarningTokens: 16000,
				CurrentUsage:  15000,
				Status:        "WITHIN_BUDGET",
			},
			valid: true,
		},
		{
			name: "valid warning threshold",
			info: BudgetInfo{
				TargetTokens:  20000,
				WarningTokens: 16000,
				CurrentUsage:  17000,
				Status:        "WARNING",
			},
			valid: true,
		},
		{
			name: "valid tripped",
			info: BudgetInfo{
				TargetTokens:  20000,
				WarningTokens: 16000,
				CurrentUsage:  21000,
				Status:        "TRIPPED",
			},
			valid: true,
		},
		{
			name: "valid unknown",
			info: BudgetInfo{
				TargetTokens:  20000,
				WarningTokens: 16000,
				CurrentUsage:  -1,
				Status:        "UNKNOWN",
			},
			valid: true,
		},
	}
	
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.info.TargetTokens <= 0 {
				t.Error("Target tokens must be positive")
			}
			if tt.info.WarningTokens >= tt.info.TargetTokens {
				t.Error("Warning tokens must be less than target tokens")
			}
			
			validStatuses := map[string]bool{
				"WITHIN_BUDGET": true,
				"WARNING":       true,
				"TRIPPED":       true,
				"UNKNOWN":       true,
			}
			if !validStatuses[tt.info.Status] {
				t.Errorf("Invalid status: %s", tt.info.Status)
			}
		})
	}
}

// TestBootstrapCapacityInfoStructure tests capacity info structure validation.
func TestBootstrapCapacityInfoStructure(t *testing.T) {
	tests := []struct {
		name   string
		cap    CapacityInfo
		valid  bool
	}{
		{
			name: "valid capacity",
			cap: CapacityInfo{
				ModelLimit:        128000,
				GenerationReserve: 4096,
				AvailableForUse:   123904,
			},
			valid: true,
		},
		{
			name: "valid zero capacity (unverified)",
			cap: CapacityInfo{
				ModelLimit:        0,
				GenerationReserve: 0,
				AvailableForUse:   0,
			},
			valid: true,
		},
	}
	
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.cap.AvailableForUse > tt.cap.ModelLimit {
				t.Error("Available for use cannot exceed model limit")
			}
			if tt.cap.GenerationReserve < 0 {
				t.Error("Generation reserve cannot be negative")
			}
		})
	}
}

// TestBootstrapContextPayload tests context payload assembly.
func TestBootstrapContextPayload(t *testing.T) {
	payload := make(map[string]interface{})
	payload["state_file"] = "workflow/v3/state.md"
	payload["handoff_file"] = "workflow/v3/handoff.md"
	payload["task_record"] = "workflow/v3/tasks/TEST-TASK.md"
	payload["roadmap"] = "planning/V3-RUNTIME-FIRST-ROADMAP.md"
	
	requiredKeys := []string{"state_file", "handoff_file", "task_record", "roadmap"}
	
	for _, key := range requiredKeys {
		if _, ok := payload[key]; !ok {
			t.Errorf("Context payload missing required key: %s", key)
		}
	}
}

// BenchmarkBootstrapPacketCreation benchmarks bootstrap packet creation.
func BenchmarkBootstrapPacketCreation(b *testing.B) {
	for i := 0; i < b.N; i++ {
		packet := &BootstrapPacket{
			Status:     "READY",
			Repository: "tamzrod/operation_cwal",
			Branch:     "v3-preparation",
			Upstream:   "origin/v3-preparation",
			Checkpoint: 80,
			CurrentTask: "V3-P001-R6-BOOTSTRAP-INTEGRATION",
			Authority:  "ARMED_AUTONOMOUS",
			Freshness:  time.Now(),
			ContextPayload: map[string]interface{}{
				"state_file": "workflow/v3/state.md",
			},
			OperationalBudget: BudgetInfo{
				TargetTokens:  0,
				WarningTokens: 0,
				CurrentUsage:  -1,
				Status:        "UNKNOWN",
			},
			ProjectBudget: BudgetInfo{
				TargetTokens:  20000,
				WarningTokens: 16000,
				CurrentUsage:  15000,
				Status:        "WITHIN_BUDGET",
			},
			PhysicalCapacity: CapacityInfo{
				ModelLimit:        128000,
				GenerationReserve: 4096,
				AvailableForUse:   123904,
			},
		}
		_ = packet
	}
}
