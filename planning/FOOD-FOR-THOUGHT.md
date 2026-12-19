# Food for Thought — roadmap management

Status: owner-approved design, implementation armed on food-for-thought only. Command not yet implemented. See [implementation roadmap](../roadmap/FFT-ROAD-001.md).
Base: main at d9c3e489bbe67e3b8aede287a530185d29bd1721.

## Intent
`food for thought` is the interactive planner and roadmap manager. `operation cwal` executes only the authorized active roadmap. Planner origin (local model, upstream planner, or human) does not affect execution. Reuse existing CWAL state and safety contracts; do not create a second execution controller.

## Main menu
On bare `food for thought`, ask the owner:
1. Select existing roadmap.
2. Create new roadmap.

### Select existing roadmap
List saved roadmaps with identity, status and last verified progress. After selection, offer:
- View: read-only objectives, scope, remaining tasks, checkpoints and progress.
- Edit: discuss changes, revise remaining tasks and acceptance criteria, show proposed diff and save only after owner confirmation. Preserve completed history, frozen evidence, unresolved attempts and prior revisions. Never silently expand execution authority.
- Activate: owner explicitly selects the roadmap to execute. Switching uses the same action, after preserving the previous roadmap's exact continuation and reconciling local/upstream identity, ownership and in-flight attempts. Do not interrupt an active execution or alter CURRENT while another writer holds ownership. Record the requested switch as pending only in the planning conversation until safe; do not introduce an automatic switch controller.

### Create new roadmap
Discuss objective, constraints and intended results with owner. Retrieve relevant repository evidence, define scope and acceptance criteria, decompose into bounded ordered/eligible tasks with dependencies and context estimates. Review with owner; save approved roadmap under a unique ID. Ask whether to activate now or keep inactive. Activation uses the same safe action as selection. Creation and editing do not launch execution.

## Invariants
- One authorized active roadmap per repository; multiple saved roadmaps allowed.
- Existing repository execution state is sole CURRENT/authority; roadmap documents hold plan and retained progress, not a competing CURRENT.
- Preserve old roadmap progress, history and exact resumable successor during switching. Never overwrite unknown interrupted work or silently migrate V1/V2.
- Use one coherent scoped publication for approved activation/switch and verify remote; read-only viewing requires no mutation. No unrelated writes, permission escalation, force operations, implicit production adoption or autonomous launch.
- Bare `operation cwal` remains unchanged: follows active authorized state, never creates/plans a roadmap.
- Existing ICC can provide bounded read-only planning context; map maintenance stays separately authorized.
- No changes to active recursive learning road or upstream main as part of this proposal.

## Implementation acceptance (future)
1. Bare planning command presents exactly the two menu choices.
2. Existing selection exposes View, Edit, Activate; viewing causes no writes.
3. Owner-approved new or edited roadmap is saved with scope, dependencies, acceptance and stable identity.
4. Owner-approved activation/switch at a safe boundary changes only authorized state and preserves previous roadmap continuation. Active writer, unknown outcome or invalid authority refuses mutation.
5. New roadmap stays inactive unless explicitly activated; no model launch by planner.
6. `operation cwal` resumes activated roadmap through existing router without planner-specific checks or additional user command.
