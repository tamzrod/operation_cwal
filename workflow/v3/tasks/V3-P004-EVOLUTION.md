# V3-P004 pre-PR corrections

Read only the spec matching the active Microtask. E17 uses evolution/E17.md. E18 uses evolution/E18.md. E19 uses evolution/E19.md. E20 uses evolution/E20.md. E21 uses evolution/E21.md. Run python3 -B evolution/transition.py register then git add workflow/v3/state.md and commit only the registration using the exact message in the spec. Do not push registration separately.

Only change or add the two named Python files under evolution/nightshift and the named checkpoint. Use short edits, limit tool responses to 2 KiB and avoid history scans. Standard library, offline tests, disposable fixtures, no installed hooks or live services, no other branches. Run all four separately with untruncated output:
(cd evolution/nightshift && python3 -B -m unittest discover -s . -p 'test_*.py' -q)
python3 -B evolution/review_cases.py
python3 -B evolution/identity_cases.py
Run the exact fourth command from the current spec. It selects the cumulative audit cases.

Require exit zero for all four. Add at least five new meaningful tests in this unit. Preserve existing assertions, APIs and acceptance scripts. Record counts, negative controls and limits in the checkpoint under 2048 bytes. Run python3 -B evolution/transition.py finish. Stage the exact four paths (both specified Python files, checkpoint and workflow/v3/state.md). Check git diff --cached --stat and --check, commit and push only git push origin HEAD:refs/heads/v3-evolution-01. Verify git ls-remote --refs origin refs/heads/v3-evolution-01 equals HEAD and git status --porcelain is empty. STOP. Finish publishes HOLD. No further work, no successor registration, no manual arming. Preserve work on uncertainty. No self-approval or adoption.
