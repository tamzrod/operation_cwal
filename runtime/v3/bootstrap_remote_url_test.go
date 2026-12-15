package v3

import (
	"strings"
	"testing"
)

func TestParseBootstrapRepositoryName(t *testing.T) {
	tests := []struct {
		name      string
		remoteURL string
		want      string
		wantErr   string
	}{
		{
			name:      "https",
			remoteURL: "https://github.com/tamzrod/operation_cwal.git",
			want:      "tamzrod/operation_cwal",
		},
		{
			name:      "https without suffix",
			remoteURL: "https://github.com/tamzrod/operation_cwal",
			want:      "tamzrod/operation_cwal",
		},
		{
			name:      "https trailing slash",
			remoteURL: "https://github.com/tamzrod/operation_cwal.git/",
			want:      "tamzrod/operation_cwal",
		},
		{
			name:      "https with credentials",
			remoteURL: "https://user:secret@github.com/tamzrod/operation_cwal.git",
			want:      "tamzrod/operation_cwal",
		},
		{
			name:      "ssh scheme",
			remoteURL: "ssh://git@github.com/tamzrod/operation_cwal.git",
			want:      "tamzrod/operation_cwal",
		},
		{
			name:      "scp-like ssh",
			remoteURL: "git@github.com:tamzrod/operation_cwal.git",
			want:      "tamzrod/operation_cwal",
		},
		{
			name:      "scp-like without suffix",
			remoteURL: "git@github.com:tamzrod/operation_cwal",
			want:      "tamzrod/operation_cwal",
		},
		{
			name:      "local path",
			remoteURL: "/srv/git/tamzrod/operation_cwal.git",
			want:      "tamzrod/operation_cwal",
		},
		{
			name:      "empty",
			remoteURL: "   ",
			wantErr:   "remote URL is empty",
		},
		{
			name:      "no repository path",
			remoteURL: "https://github.com/",
			wantErr:   "unexpected remote URL format",
		},
		{
			name:      "single path segment",
			remoteURL: "https://github.com/operation_cwal.git",
			wantErr:   "unexpected remote URL format",
		},
		{
			name:      "nested scheme path is ambiguous",
			remoteURL: "https://gitlab.com/group/sub/repo.git",
			wantErr:   "ambiguous remote URL",
		},
		{
			name:      "deep ssh scheme path is ambiguous",
			remoteURL: "ssh://git@host/a/b/c/repo.git",
			wantErr:   "ambiguous remote URL",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseBootstrapRepositoryName(tt.remoteURL)
			if tt.wantErr != "" {
				if err == nil {
					t.Fatalf("expected error containing %q, got %q", tt.wantErr, got)
				}
				if !strings.Contains(err.Error(), tt.wantErr) {
					t.Errorf("error %q does not contain %q", err.Error(), tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("parseBootstrapRepositoryName(%q) = %q, want %q", tt.remoteURL, got, tt.want)
			}
		})
	}
}
