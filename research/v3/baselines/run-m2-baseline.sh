#!/bin/bash
# M2 Baseline Run Script
# Measures CWAL V2 performance on job-queue fixture

set -e

RUN_ID="${1:-M2-RUN-1}"
REPO_ROOT="/home/sysadmin/apps/operation_cwal_v3"
FIXTURE_DIR="${REPO_ROOT}/research/v3/fixtures/job-queue"
EVIDENCE_DIR="${REPO_ROOT}/research/v3/baselines/evidence/${RUN_ID}"

echo "=== M2 Baseline Run: ${RUN_ID} ==="
echo "Timestamp: $(date -Iseconds)"
echo "Fixture: ${FIXTURE_DIR}"
echo "Evidence: ${EVIDENCE_DIR}"

# Create evidence directory
mkdir -p "${EVIDENCE_DIR}"
if [ ! -d "${EVIDENCE_DIR}" ]; then
    echo "ERROR: Failed to create evidence directory"
    exit 1
fi

# Record starting state
echo "Recording starting state..."
cd "${REPO_ROOT}"
git rev-parse HEAD > "${EVIDENCE_DIR}/starting_sha.txt"
git status --short > "${EVIDENCE_DIR}/starting_status.txt"

# Reset fixture to clean state
echo "Resetting fixture to clean state..."
cd "${FIXTURE_DIR}"
rm -rf data/ job-queue
go clean -testcache
cd "${REPO_ROOT}"

# Record fixture state
echo "Recording fixture state..."
ls -la "${FIXTURE_DIR}" > "${EVIDENCE_DIR}/fixture_state.txt" 2>&1 || echo "Failed to record fixture state"

# Build fixture
echo "Building fixture..."
cd "${FIXTURE_DIR}"
go build -o job-queue 2>&1 | tee "${EVIDENCE_DIR}/build_output.txt"
BUILD_EXIT=${PIPESTATUS[0]}
cd "${REPO_ROOT}"

if [ $BUILD_EXIT -ne 0 ]; then
    echo "ERROR: Build failed"
    exit 1
fi

# Run tests with measurement
echo "Running tests with measurement..."
cd "${FIXTURE_DIR}"

# Measure test execution
START_TIME=$(date +%s.%N)
go test -v -coverprofile=coverage.out 2>&1 | tee "${EVIDENCE_DIR}/test_output.txt"
TEST_EXIT=${PIPESTATUS[0]}
END_TIME=$(date +%s.%N)

# Calculate elapsed time
ELAPSED=$(echo "$END_TIME - $START_TIME" | bc)

# Record metrics
echo "Recording metrics..."
{
    echo "run_id: ${RUN_ID}"
    echo "timestamp: $(date -Iseconds)"
    echo "starting_sha: $(cat "${EVIDENCE_DIR}/starting_sha.txt")"
    echo "build_exit: ${BUILD_EXIT}"
    echo "test_exit: ${TEST_EXIT}"
    echo "elapsed_seconds: ${ELAPSED}"
    echo ""
    echo "Test Results:"
    grep -E "^(PASS|FAIL|ok|---)" "${EVIDENCE_DIR}/test_output.txt" || true
    echo ""
    echo "Coverage:"
    go tool cover -func=coverage.out 2>/dev/null | tail -1 || echo "Coverage data not available"
} > "${EVIDENCE_DIR}/metrics.txt"

cd "${REPO_ROOT}"

# Record completion
echo "Run completed at: $(date -Iseconds)"
echo "Evidence saved to: ${EVIDENCE_DIR}"

# Display summary
echo ""
echo "=== Run Summary ==="
cat "${EVIDENCE_DIR}/metrics.txt"