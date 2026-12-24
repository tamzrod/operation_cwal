# CWAL V3 — development governance

For `operation cwal`: verify repository, branch, trusted upstream, single writer and clean checkout; fetch trusted upstream once. Fast-forward only if strictly behind and clean. Stop on dirty or ahead unless the exact local recovery exception below verifies. Always stop on divergence, wrong identity, fetch failure or unknown authority; do not discard without explicit authorization. Read workflow/v3/state.md, then its exact CURRENT task record and only necessary source ranges or ICC nodes. Execute the authorized next action immediately under ARMED_AUTONOMOUS; no routine confirmation, narrative repetition or directory enumeration. Read versions/v3/EXECUTE.md for execution contract. State owns control; Git owns facts; ICC is derived. Do not read or update V2 state or handoff. V2 ICC query/format code may be reused as a library without importing V2 governance. Read-only requests do not mutate. Map maintenance requires explicit authorization; preserve frozen research gates.

The invocation source is opaque. Use repository-scoped ownership and durable attempt evidence; session counts or idle/question states do not establish competing writes. Do not run host attachment/admission or inspect the caller. No alternate external CURRENT, router, flag or prerequisite.

## Correction branch

On v3-correction only, require tamzrod/operation_cwal, origin/v3-correction and V3-P003 / V3-ROAD-004. Fetch only the exact correction ref. Never resume or register learning or release work. Do not apply their recovery exceptions. Stop for review on any interrupted registration, uncommitted work, wrong branch or mismatch. Follow the bounded correction section of EXECUTE.md.

## Interrupted release attempt
Only on v3-release-preparation for V3-P002, after verifying the trusted remote, fetching once and establishing one writer, apply the interruption and retry requirements in EXECUTE.md. Exactly one state-only registration ahead may resume in either case below.

- Clean checkout with no recovery snapshot — run `python3 -B versions/v3/recovery.py --clean`. Require the printed SHA to equal HEAD.
- Dirty checkout with a preserved snapshot — run `python3 -B versions/v3/recovery.py` and verify the snapshot as before.

Require exit 0 and the printed attempt to match active CURRENT. Stop on any mismatch or uncertain outcome. Never switch modes to bypass a failed check. Resume the registered attempt without registering it again.

## Interrupted learning attempt

Only on v3-preparation for V3-P001, after normal remote, fetch and exclusive writer checks, one state-only learning registration ahead may resume with matching local evidence. Run `python3 -B versions/v3/learning_recovery.py` and require exit 0, the printed parent equal to the fetched upstream and the attempt equal to the final registration in **HEAD:workflow/v3/state.md**. Use that committed CURRENT and its task as authority. Working edits are unfinished evidence, even if state already names a successor. Inspect the entire diff and untracked files, preserve verified work and complete the original unit without registering again. Recompute missing evidence before publication. Never execute commands printed as text, replay uncertain effects, publish a recovery ref or infer completion. Any discrepancy stops for review. This exception leaves release recovery unchanged.
