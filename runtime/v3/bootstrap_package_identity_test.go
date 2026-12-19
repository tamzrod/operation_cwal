package v3

import (
	"strings"
	"testing"
)

func TestValidateBootstrapPackageID(t *testing.T) {
	const stateTemplate = `# CWAL V2 State
Version: 2
Package ID: %s
Execution: ARMED_AUTONOMOUS
## CURRENT
Task: V3-P001-R6-EXAMPLE
`

	tests := []struct {
		name        string
		config      *BootstrapConfig
		state       string
		wantErrPart string
	}{
		{
			name:   "matching package ID",
			config: &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", PackageID: "V3-P001"},
			state:  strings.Replace(stateTemplate, "%s", "V3-P001", 1),
		},
		{
			name:        "mismatched package ID",
			config:      &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", PackageID: "V3-P002"},
			state:       strings.Replace(stateTemplate, "%s", "V3-P001", 1),
			wantErrPart: "unexpected state package ID",
		},
		{
			name:        "missing package ID",
			config:      &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", PackageID: "V3-P001"},
			state:       "# CWAL V2 State\nExecution: ARMED_AUTONOMOUS\n",
			wantErrPart: "no Package ID found in state",
		},
		{
			name:        "empty package ID value",
			config:      &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", PackageID: "V3-P001"},
			state:       "Package ID:\n",
			wantErrPart: "no Package ID found in state",
		},
		{
			name:        "whitespace package ID value",
			config:      &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", PackageID: "V3-P001"},
			state:       "Package ID:   \n",
			wantErrPart: "no Package ID found in state",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateBootstrapPackageID(tt.config, tt.state)
			if tt.wantErrPart == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected error containing %q", tt.wantErrPart)
			}
			if !strings.Contains(err.Error(), tt.wantErrPart) {
				t.Errorf("error %q does not contain %q", err.Error(), tt.wantErrPart)
			}
		})
	}
}

func TestExtractBootstrapPackageID(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{name: "present", content: "Package ID: V3-P001\n", want: "V3-P001"},
		{name: "trimmed", content: "Package ID:   V3-P001  \n", want: "V3-P001"},
		{name: "missing", content: "Version: 2\n", want: ""},
		{name: "empty", content: "Package ID:\n", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := extractBootstrapPackageID(tt.content); got != tt.want {
				t.Errorf("extractBootstrapPackageID() = %q, want %q", got, tt.want)
			}
		})
	}
}
