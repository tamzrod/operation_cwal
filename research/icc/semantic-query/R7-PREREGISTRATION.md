# R7.1 — Preregistration: Representation effectiveness experiment

Task: ICC-SQ-R7
Package: ICC-SEMANTIC-QUERY-RESEARCH-001
Date: 2026-12-09
Branch: research/icc-semantic-query-engine
Revision: ce1111f (checkpoint 69)

## Objective

Measure representation effectiveness across six R5 formats using identical semantic content, with independent scoring and isolated participant contexts. Determine whether format choice affects comprehension, correctness, or efficiency when semantic content is held constant.

## Local inference configuration

**Endpoint:** http://localhost:8765/v1 (also accessible via 10.8.0.3:8765)
**Model:** Qwen4-35B-A3B-UD-IQ3_S-00001-of-00002.gguf
**API:** OpenAI-compatible chat completions endpoint

**Settings (fixed per comparison):**
- temperature: 0
- max_tokens: 2048
- No streaming
- Single-turn completion (no multi-turn context)

**Verification:** Endpoint accessible and model listed as of 2026-12-09.

## Experimental design

### Formats under test (from R5)

1. **English prose** — natural language paragraph
2. **Structured English** — field-based structured text with explicit labels
3. **Markdown** — formatted markdown with metadata and sections
4. **JSON** — structured data format with explicit keys
5. **Relationship notation** — graph-style notation with parent/source relations
6. **Mixed** — combined format using multiple representations

### Semantic content (held constant)

Single ICC node with:
- Fixed semantic payload (content, constraints, uncertainties, sources)
- Identical information across all six formats
- No format-specific additions or omissions
- Constraints and uncertainty markers preserved in all formats

### Participant isolation

- **Fresh context per run**: Each participant receives only the rendered format, no prior context
- **No orchestrator session reuse**: Participant contexts isolated from research session
- **Independent scoring**: Scoring keys hidden from participant; separate scorer evaluates responses
- **Randomized order**: Format presentation order randomized with recorded seed

### Task structure

**Participant task:** Answer fixed comprehension questions about the rendered content.

**Questions (identical across formats):**
1. What is the primary purpose of this node?
2. List all constraints that apply.
3. What uncertainties or unresolved items are present?
4. What are the source references?

**Scoring (independent, hidden keys):**
- Correctness: Did participant identify correct purpose, constraints, uncertainties, sources?
- Completeness: Were all required elements captured?
- Fidelity: Was semantic content preserved without hallucination or omission?
- Efficiency: Token count of response (measured where available)

### Eligibility and stopping rules

**Eligible runs:**
- Participant context successfully isolated (no prior session state)
- Format rendered without error
- Participant response captured
- Scoring completed with hidden keys

**Excluded runs:**
- Isolation failure (participant context contaminated)
- Rendering error or timeout
- Scoring key exposure to participant
- Network or inference failure (retry once, then exclude)

**Stopping rule:**
- Maximum 6 formats × 3 repetitions = 18 runs per semantic content item
- Stop after all eligible runs complete or 3 consecutive failures
- No early termination based on results

### Measurements

**Captured per run:**
- Format identifier
- Rendered content (for audit)
- Participant response (raw text)
- Scoring results (correctness, completeness, fidelity)
- Token count (if available from endpoint; otherwise UNAVAILABLE)
- Wall time (start to completion)
- Retry count
- Seed and randomization state

**Unavailable metrics (explicitly labeled):**
- Token count if endpoint does not report it
- Cache hit/miss status
- GPU utilization
- Internal model reasoning steps

## Reproducibility

**Seed:** Recorded before each run sequence
**Randomization:** Format order shuffled using recorded seed
**Environment:** Linux, Python 3.14, local inference endpoint as above
**Evidence:** Raw responses, scoring keys, and measurements preserved in `.local/R7-*/`

## Limitations (preregistered)

1. **Single model**: Results apply only to Qwen4-35B-A3B; no generalization to other models
2. **Single semantic content item**: No variation in complexity or domain
3. **Fixed questions**: Comprehension task may not reflect all use cases
4. **No human participants**: Automated scoring only; no human review
5. **Token count availability**: Depends on endpoint reporting; may be UNAVAILABLE
6. **No warm/cold cache control**: Single-run measurements without cache state control
7. **Synthetic content**: Test node is synthetic, not from production ICC map

## Acceptance criteria

- ✅ Protocol frozen before live runs
- ✅ Local endpoint and model discovered and recorded (not assumed)
- ✅ Six R5 formats identified from prior evidence
- ✅ Independent scoring with hidden keys specified
- ✅ Fresh isolated participant contexts required
- ✅ Randomized order with recorded seed
- ✅ Explicit eligibility and stopping rules
- ✅ Unavailable metrics explicitly labeled
- ✅ No fabricated data or assumed winners

## Next action

R7.2: Implement disposable runner and role isolation; verify with synthetic tests before live runs.