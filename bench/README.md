# CWAL A/B/C test bench — TicketDesk SaaS

Status: READY FOR PILOT, measurements NOT_RUN. This is a synthetic local SaaS, not production software. No network, external services, credentials or deployment required. Python 3.11+ standard library only.

A = ordinary coding agent with no CWAL files or instructions.
B = CWAL V1, explicit commands and human-authored/promoted microtasks.
C = CWAL V2, default ordinary-prompt planning, configurable failure threshold (3), continuous handoff.

All use identical starter application and functional requirements. See PROTOCOL.md before running. Run prepare.py from this branch to create three independent Git repositories OUTSIDE this repository and its ancestors containing framework instructions. Use a neutral parent with no inherited agent rules. Do not point the coding agent at this controller repository. A receives no framework or ICC; B and C receive their selected version plus identical unverified starter ICC. Framework setup overhead is measured separately. Run each in a fresh agent session; no access to other arms, results or controller acceptance tests.

Example:
    python3 bench/prepare.py /tmp/cwal-trial-001
    cd /tmp/cwal-trial-001/A
    python3 -m unittest discover -s tests -v

Repeat for B and C. See PROTOCOL.md and TASKS.md. Use the same model, settings, tools, environment, source starting point, time/token limits and prompt requirements. The human may perform V1 promotion but record all preparation time and extra messages. No claims of superiority before measured runs.
