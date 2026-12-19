package v3

import (
	"context"
	"strings"
	"testing"
)

func TestValidateBootstrapConfig(t *testing.T) {
	tests := []struct {
		name        string
		config      *BootstrapConfig
		wantErrPart string
	}{
		{
			name: "valid configuration",
			config: &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
				PackageID:     "V3-P001",
				TargetTokens:  20000,
				WarningTokens: 16000,
			},
		},
		{
			name: "local only without branch or upstream",
			config: &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
				PackageID:     "V3-P001",
				TargetTokens:  20000,
				WarningTokens: 16000,
			},
		},
		{
			name:        "nil config",
			config:      nil,
			wantErrPart: "bootstrap config is nil",
		},
		{
			name: "empty package ID",
			config: &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
				TargetTokens:  20000,
				WarningTokens: 16000,
			},
			wantErrPart: "package ID is empty",
		},
		{
			name: "whitespace package ID",
			config: &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
				PackageID:     "   ",
				TargetTokens:  20000,
				WarningTokens: 16000,
			},
			wantErrPart: "package ID is empty",
		},
		{
			name: "zero target tokens",
			config: &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
				PackageID:     "V3-P001",
				TargetTokens:  0,
				WarningTokens: 0,
			},
			wantErrPart: "target tokens must be positive",
		},
		{
			name: "negative target tokens",
			config: &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
				PackageID:     "V3-P001",
				TargetTokens:  -1,
				WarningTokens: 1,
			},
			wantErrPart: "target tokens must be positive",
		},
		{
			name: "zero warning tokens",
			config: &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
				PackageID:     "V3-P001",
				TargetTokens:  20000,
				WarningTokens: 0,
			},
			wantErrPart: "warning tokens must be positive",
		},
		{
			name: "negative warning tokens",
			config: &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
				PackageID:     "V3-P001",
				TargetTokens:  20000,
				WarningTokens: -5,
			},
			wantErrPart: "warning tokens must be positive",
		},
		{
			name: "warning equal to target",
			config: &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
				PackageID:     "V3-P001",
				TargetTokens:  20000,
				WarningTokens: 20000,
			},
			wantErrPart: "must be below target tokens",
		},
		{
			name: "warning above target",
			config: &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
				PackageID:     "V3-P001",
				TargetTokens:  20000,
				WarningTokens: 25000,
			},
			wantErrPart: "must be below target tokens",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateBootstrapConfig(tt.config)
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

// TestBootstrapNilConfigDoesNotPanic exercises the production entry point with a
// nil config. Validation must run first so the packet is BLOCKED with a precise
// reason rather than panicking on a nil dereference.
func TestBootstrapNilConfigDoesNotPanic(t *testing.T) {
	var packet *BootstrapPacket
	var err error

	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("Bootstrap panicked on nil config: %v", r)
			}
		}()
		packet, err = Bootstrap(context.Background(), nil)
	}()

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if packet == nil {
		t.Fatal("expected a BLOCKED packet, got nil")
	}
	if packet.Status != "BLOCKED" {
		t.Errorf("status = %q, want BLOCKED", packet.Status)
	}
	if !strings.Contains(packet.Reason, "bootstrap config is nil") {
		t.Errorf("reason %q does not identify nil config", packet.Reason)
	}
}

// TestBootstrapInvalidConfigDoesNotTouchGit ensures invalid configuration is
// rejected before Git or filesystem work, so it can run deterministically in a
// directory that is not a repository.
func TestBootstrapInvalidConfigDoesNotTouchGit(t *testing.T) {
	t.Chdir(t.TempDir())

	packet, err := Bootstrap(context.Background(), &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
		PackageID:     "V3-P001",
		TargetTokens:  20000,
		WarningTokens: 20000,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if packet == nil || packet.Status != "BLOCKED" {
		t.Fatalf("expected BLOCKED packet, got %+v", packet)
	}
	if !strings.Contains(packet.Reason, "must be below target tokens") {
		t.Errorf("reason %q does not identify inverted thresholds", packet.Reason)
	}
}
