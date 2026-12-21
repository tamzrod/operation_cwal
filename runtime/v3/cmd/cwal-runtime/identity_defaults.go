package main

import (
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

// Resolve defaults from committed state at the actual Git root. Explicit
// settings constrain that identity and cannot silently replace it.
func resolveIdentityDefaults(config *RuntimeConfig) error {
	if config == nil {
		return fmt.Errorf("identity defaults: nil configuration")
	}
	content, err := exec.Command("git", "cat-file", "blob", "HEAD:workflow/v3/state.md").Output()
	if err != nil {
		return fmt.Errorf("identity defaults: missing committed V3 state: %w", err)
	}
	body, _, _ := strings.Cut(string(content), "## CURRENT")
	apply := func(field *string, key string) error {
		value, err := stateField(body, key)
		if err != nil {
			return err
		}
		if *field != "" && *field != value {
			return fmt.Errorf("configured %s differs from committed state", key)
		}
		*field = value
		return nil
	}
	if err := apply(&config.PackageID, "Package ID"); err != nil {
		return err
	}
	if err := apply(&config.Branch, "Branch"); err != nil {
		return err
	}
	if err := apply(&config.TrustedRepository, "Target repository"); err != nil {
		return err
	}
	if err := apply(&config.TrustedUpstream, "Trusted upstream"); err != nil {
		return err
	}
	remote, branch, ok := strings.Cut(config.TrustedUpstream, "/")
	if !ok || remote != "origin" || branch != config.Branch {
		return fmt.Errorf("trusted upstream does not match origin and branch")
	}
	return nil
}

// stateField returns the unique non-empty value declared for key in a V3
// state record body. A missing, ambiguous or empty declaration is an error:
// identity is never guessed from a partial or duplicated record.
func stateField(body, key string) (string, error) {
	re := regexp.MustCompile(`(?m)^[ \t]*` + regexp.QuoteMeta(key) + `:[ \t]*(.*)$`)
	matches := re.FindAllStringSubmatch(body, -1)
	switch len(matches) {
	case 0:
		return "", fmt.Errorf("identity defaults: state record declares no %q field", key)
	case 1:
	default:
		return "", fmt.Errorf("identity defaults: state record declares %q %d times", key, len(matches))
	}
	value := strings.TrimSpace(matches[0][1])
	if value == "" {
		return "", fmt.Errorf("identity defaults: state record %q field is empty", key)
	}
	return value, nil
}
