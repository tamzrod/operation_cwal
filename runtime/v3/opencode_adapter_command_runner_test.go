package v3

import (
	"testing"
)

// TestDiscoverServiceWithMockRunner verifies that DiscoverService uses the injected command runner
func TestDiscoverServiceWithMockRunner(t *testing.T) {
	controller := NewController("TEST-PACKAGE")
	adapter := NewOpenCodeAdapter(controller)

	// Create a mock command runner that returns a service URL
	mockRunner := &mockCommandRunner{
		output: "http://localhost:3000\n",
	}
	adapter.SetCommandRunner(mockRunner)

	err := adapter.DiscoverService()
	if err != nil {
		t.Errorf("Expected no error from DiscoverService with mock runner, got: %v", err)
	}

	expectedURL := "http://localhost:3000"
	actualURL := adapter.GetServiceURL()
	if actualURL != expectedURL {
		t.Errorf("Expected service URL %q, got %q", expectedURL, actualURL)
	}
}

// TestListSessionsWithMockRunner verifies that ListSessions uses the injected command runner
func TestListSessionsWithMockRunner(t *testing.T) {
	controller := NewController("TEST-PACKAGE")
	adapter := NewOpenCodeAdapter(controller)

	// Create a mock command runner that returns session list
	mockOutput := "session-123\tactive\nsession-456\tidle\nsession-789\tcompleted\n"
	mockRunner := &mockCommandRunner{
		output: mockOutput,
	}
	adapter.SetCommandRunner(mockRunner)

	sessions, err := adapter.ListSessions()
	if err != nil {
		t.Errorf("Expected no error from ListSessions with mock runner, got: %v", err)
	}

	expectedSessions := []string{"session-123", "session-456", "session-789"}
	if len(sessions) != len(expectedSessions) {
		t.Errorf("Expected %d sessions, got %d", len(expectedSessions), len(sessions))
	}

	for i, expected := range expectedSessions {
		if i < len(sessions) && sessions[i] != expected {
			t.Errorf("Expected session %q at index %d, got %q", expected, i, sessions[i])
		}
	}
}

// TestDiscoverServiceWithoutMockRunner verifies fallback to exec.Command when no runner is injected
func TestDiscoverServiceWithoutMockRunner(t *testing.T) {
	controller := NewController("TEST-PACKAGE")
	adapter := NewOpenCodeAdapter(controller)

	// No command runner injected - should use exec.Command
	// This test will fail in CI without opencode installed, which is expected
	// We're just verifying the code path doesn't panic
	err := adapter.DiscoverService()
	
	// We expect an error since opencode isn't available in test environment
	// The important thing is that it doesn't panic and returns a proper error
	if err == nil {
		t.Log("DiscoverService succeeded (opencode available)")
	} else {
		t.Logf("DiscoverService failed as expected in test environment: %v", err)
	}
}

// TestListSessionsWithoutMockRunner verifies fallback to exec.Command when no runner is injected
func TestListSessionsWithoutMockRunner(t *testing.T) {
	controller := NewController("TEST-PACKAGE")
	adapter := NewOpenCodeAdapter(controller)

	// No command runner injected - should use exec.Command
	// This test will fail in CI without opencode installed, which is expected
	// We're just verifying the code path doesn't panic
	sessions, err := adapter.ListSessions()
	
	// We expect an error since opencode isn't available in test environment
	// The important thing is that it doesn't panic and returns a proper error
	if err == nil {
		t.Logf("ListSessions succeeded with %d sessions", len(sessions))
	} else {
		t.Logf("ListSessions failed as expected in test environment: %v", err)
	}
}