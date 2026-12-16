package v3

import (
	"strings"
	"testing"
)

func TestValidateBootstrapIdentity(t *testing.T) {
	repo := &RepositoryInfo{Repository: "tamzrod/operation_cwal", Branch: "v3-preparation"}

	tests := []struct {
		name        string
		config      *BootstrapConfig
		upstream    string
		wantErrPart string
	}{
		{
			name:     "matching identity",
			config:   &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", Branch: "v3-preparation", TrustedUpstream: "origin/v3-preparation"},
			upstream: "origin/v3-preparation",
		},
		{
			name:        "branch mismatch",
			config:      &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", Branch: "main", TrustedUpstream: "origin/v3-preparation"},
			upstream:    "origin/v3-preparation",
			wantErrPart: "unexpected branch",
		},
		{
			name:        "upstream mismatch",
			config:      &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", Branch: "v3-preparation", TrustedUpstream: "origin/v3-preparation"},
			upstream:    "origin/main",
			wantErrPart: "unexpected upstream",
		},
		{
			name:        "configured upstream unresolved",
			config:      &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", Branch: "v3-preparation", TrustedUpstream: "origin/v3-preparation"},
			upstream:    "",
			wantErrPart: "could not be resolved",
		},
		{
			name:     "local only without configured upstream",
			config:   &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", Branch: "v3-preparation"},
			upstream: "",
		},
		{
			name:     "unconstrained identity",
			config:   &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", },
			upstream: "origin/main",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateBootstrapIdentity(tt.config, repo, tt.upstream)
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

func TestValidateBootstrapIdentity_NilInputs(t *testing.T) {
	if err := validateBootstrapIdentity(nil, &RepositoryInfo{}, ""); err == nil {
		t.Error("expected error for nil config")
	}
	if err := validateBootstrapIdentity(&BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", }, nil, ""); err == nil {
		t.Error("expected error for nil repository identity")
	}
}
