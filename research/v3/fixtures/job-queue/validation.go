package main

import (
	"fmt"
	"strings"
)

// validateJob validates a job specification
func validateJob(job *Job) error {
	if job.ID == "" {
		return fmt.Errorf("job ID is required")
	}

	if job.Type == "" {
		return fmt.Errorf("job type is required")
	}

	// Validate job type
	validTypes := map[string]bool{
		"echo":    true,
		"fail":    true,
		"compute": true,
	}
	if !validTypes[job.Type] {
		return fmt.Errorf("invalid job type: %s (must be echo, fail, or compute)", job.Type)
	}

	// Type-specific validation
	switch job.Type {
	case "compute":
		if job.Payload == "" {
			return fmt.Errorf("compute jobs require a numeric payload")
		}
		// Simple numeric check (could be enhanced)
		if !isNumericString(job.Payload) {
			return fmt.Errorf("compute job payload must be numeric: %s", job.Payload)
		}
	}

	// Check for suspicious content (basic security)
	if containsSuspiciousContent(job.Payload) {
		return fmt.Errorf("job payload contains suspicious content")
	}

	return nil
}

// isNumericString checks if a string represents a number
func isNumericString(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !((r >= '0' && r <= '9') || r == '.' || r == '-') {
			return false
		}
	}
	return true
}

// containsSuspiciousContent checks for potentially dangerous content
func containsSuspiciousContent(s string) bool {
	suspicious := []string{
		"../",    // Path traversal
		";",      // Command injection
		"|",      // Pipe injection
		"`",      // Backtick execution
		"$(",     // Command substitution
	}

	s = strings.ToLower(s)
	for _, pattern := range suspicious {
		if strings.Contains(s, pattern) {
			return true
		}
	}

	return false
}