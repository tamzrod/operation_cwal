package v3

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"
)

// DefaultEvidenceMaxAge bounds how old verification evidence may be when it is
// consumed for dispatch. Stale evidence requires bounded re-verification and
// never dispatches execution.
const DefaultEvidenceMaxAge = 24 * time.Hour

// validEvidenceHex reports whether s is a well-formed content fingerprint:
// lowercase hex, even length, at least 8 characters. Blank or malformed
// fingerprints are incomplete evidence.
func validEvidenceHex(s string) bool {
	if len(s) < 8 || len(s)%2 != 0 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isDigit := c >= '0' && c <= '9'
		isLowerHex := c >= 'a' && c <= 'f'
		if !isDigit && !isLowerHex {
			return false
		}
	}
	return true
}

// VerificationBinding binds a successful verification to the exact inputs it
// validated: the captured command identity, the immutable source identity, the
// input fingerprints, the environment/policy context, the verified publication
// identity, the explicit exit status of the verified commands and the
// verification time. A binding is only reusable when every component matches;
// any change requires bounded re-verification. Incomplete, malformed, stale or
// failed bindings are never accepted as evidence.
type VerificationBinding struct {
	// CommandIdentity is the captured identity of the verified command (for
	// example its argv fingerprint). A blank command identity is incomplete
	// evidence and never dispatches execution.
	CommandIdentity string `json:"command_identity"`

	// SourceFingerprint is the immutable source identity the verification ran
	// against (for example the published commit SHA, lowercase hex). A blank
	// or malformed source fingerprint is rejected.
	SourceFingerprint string `json:"source_fingerprint"`

	// PublicationIdentity is the verified publication identity (for example
	// the trusted remote SHA or checkpoint publication id). Dispatch requires
	// a verified publication identity; a blank value never dispatches.
	PublicationIdentity string `json:"publication_identity"`

	// InputFingerprints maps input name -> content fingerprint (lowercase hex).
	InputFingerprints map[string]string `json:"input_fingerprints"`

	// EnvironmentPolicy identifies the environment/policy context the
	// verification was performed under (e.g. authority level, budget config).
	EnvironmentPolicy string `json:"environment_policy"`

	// ExitStatus is the actual exit status of the verified commands. Zero means
	// success; any non-zero value is a failure and must never be masked.
	ExitStatus int `json:"exit_status"`

	// ExitRecorded reports whether ExitStatus was explicitly captured from the
	// verified command. An unset zero is an implicit zero and must never be
	// treated as a successful exit.
	ExitRecorded bool `json:"exit_recorded"`

	// VerifiedAt is when the verification succeeded (Unix milliseconds).
	VerifiedAt int64 `json:"verified_at"`
}

// Validate reports whether the binding is complete, well-formed and successful
// evidence: captured command identity, non-blank immutable source and
// publication identities, environment policy, non-empty well-formed input
// fingerprints and an explicitly recorded zero exit status. It never treats an
// implicit zero exit as success.
func (vb *VerificationBinding) Validate() error {
	if vb == nil {
		return fmt.Errorf("verification binding missing")
	}
	if strings.TrimSpace(vb.CommandIdentity) == "" {
		return fmt.Errorf("command identity missing")
	}
	if strings.TrimSpace(vb.SourceFingerprint) == "" {
		return fmt.Errorf("source fingerprint blank")
	}
	if !validEvidenceHex(vb.SourceFingerprint) {
		return fmt.Errorf("source fingerprint malformed: %q", vb.SourceFingerprint)
	}
	if strings.TrimSpace(vb.PublicationIdentity) == "" {
		return fmt.Errorf("publication identity missing")
	}
	if strings.TrimSpace(vb.EnvironmentPolicy) == "" {
		return fmt.Errorf("environment policy missing")
	}
	if len(vb.InputFingerprints) == 0 {
		return fmt.Errorf("input fingerprints missing")
	}
	keys := make([]string, 0, len(vb.InputFingerprints))
	for k := range vb.InputFingerprints {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if strings.TrimSpace(k) == "" {
			return fmt.Errorf("input fingerprint name blank")
		}
		if !validEvidenceHex(vb.InputFingerprints[k]) {
			return fmt.Errorf("input fingerprint %q malformed: %q", k, vb.InputFingerprints[k])
		}
	}
	if !vb.ExitRecorded {
		return fmt.Errorf("exit status not explicitly recorded (implicit zero)")
	}
	if vb.ExitStatus != 0 {
		return fmt.Errorf("verification failed with exit status %d", vb.ExitStatus)
	}
	return nil
}

// ValidateCapturedEvidence checks the captured verification evidence that does
// not depend on the publication identity: explicit successful exit, captured
// command identity, immutable source fingerprint, environment policy and input
// fingerprints (MT06). The publication identity is bound only by the verified
// publication at resolution time; a binding that passes this check but lacks a
// publication identity still cannot dispatch until ResolveTransition binds one.
func (vb *VerificationBinding) ValidateCapturedEvidence() error {
	if vb == nil {
		return fmt.Errorf("verification evidence missing")
	}
	if strings.TrimSpace(vb.CommandIdentity) == "" {
		return fmt.Errorf("command identity missing")
	}
	if !validEvidenceHex(vb.SourceFingerprint) {
		if strings.TrimSpace(vb.SourceFingerprint) == "" {
			return fmt.Errorf("source fingerprint blank")
		}
		return fmt.Errorf("source fingerprint malformed: %q", vb.SourceFingerprint)
	}
	if strings.TrimSpace(vb.EnvironmentPolicy) == "" {
		return fmt.Errorf("environment policy missing")
	}
	if len(vb.InputFingerprints) == 0 {
		return fmt.Errorf("input fingerprints missing")
	}
	keys := make([]string, 0, len(vb.InputFingerprints))
	for k := range vb.InputFingerprints {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if strings.TrimSpace(k) == "" {
			return fmt.Errorf("input fingerprint name blank")
		}
		if !validEvidenceHex(vb.InputFingerprints[k]) {
			return fmt.Errorf("input fingerprint %q malformed: %q", k, vb.InputFingerprints[k])
		}
	}
	if !vb.ExitRecorded {
		return fmt.Errorf("exit status not explicitly recorded (implicit zero)")
	}
	if vb.ExitStatus != 0 {
		return fmt.Errorf("verification failed with exit status %d", vb.ExitStatus)
	}
	return nil
}

// ComputeBindingFingerprint returns a deterministic fingerprint of the binding
// components: captured command identity, immutable source identity, verified
// publication identity, sorted input fingerprints, environment/policy and the
// explicit exit status. Two bindings with identical fingerprints validated
// identical inputs under identical policy and exit status. The verification
// time is deliberately excluded: it records when, not what, was verified.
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
		"command="+vb.CommandIdentity,
		"source="+vb.SourceFingerprint,
		"publication="+vb.PublicationIdentity,
		"policy="+vb.EnvironmentPolicy,
		fmt.Sprintf("exit=%d", vb.ExitStatus),
	)

	combined := strings.Join(parts, "|")
	hash := sha256.Sum256([]byte(combined))
	return hex.EncodeToString(hash[:])
}

// Matches reports whether other validates the same inputs, command identity,
// source, publication identity, policy and exit status as this binding. A nil,
// incomplete, malformed or failed binding never matches: unknown or untrusted
// evidence requires bounded verification rather than reuse.
func (vb *VerificationBinding) Matches(other *VerificationBinding) bool {
	if vb == nil || other == nil {
		return false
	}
	if len(vb.InputFingerprints) == 0 || len(other.InputFingerprints) == 0 {
		return false
	}
	if !vb.ExitRecorded || !other.ExitRecorded {
		// Only explicitly recorded exits are evidence.
		return false
	}
	if vb.ExitStatus != 0 || other.ExitStatus != 0 {
		// Only successful verifications are reusable.
		return false
	}
	if vb.Validate() != nil || other.Validate() != nil {
		// Incomplete or malformed evidence never matches.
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
// successful verification to captured command identity, immutable source,
// input fingerprints, environment/policy, verified publication identity,
// explicit exit status and verification time, and it never introduces a new
// subsystem or governance layer.
type VerificationTransitionRegistry struct {
	// verified holds the last successful binding per publication key
	// (checkpoint number + task identity).
	verified map[string]*VerificationBinding

	// verificationHistory records recent verification fingerprints in order to
	// detect repetition on unchanged progress.
	verificationHistory []string

	// maxHistory bounds the repetition window.
	maxHistory int

	// maxEvidenceAge bounds how old verification evidence may be when consumed.
	maxEvidenceAge time.Duration

	// now supplies the current time for freshness checks; nil means time.Now.
	now func() time.Time
}

// NewVerificationTransitionRegistry creates a registry with a bounded history
// and the default evidence freshness bound.
func NewVerificationTransitionRegistry(maxHistory int) *VerificationTransitionRegistry {
	return NewVerificationTransitionRegistryWithPolicy(maxHistory, DefaultEvidenceMaxAge, nil)
}

// NewVerificationTransitionRegistryWithPolicy creates a registry with an
// explicit evidence freshness bound and clock for deterministic verification
// and recovery testing. A non-positive maxEvidenceAge falls back to the
// default; a nil now falls back to time.Now.
func NewVerificationTransitionRegistryWithPolicy(maxHistory int, maxEvidenceAge time.Duration, now func() time.Time) *VerificationTransitionRegistry {
	if maxHistory <= 0 {
		maxHistory = 10
	}
	if maxEvidenceAge <= 0 {
		maxEvidenceAge = DefaultEvidenceMaxAge
	}
	if now == nil {
		now = time.Now
	}
	return &VerificationTransitionRegistry{
		verified:            make(map[string]*VerificationBinding),
		verificationHistory: make([]string, 0, maxHistory),
		maxHistory:          maxHistory,
		maxEvidenceAge:      maxEvidenceAge,
		now:                 now,
	}
}

// evidenceFreshnessError reports why verification evidence cannot be consumed:
// a missing verification time, a future timestamp or an age beyond the bounded
// freshness window.
func (r *VerificationTransitionRegistry) evidenceFreshnessError(binding *VerificationBinding) error {
	if binding.VerifiedAt <= 0 {
		return fmt.Errorf("verification time missing")
	}
	verifiedAt := time.UnixMilli(binding.VerifiedAt)
	current := r.now()
	if verifiedAt.After(current) {
		return fmt.Errorf("verification time is in the future")
	}
	if age := current.Sub(verifiedAt); age > r.maxEvidenceAge {
		return fmt.Errorf("verification evidence stale (age %s exceeds bound %s)", age, r.maxEvidenceAge)
	}
	return nil
}

// RecordVerifiedPublication records a successful verification binding for the
// given publication key. Only complete, well-formed, fresh and successful
// evidence is accepted; anything else is rejected without mutation. It returns
// whether this recording is a repeat of an already-verified identical binding
// (unchanged inputs, command identity, source, publication identity, policy
// and exit status).
func (r *VerificationTransitionRegistry) RecordVerifiedPublication(key string, binding *VerificationBinding) bool {
	if r == nil || key == "" || binding == nil {
		return false
	}
	if err := binding.Validate(); err != nil {
		return false
	}
	if err := r.evidenceFreshnessError(binding); err != nil {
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
// with a concrete reason. Unknown, incomplete, malformed, stale or failed
// evidence cannot dispatch execution; it stops with a precise reason requiring
// bounded verification. The next action is validated before the replay key is
// consumed, so a rejected request never burns the key and a corrected valid
// request remains usable exactly once.
func (r *VerificationTransitionRegistry) ResolveTransition(key string, binding *VerificationBinding, nextAction string) TransitionDecision {
	if r == nil || key == "" {
		return TransitionDecision{Stop: true, Reason: "invalid transition request"}
	}

	if binding == nil {
		// Missing evidence cannot dispatch execution. Stop with a precise
		// reason requiring bounded verification before any advancement.
		return TransitionDecision{
			Stop:   true,
			Reason: "verification evidence missing; bounded verification required before dispatch",
		}
	}

	if !binding.ExitRecorded {
		// An implicit zero exit is not evidence of success.
		return TransitionDecision{
			Stop:   true,
			Reason: "exit status not explicitly recorded (implicit zero); bounded verification required before dispatch",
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

	if err := binding.Validate(); err != nil {
		// Incomplete or malformed evidence (blank source, missing command or
		// publication identity, missing policy, malformed fingerprints) cannot
		// dispatch execution.
		return TransitionDecision{
			Stop:   true,
			Reason: fmt.Sprintf("verification evidence incomplete or malformed (%s); bounded verification required before dispatch", err),
		}
	}

	if err := r.evidenceFreshnessError(binding); err != nil {
		// Stale or missing verification time cannot dispatch execution.
		return TransitionDecision{
			Stop:   true,
			Reason: fmt.Sprintf("%s; bounded re-verification required before dispatch", err),
		}
	}

	if strings.TrimSpace(nextAction) == "" {
		// Validate the next action before consuming the replay key: an empty
		// action stops explicitly without burning the key, so a corrected valid
		// request remains usable exactly once.
		return TransitionDecision{
			Stop:   true,
			Reason: "no next authorized action available",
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