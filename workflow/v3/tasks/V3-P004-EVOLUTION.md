# V3-P004 session boundary correction

Read only the spec matching the active Microtask. E15 uses evolution/E15.md. E16 uses evolution/E16.md. Run python3 -B evolution/transition.py register then git add workflow/v3/state.md and commit only the registration using the exact message in the spec. Do not push registration separately.

Only change or add the two named Python files under evolution/nightshift and the named checkpoint. Use short edits, limit tool responses to 2 KiB and avoid history scans. Standard library, offline tests, disposable fixtures, no installed hooks or live services, no other branches. Run all three separately with untruncated output:
(cd evolution/nightshift && python3 -B -m unittest discover -s . -p 'test_*.py' -q)
python3 -B evolution/review_cases.py
python3 -B evolution/identity_cases.py

Require exit zero for all three. Preserve existing assertions, APIs and acceptance scripts. Record counts, negative controls and limits in the checkpoint under 2048 bytes. Run python3 -B evolution/transition.py finish. Stage the exact four paths (both specified Python files, checkpoint and workflow/v3/state.md). Check git diff --cached --stat and --check, commit and push only git push origin HEAD:refs/heads/v3-evolution-01. Verify git ls-remote --refs origin refs/heads/v3-evolution-01 equals HEAD and git status --porcelain is empty. STOP. Finish publishes HOLD. No further work, no successor registration, no manual arming. Preserve work on uncertainty. No self-approval or adoption.
