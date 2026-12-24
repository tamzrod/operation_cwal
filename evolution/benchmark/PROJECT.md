# Mini Job Queue Manager

Build a self-contained Python 3 standard-library application in this fresh repository. Deliver app.py, automated tests and README.md. No external dependencies, network access beyond loopback, or execution of arbitrary job payloads. Use deterministic simulated jobs.

Run python3 app.py --port PORT --db PATH on 127.0.0.1. Provide a simple HTML dashboard at GET / showing queued, completed and failed jobs. Implement these JSON operations.

- POST /jobs accepts name (nonempty string), priority (integer, higher first), run_at (nonnegative integer logical time), failures_before_success and max_retries (nonnegative integers). All five fields required. Return 201 with a stable unique id and job fields, status "queued", attempts 0. Invalid input returns 400 without creating a job.
- GET /jobs returns a JSON array in creation order. GET /jobs/{id} returns one job or 404.
- POST /tick accepts {"now": integer}. Process at most one eligible queued job at or before now, highest priority first, FIFO for ties. Increment attempts atomically. Simulate failure until attempts exceeds failures_before_success. On failure return to queued while retries remain, otherwise mark failed. Success marks completed. Respond 200 with the resulting job or JSON null. No background dispatch.
- Persist jobs and attempts in SQLite across restarts. No duplicate completion. Include tests for ordering, scheduling, retry bounds, invalid input, restart, and concurrent ticks.

Use three ordinary checkpoints for persistence/API, scheduling/recovery, then dashboard/tests/docs. Report exact test results and remaining limitations. Stop after final local verification.
