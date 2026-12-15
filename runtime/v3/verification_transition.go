package v3

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

// VerificationBinding binds a successful verification to the exact inputs it
// validated: the relevant input fingerprints, environment/policy identity and
// the actual exit status of the verified commands. A binding is only reusable
// when every component matches; any change requires bounded re-verification.
type VerificationBinding struct {
	// InputFingerprints maps input name -> content fingerprint (SHA256).
	InputFingerprints map[string]string `json:"input_fingerprints"`

	// EnvironmentPolicy identifies the environment/policy context the
	// verification was performed under (e.g. authority level, budget config).
	EnvironmentPolicy string `json:"environment_policy"`

	// ExitStatus is the actual exit status of the verified commands. Zero means
	// success; any non-zero value is a failure and must never be masked.
	ExitStatus int `json:"exit_status"`

	// VerifiedAt is when the verification succeeded (Unix milliseconds).
	VerifiedAt int64 `json:"verified_at"`
}

// ComputeBindingFingerprint returns a deterministic fingerprint of the binding
// components. Two bindings with identical fingerprints validated identical
// inputs under identical policy and exit status.
func (vb *VerificationBinding) ComputeBindingFingerprint() string {
	if vb == nil {
		return ""
	}

	var parts []string

	// Sorted input fingerprints for determinism.
	keys := make([]string, 0, len(vb.InputFingerprints))
	for k := range vb.InputFingerprints {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%s", k, vb.InputFingerprints[k]))
	}

	parts = append(parts,
		"policy="+vb.EnvironmentPolicy,
		fmt.Sprintf("exit=%d", vb.ExitStatus),
	)

	combined := strings.Join(parts, "|")
	hash := sha256.Sum256([]byte(combined))
	return hex.EncodeToString(hash[:])
}

// Matches reports whether other validates the same inputs, policy and exit
// status as this binding. A nil or empty-fingerprint binding never matches:
// unknown inputs require bounded verification rather than reuse.
func (vb *VerificationBinding) Matches(other *VerificationBinding) bool {
	if vb == nil || other == nil {
		return false
	}
	if len(vb.InputFingerprints) == 0 || len(other.InputFingerprints) == 0 {
		return false
	}
	if vb.ExitStatus != 0 || other.ExitStatus != 0 {
		// Only successful verifications are reusable.
		return false
	}
	return vb.ComputeBindingFingerprint() == other.ComputeBindingFingerprint()
}

// TransitionDecision is the outcome of resolving a verified publication.
type TransitionDecision struct {
	// Advance reports whether the next authorized action should be dispatched.
	Advance bool `json:"advance"`
	// Stop reports whether execution must stop with a concrete reason.
	Stop bool `json:"stop"`
	// Reason explains the decision, including explicit stop reasons.
	Reason string `json:"reason"`
}

// VerificationTransitionRegistry resolves verified publications into exactly
// one next action and detects repeated verification sequences on unchanged
// progress even when command syntax varies. It is deliberately small: it binds
// successful verification to input fingerprints, environment/policy and actual
// exit status, and it never introduces a new subsystem or governance layer.
type VerificationTransitionRegistry struct {
	// verified holds the last successful binding per publication key
	// (checkpoint number + task identity).
	verified map[string]*VerificationBinding

	// verificationHistory records recent verification fingerprints in order to
	// detect repetition on unchanged progress.
	verificationHistory []string

	// maxHistory bounds the repetition window.
	maxHistory int
}

// NewVerificationTransitionRegistry creates a registry with a bounded history.
func NewVerificationTransitionRegistry(maxHistory int) *VerificationTransitionRegistry {
	if maxHistory <= 0 {
		maxHistory = 10
	}
	return &VerificationTransitionRegistry{
		verified:            make(map[string]*VerificationBinding),
		verificationHistory: make([]string, 0, maxHistory),
		maxHistory:          maxHistory,
	}
}

// RecordVerifiedPublication records a successful verification binding for the
// given publication key. It returns whether this recording is a repeat of an
// already-verified identical binding (unchanged inputs, policy and exit status).
func (r *VerificationTransitionRegistry) RecordVerifiedPublication(key string, binding *VerificationBinding) bool {
	if r == nil || key == "" || binding == nil {
		return false
	}

	fingerprint := binding.ComputeBindingFingerprint()

	previous, exists := r.verified[key]
	r.verified[key] = binding

	// Track verification sequence for repetition detection.
	r.verificationHistory = append(r.verificationHistory, fingerprint)
	if len(r.verificationHistory) > r.maxHistory {
		r.verificationHistory = r.verificationHistory[len(r.verificationHistory)-r.maxHistory:]
	}

	if !exists {
		return false
	}
	// A repeat is only reported when the previously verified binding for this
	// key matches the new one; a changed binding under the same key is not a
	// repeat even though the fingerprint sequence may coincide.
	return previous.Matches(binding)
}

// ResolveTransition resolves a verified publication into exactly one next
// action. Unchanged verified inputs do not trigger reruns: the transition is
// resolved once and repeated identical verification yields an explicit stop
// with a concrete reason. Unknown or unbound evidence cannot dispatch execution;
// it stops with a precise reason requiring bounded verification.
func (r *VerificationTransitionRegistry) ResolveTransition(key string, binding *VerificationBinding, nextAction string) TransitionDecision {
	if r == nil || key == "" {
		return TransitionDecision{Stop: true, Reason: "invalid transition request"}
	}

	if binding == nil || len(binding.InputFingerprints) == 0 {
		// Unknown or unbound evidence cannot dispatch execution. Stop with a
		// precise reason requiring bounded verification before any advancement.
		return TransitionDecision{
			Stop:   true,
			Reason: "inputs unknown or unbound; bounded verification required before dispatch",
		}
	}

	if binding.ExitStatus != 0 {
		// Failed verification must never advance; the actual exit status is
		// preserved and surfaced.
		return TransitionDecision{
			Stop:   true,
			Reason: fmt.Sprintf("verification failed with exit status %d", binding.ExitStatus),
		}
	}

	repeat := r.RecordVerifiedPublication(key, binding)
	if repeat {
		// Unchanged verified inputs must not trigger reruns. The publication
		// already advanced exactly once; stop with a concrete reason instead of
		// re-verifying or re-dispatching.
		return TransitionDecision{
			Stop:   true,
			Reason: "publication already verified and resolved for unchanged inputs; no next action",
		}
	}

	if strings.TrimSpace(nextAction) == "" {
		return TransitionDecision{
			Stop:   true,
			Reason: "no next authorized action available",
		}
	}

	return TransitionDecision{
		Advance: true,
		Reason:  fmt.Sprintf("verified publication resolved; dispatching: %s", nextAction),
	}
}

// DetectRepeatedVerification reports whether the recent verification history
// contains a repeated identical fingerprint sequence on unchanged progress.
// Command syntax variants that produce the same binding fingerprint are
// detected; legitimate debugging with changed inputs produces different
// fingerprints and is not flagged.
func (r *VerificationTransitionRegistry) DetectRepeatedVerification() bool {
	if r == nil || len(r.verificationHistory) < 2 {
		return false
	}

	last := r.verificationHistory[len(r.verificationHistory)-1]
	repeats := 0
	for i := len(r.verificationHistory) - 2; i >= 0; i-- {
		if r.verificationHistory[i] == last {
			repeats++
		} else {
			break
		}
	}

	// Two or more consecutive identical verifications on unchanged progress is
	// a repeating non-progress sequence. The first record establishes the
	// baseline; each subsequent identical record is one repetition.
	return repeats >= 1
}

// VerificationHistory returns a copy of the recent verification fingerprints
// for inspection and testing.
func (r *VerificationTransitionRegistry) VerificationHistory() []string {
	if r == nil {
		return nil
	}
	out := make([]string, len(r.verificationHistory))
	copy(out, r.verificationHistory)
	return out
}