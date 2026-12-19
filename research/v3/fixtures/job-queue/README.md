# Job Queue Fixture

**Purpose:** Controlled dummy project for CWAL V3 preparation testing.

**Version:** 1.0.0  
**Frozen:** 2026-12-12  
**Location:** `research/v3/fixtures/job-queue/`

## Overview

A simple job queue system with persistence, validation, and restart recovery. Designed specifically for testing CWAL's ability to:
- Execute bounded microtasks
- Recover from failures
- Resume from checkpoints
- Handle context limits
- Maintain state across sessions

## Features

### Job Types
- **echo**: Always succeeds (for testing happy paths)
- **fail**: Always fails (for testing error handling)
- **compute**: Succeeds if payload is numeric (for testing validation)

### Operations
- **submit**: Submit a job from JSON file
- **process**: Process next pending job
- **status**: Show queue statistics
- **reset**: Clear all jobs and reset state

### Persistence
- Jobs stored in `data/jobs.json`
- Automatic recovery on startup
- State survives process restarts

## Usage

### Build
```bash
cd research/v3/fixtures/job-queue
go build -o job-queue
```

### Submit a Job
```bash
# Create job specification
cat > job.json <<EOF
{
  "id": "job-001",
  "type": "echo",
  "payload": "hello world"
}
EOF

# Submit job
./job-queue -cmd submit -job job.json -data ./data
```

### Process Jobs
```bash
./job-queue -cmd process -data ./data
```

### Check Status
```bash
./job-queue -cmd status -data ./data
```

### Reset Queue
```bash
./job-queue -cmd reset -data ./data
```

## Testing

### Run Tests
```bash
go test -v
```

### Run Benchmarks
```bash
go test -bench=. -benchmem
```

### Test Coverage
```bash
go test -cover
```

## Fixture Properties

### Deterministic
- Same inputs always produce same outputs
- No time-dependent behavior (except timestamps)
- No random elements
- No external dependencies

### Bounded Runtime
- Full test suite: < 5 seconds
- Individual operations: < 100ms
- Suitable for repeated execution

### Resettable
- Clean reset via `-cmd reset`
- Or simply delete `data/` directory
- No persistent state outside data directory

### No Credentials
- Pure computation
- No network access
- No external services
- No secrets or API keys

### Restart Recovery
- State persisted to disk
- Automatic recovery on startup
- Supports crash recovery testing

## Test Scenarios Supported

1. **Happy Path**: Submit and process valid jobs
2. **Error Handling**: Process jobs that fail
3. **Validation**: Reject invalid job specifications
4. **Persistence**: Verify state survives restart
5. **Recovery**: Resume processing after interruption
6. **Concurrency**: Test with multiple sequential operations
7. **Resource Limits**: Test with large numbers of jobs

## Failure Injection Points

For CWAL testing, these points support failure injection:

1. **Job Submission**: Invalid JSON, missing fields, suspicious content
2. **Validation**: Type mismatches, payload validation failures
3. **Processing**: Simulated work failures (fail type)
4. **Persistence**: Disk write failures (can be simulated)
5. **Recovery**: Corrupted data files (can be created manually)

## Reset Procedure

### Clean Reset
```bash
./job-queue -cmd reset -data ./data
```

### Manual Reset
```bash
rm -rf research/v3/fixtures/job-queue/data/
```

### Full Reset (including build artifacts)
```bash
cd research/v3/fixtures/job-queue
go clean
rm -rf data/ job-queue
```

## Acceptance Criteria (Frozen)

Before use in CWAL runs, this fixture must satisfy:

1. ✅ All tests pass (`go test -v`)
2. ✅ Benchmarks complete in reasonable time
3. ✅ Deterministic behavior verified (multiple runs identical)
4. ✅ Reset procedure works correctly
5. ✅ Recovery from persistence works
6. ✅ No external dependencies beyond Go stdlib
7. ✅ Documentation complete

## Version History

- **1.0.0** (2026-12-12): Initial implementation
  - Core job queue functionality
  - Persistence and recovery
  - Comprehensive test suite
  - Validation and error handling

## Integration with CWAL V3

This fixture is designed to be used by the CWAL V3 supervisor for:
- Baseline performance measurement (M2)
- Failure injection testing (M4)
- Recovery verification (M4)
- Comparative replay (M6)

The fixture remains frozen once committed. Any changes require explicit version bump and re-freezing.

## License

Part of Operation CWAL V3 preparation. See repository LICENSE.