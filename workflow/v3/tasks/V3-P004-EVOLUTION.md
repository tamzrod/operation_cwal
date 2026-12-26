# V3-P004 Kestrel and Arena correction

Read only the spec matching the active Microtask. Use evolution/E49.md through evolution/E53.md as selected by CURRENT. Run python3 -B evolution/transition.py register then git add workflow/v3/state.md and commit only the registration using the exact message in the spec. Do not push registration separately.

Only change or add the specified Python files under evolution/nightshift and the named checkpoint. Read only necessary API ranges, avoid full files and repeated scans. Write in chunks under 2500 tokens. Use short edits, limit tool responses to 2 KiB and avoid history scans. Standard library, offline tests, frozen redacted historical inputs and disposable fixtures, no installed hooks or live services, no other branches. Run all four separately with untruncated output. One shell call per check, no piping, tail, redirects or combined commands. Read files without out-of-range offsets. Keep disposable fixtures inside tests. Never repeat an unchanged failed approach. Change strategy after two identical results.
(cd evolution/nightshift && python3 -B -m unittest discover -s . -p 'test_*.py' -q)
python3 -B evolution/review_cases.py
python3 -B evolution/identity_cases.py
Run the exact fourth command from the current spec. Use E21 as the cumulative audit argument for every unit. Do not read nonexistent evolution/nightshift/audit.py. The audit module is evolution/audit.py.

Require exit zero for all four. Add at least five new meaningful tests in this unit. Preserve existing assertions, APIs and acceptance scripts. Record counts, negative controls and limits in the checkpoint under 2048 bytes. Run python3 -B evolution/transition.py finish. Stage the exact paths (specified Python files, checkpoint and workflow/v3/state.md). Check git diff --cached --stat and --check, commit and push only git push origin HEAD:refs/heads/v3-evolution-01. Verify git ls-remote --refs origin refs/heads/v3-evolution-01 equals HEAD and git status --porcelain is empty. STOP. Finish publishes HOLD. No further work, no successor registration, no manual arming. Preserve work on uncertainty. No self-approval or adoption.
