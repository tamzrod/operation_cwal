# V3-P004 second fixing pass

Execute only CURRENT. Read the one matching specification below. Do not read history or other specs.

- E08 → evolution/E08.md
- E09 → evolution/E09.md
- E10 → evolution/E10.md
- E11 → evolution/E11.md
- E12 → evolution/E12.md

Run python3 -B evolution/transition.py register then git add workflow/v3/state.md and commit only that file with the registration message from your spec before implementation. No separate push of registration. Change only the listed files and checkpoint. Keep all earlier tests, APIs and safety checks. Python standard library only. No host services, installed hooks or external repos. Use disposable fixtures and short tool calls under 2 KiB. Split large edits. Read only necessary source ranges.

Run (cd evolution/nightshift && python3 -B -m unittest discover -s . -p 'test_*.py' -q) without piping or truncation. Require exit 0 and at least 145 tests. Also run python3 -B evolution/review_cases.py followed by your current ID as its only argument, require exit 0. E12 must also run all six without an argument. Never modify the review script. Record actual counts, failing baseline, matched controls and limits in the named checkpoint under 2048 bytes. No live claims.

Run python3 -B evolution/transition.py finish. Stage exact approved paths and workflow/v3/state.md only. Check git diff --cached --stat and --check. Commit and push only git push origin HEAD:refs/heads/v3-evolution-01. Verify git ls-remote --refs origin refs/heads/v3-evolution-01 equals HEAD and clean tree. Stop. Fresh invocation for the next unit. On uncertainty preserve work and stop for review. Never merge, deploy or resume learning.
