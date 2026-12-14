package main

import (
	"testing"
)

// TestInvalidTargetTokens verifies that negative or zero target tokens are rejected
func TestInvalidTargetTokens(t *testing.T) {
	testCases := []struct {
		name         string
		targetTokens int
	}{
		{"negative target tokens", -100},
		{"zero target tokens", 0},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := &RuntimeConfig{
				PackageID:     "TEST-PACKAGE",
				TargetTokens:  tc.targetTokens,
				WarningTokens: 16000,
				MaxRetries:    3,
			}

			_, err := NewRuntime(config)
			if err == nil {
				t.Errorf("Expected error for %s, got nil", tc.name)
			} else {
				t.Logf("Correctly rejected %s: %v", tc.name, err)
			}
		})
	}
}

// TestInvalidWarningTokens verifies that negative, zero, or warning>=target tokens are rejected
func TestInvalidWarningTokens(t *testing.T) {
	testCases := []struct {
		name          string
		targetTokens  int
		warningTokens int
	}{
		{"negative warning tokens", 20000, -100},
		{"zero warning tokens", 20000, 0},
		{"warning equals target", 20000, 20000},
		{"warning greater than target", 20000, 25000},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := &RuntimeConfig{
				PackageID:     "TEST-PACKAGE",
				TargetTokens:  tc.targetTokens,
				WarningTokens: tc.warningTokens,
				MaxRetries:    3,
			}

			_, err := NewRuntime(config)
			if err == nil {
				t.Errorf("Expected error for %s, got nil", tc.name)
			} else {
				t.Logf("Correctly rejected %s: %v", tc.name, err)
			}
		})
	}
}

// TestInvalidMaxRetries verifies that negative max retries are rejected
func TestInvalidMaxRetries(t *testing.T) {
	config := &RuntimeConfig{
		PackageID:     "TEST-PACKAGE",
		TargetTokens:  20000,
		WarningTokens: 16000,
		MaxRetries:    -1,
	}

	_, err := NewRuntime(config)
	if err == nil {
		t.Error("Expected error for negative max retries, got nil")
	} else {
		t.Logf("Correctly rejected negative max retries: %v", err)
	}
}

// TestValidConfiguration verifies that valid configuration is accepted
func TestValidConfiguration(t *testing.T) {
	testCases := []struct {
		name          string
		targetTokens  int
		warningTokens int
		maxRetries    int
	}{
		{"standard configuration", 20000, 16000, 3},
		{"minimal valid values", 2, 1, 0},
		{"large values", 100000, 80000, 10},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := &RuntimeConfig{
				PackageID:     "TEST-PACKAGE",
				TargetTokens:  tc.targetTokens,
				WarningTokens: tc.warningTokens,
				MaxRetries:    tc.maxRetries,
			}

			runtime, err := NewRuntime(config)
			if err != nil {
				t.Errorf("Expected no error for %s, got: %v", tc.name, err)
			}
			if runtime == nil {
				t.Errorf("Expected runtime instance for %s, got nil", tc.name)
			} else {
				t.Logf("Correctly accepted %s", tc.name)
			}
		})
	}
}

// TestZeroMaxRetriesIsAllowed verifies that zero max retries is valid (no retries)
func TestZeroMaxRetriesIsAllowed(t *testing.T) {
	config := &RuntimeConfig{
		PackageID:     "TEST-PACKAGE",
		TargetTokens:  20000,
		WarningTokens: 16000,
		MaxRetries:    0,
	}

	runtime, err := NewRuntime(config)
	if err != nil {
		t.Errorf("Expected no error for zero max retries, got: %v", err)
	}
	if runtime == nil {
		t.Error("Expected runtime instance for zero max retries, got nil")
	} else {
		t.Log("Correctly accepted zero max retries")
	}
}
