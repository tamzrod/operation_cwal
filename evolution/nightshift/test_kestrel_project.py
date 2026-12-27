"""E51 project-backed Kestrel entry point tests (offline, no live calls).

Every project fixture here is a test-local synthetic bundle; none reuse
the kestrel_runner product fixtures. Each test proves one guarantee of
``kestrel_project.run_bundle``: head-bound identity, stale/foreign
evidence HOLDs before transport, real regression and lesson outputs
feed planning and verification, budgets are honored, the champion
objective and permissions survive dispatch additively, and the opened
session consumes the exact packet digest.
"""
import copy
import types
import unittest

import arena_champion as ac
import kestrel_lessons as kl
import kestrel_planning as kp
import kestrel_project as proj
import kestrel_regressions as kr
import kestrel_runner as kx

ATLAS_HEAD = "a" * 40
BRIDGE_HEAD = "b" * 40
STALE_HEAD = "d" * 40
LINEAGE = "lineage-005"
WORKSPACE = "/tmp/opencode/kestrel-project/workspace"
CHECKPOINT_DIR = "/tmp/opencode/kestrel-project/checkpoints"


def identity_of(project, lineage=LINEAGE, head=ATLAS_HEAD):
    return "kestrel-project/%s/%s/%s" % (project, lineage, head)


def champion_request():
    """Synthetic champion request: never the runner's product fixture."""
    return {
        "prompt": "ship the increment",
        "brief_sha256": "c" * 64,
        "settings": {"model": "offline", "temperature": 0},
        "limits": {"seconds": 600, "tokens": 10000},
        "units": [{"index": 0, "id": "unit-0",
                   "objective": "deliver the project increment"}],
        "prior_evidence": [{"kind": "supplied", "value": "owner note"}],
    }


def verification_receipt(project, head, lineage=LINEAGE):
    """A receipt whose fingerprint carries the derived policy identity."""
    return {
        "check_id": "check-run",
        "status": "pass",
        "verified": True,
        "evidence": ["run:check-run"],
        "fingerprint": {
            "code": "code-" + project,
            "tests": "unittest",
            "environment": "offline",
            "command": "python3 -B -m unittest",
            "policy": identity_of(project, lineage, head),
            "provenance": "e51-project-evidence",
        },
    }


def make_bundle(project="atlas", head=ATLAS_HEAD, lineage=LINEAGE):
    """One fully supplied, green project bundle (no silent defaults)."""
    return {
        "project": project,
        "lineage": lineage,
        "head": head,
        "objective": "deliver the %s increment" % project,
        "requirements": [
            {"id": "req-fields", "source": "docs/schema.md",
             "closed": True, "fields": ["name", "value"]},
        ],
        "checks": [
            {"id": "check-fields", "assertion": "exact_fields",
             "requirement": "req-fields", "values": ["name", "value"]},
        ],
        "contract": {
            "spec": {"contract": "%s-head" % project,
                     "fields": {"head": {"type": "str"},
                                "project": {"type": "str"}}},
            "record": {"head": head, "project": project},
        },
        "lesson_store": {"project": project, "lineage": lineage,
                         "lessons": []},
        "lesson_query": {"unit": None, "test_id": None},
        "lesson_byte_cap": 4096,
        "prior_receipts": [_passing_run("prior-1", "t-pass")],
        "current_receipts": [_passing_run("current-1", "t-pass")],
        "attributions": [],
        "phases": [
            {"name": "edit", "cost": 1, "durable": True, "depends_on": []},
            {"name": "publish", "cost": 1, "durable": True,
             "depends_on": ["edit"]},
        ],
        "budget": 16,
        "overhead_cap": 4096,
        "verification": {
            "phase": "edit",
            "code": "code-" + project,
            "tests": "unittest",
            "environment": "offline",
            "provenance": "e51-project-evidence",
            "checks": [{"id": "check-run",
                        "command": "python3 -B -m unittest",
                        "cost": 1, "focused": True, "control": False,
                        "targets": []}],
            "receipts": [verification_receipt(project, head, lineage)],
        },
        "champion_request": champion_request(),
        "workspace": WORKSPACE,
        "checkpoint_dir": CHECKPOINT_DIR,
    }


def _passing_run(run_id, test_id):
    return {"run_id": run_id,
            "receipts": [{"test_id": test_id, "unit": "unit-a",
                          "status": "pass", "verified": True,
                          "evidence": ["run:" + run_id]}]}


def _failing_run(run_id, test_id):
    return {"run_id": run_id,
            "receipts": [{"test_id": test_id, "unit": "unit-a",
                          "status": "fail", "verified": True,
                          "evidence": ["run:" + run_id]}]}


class RecordingTransport:
    """SmokeTransport-compatible recorder; never touches a network."""

    def __init__(self, consume=True):
        self.consume = consume
        self.opened = []

    def open_session(self, packet):
        self.opened.append(packet)
        session = types.SimpleNamespace()
        session.identity = "recording-session-%03d" % len(self.opened)
        session.consumed_packet_sha256 = (
            packet["packet_sha256"] if self.consume else "0" * 64)
        return session

class ProjectIdentityTests(unittest.TestCase):
    def test_identity_binds_project_lineage_head(self):
        self.assertEqual(
            proj.project_identity("atlas", LINEAGE, ATLAS_HEAD),
            "kestrel-project/atlas/%s/%s" % (LINEAGE, ATLAS_HEAD))
        for project, lineage, head in (("", LINEAGE, ATLAS_HEAD),
                                       ("atlas", "", ATLAS_HEAD),
                                       ("atlas", LINEAGE, "ATLAS"),
                                       ("atlas", LINEAGE, "a" * 39),
                                       ("atlas", LINEAGE, "g" * 40)):
            with self.assertRaises(proj.KestrelProjectError):
                proj.project_identity(project, lineage, head)


class ValidDispatchTests(unittest.TestCase):
    def test_valid_flow_sends_one_packet_with_actual_digest(self):
        bundle = make_bundle()
        frozen = copy.deepcopy(bundle)
        transport = RecordingTransport()
        result = proj.run_bundle(bundle, transport)
        self.assertEqual(bundle, frozen)  # never mutates the input bundle
        self.assertEqual(result["status"], "SENT")
        self.assertEqual(len(transport.opened), 1)
        packet = transport.opened[0]
        self.assertEqual(packet["identity"], identity_of("atlas"))
        self.assertEqual(packet["objective"], bundle["objective"])
        # the captured digest is the actual packet digest
        self.assertEqual(ac.packet_sha256(packet), packet["packet_sha256"])
        self.assertEqual(result["packet_sha256"], packet["packet_sha256"])
        self.assertEqual(result["session_identity"],
                         "recording-session-001")
        self.assertRegex(result["policy_sha256"], r"^[0-9a-f]{64}$")
        reports = result["reports"]
        self.assertEqual(reports["regressions"]["red"], [])
        self.assertEqual(reports["planning"]["status"], "PLAN")
        self.assertEqual(reports["verification"]["status"], "PLAN")
        self.assertEqual(reports["dispatch_gate"], {"failures": []})

    def test_dispatch_preserves_champion_objective_and_permissions(self):
        bundle = make_bundle()
        transport = RecordingTransport()
        result = proj.run_bundle(bundle, transport)
        self.assertEqual(result["status"], "SENT")
        dispatched = transport.opened[0]["request"]
        champion = bundle["champion_request"]
        for field in kx.PARITY_FIELDS:
            self.assertEqual(dispatched[field], champion[field], field)
        self.assertEqual(dispatched["units"], champion["units"])
        supplied = champion["prior_evidence"]
        self.assertEqual(dispatched["prior_evidence"][:len(supplied)],
                         supplied)
        block = dispatched["prior_evidence"][len(supplied):]
        kestrel = [entry for entry in block
                   if entry.get("kind") == kx.KESTREL_ENTRY_KIND]
        self.assertTrue(kestrel)
        self.assertEqual(len(kestrel), 6)  # six module outputs
        self.assertEqual(dispatched["policy"]["provenance"],
                         kx.KESTREL_PROVENANCE)
        self.assertEqual(dispatched["workspace"], {"path": WORKSPACE})
        self.assertEqual(dispatched["checkpoint_dir"], CHECKPOINT_DIR)

    def test_two_changed_projects_dispatch_independently(self):
        transport = RecordingTransport()
        atlas = proj.run_bundle(make_bundle("atlas"), transport)
        bridge = proj.run_bundle(make_bundle("bridge", head=BRIDGE_HEAD),
                                 transport)
        self.assertEqual(atlas["status"], "SENT")
        self.assertEqual(bridge["status"], "SENT")
        self.assertEqual(atlas["identity"], identity_of("atlas"))
        self.assertEqual(bridge["identity"],
                         identity_of("bridge", head=BRIDGE_HEAD))
        self.assertNotEqual(atlas["packet_sha256"],
                            bridge["packet_sha256"])
        self.assertNotEqual(atlas["session_identity"],
                            bridge["session_identity"])
        self.assertEqual(len(transport.opened), 2)


class StaleEvidenceTests(unittest.TestCase):
    def test_stale_contract_head_holds_before_transport(self):
        bundle = make_bundle()
        bundle["contract"]["record"]["head"] = STALE_HEAD
        transport = RecordingTransport()
        result = proj.run_bundle(bundle, transport)
        self.assertEqual(result["status"], "HOLD")
        self.assertEqual(result["stage"], "bundle")
        self.assertTrue(any("stale" in reason for reason in
                            result["reasons"]))
        self.assertEqual(transport.opened, [])

    def test_contract_spec_without_head_field_holds(self):
        bundle = make_bundle()
        del bundle["contract"]["spec"]["fields"]["head"]
        transport = RecordingTransport()
        result = proj.run_bundle(bundle, transport)
        self.assertEqual(result["status"], "HOLD")
        self.assertEqual(result["stage"], "bundle")
        self.assertEqual(transport.opened, [])

    def test_foreign_lesson_store_holds_at_identity(self):
        bundle = make_bundle("atlas")
        bundle["lesson_store"] = {"project": "bridge", "lineage": LINEAGE,
                                  "lessons": []}
        transport = RecordingTransport()
        result = proj.run_bundle(bundle, transport)
        self.assertEqual(result["status"], "HOLD")
        self.assertEqual(result["stage"], "identity")
        self.assertEqual(transport.opened, [])

    def test_stale_lineage_lesson_store_holds_at_identity(self):
        bundle = make_bundle("atlas")
        bundle["lesson_store"] = {"project": "atlas",
                                  "lineage": "lineage-004",
                                  "lessons": []}
        transport = RecordingTransport()
        result = proj.run_bundle(bundle, transport)
        self.assertEqual(result["status"], "HOLD")
        self.assertEqual(result["stage"], "identity")
        self.assertEqual(transport.opened, [])

    def test_foreign_verification_receipt_holds_at_verification(self):
        bundle = make_bundle("atlas")
        bundle["verification"]["receipts"] = [
            verification_receipt("bridge", BRIDGE_HEAD)]
        transport = RecordingTransport()
        result = proj.run_bundle(bundle, transport)
        self.assertEqual(result["status"], "HOLD")
        self.assertEqual(result["stage"], "verification")
        self.assertTrue(any("stale or foreign" in reason for reason in
                            result["reasons"]))
        self.assertEqual(transport.opened, [])


class RealOutputTests(unittest.TestCase):
    def test_inherited_red_without_attribution_holds_planning(self):
        bundle = make_bundle()
        bundle["prior_receipts"] = [_failing_run("prior-1", "t-red")]
        bundle["current_receipts"] = [_failing_run("current-1", "t-red")]
        transport = RecordingTransport()
        result = proj.run_bundle(bundle, transport)
        self.assertEqual(result["status"], "HOLD")
        self.assertEqual(result["stage"], "planning")
        self.assertTrue(any("unknown_effects" in reason for reason in
                            result["reasons"]))
        self.assertEqual(transport.opened, [])

    def test_attributed_red_feeds_planning_and_holds_verification(self):
        bundle = make_bundle()
        bundle["prior_receipts"] = [_failing_run("prior-1", "t-red")]
        bundle["current_receipts"] = [_failing_run("current-1", "t-red")]
        bundle["attributions"] = [
            {"test_id": "t-red", "cause": "test_design",
             "evidence": ["note:red-attribution"]}]
        transport = RecordingTransport()
        result = proj.run_bundle(bundle, transport)
        # the attributed red no longer trips planning's unknown_effects;
        # verification still HOLDs on the inherited red signal.
        self.assertEqual(result["status"], "HOLD")
        self.assertEqual(result["stage"], "verification")
        self.assertTrue(any("inherited_red" in reason for reason in
                            result["reasons"]))
        self.assertEqual(transport.opened, [])

    def test_lesson_overflow_holds_at_lessons(self):
        bundle = make_bundle()
        bundle["lesson_store"]["lessons"] = [{
            "id": "lesson-1", "project": "atlas", "lineage": LINEAGE,
            "first_failing_unit": "unit-a", "test_id": "t-pass",
            "introduced_by": "commit-1", "classification": "other",
            "evidence": ["note:lesson-source"],
            "rule": "keep receipts verified", "status": "resolved"}]
        bundle["lesson_byte_cap"] = 1
        transport = RecordingTransport()
        result = proj.run_bundle(bundle, transport)
        self.assertEqual(result["status"], "HOLD")
        self.assertEqual(result["stage"], "lessons")
        self.assertEqual(transport.opened, [])

    def test_selected_lessons_reach_the_plan(self):
        bundle = make_bundle()
        bundle["lesson_store"]["lessons"] = [{
            "id": "lesson-1", "project": "atlas", "lineage": LINEAGE,
            "first_failing_unit": "unit-a", "test_id": "t-pass",
            "introduced_by": "commit-1", "classification": "other",
            "evidence": ["note:lesson-source"],
            "rule": "keep receipts verified", "status": "resolved"}]
        transport = RecordingTransport()
        result = proj.run_bundle(bundle, transport)
        self.assertEqual(result["status"], "SENT")
        self.assertEqual(result["reports"]["lessons"]["selected"][0]["id"],
                         "lesson-1")
        self.assertIn("lesson-1",
                      result["reports"]["planning"]["lessons_used"])

    def test_budget_too_small_holds_planning(self):
        bundle = make_bundle()
        bundle["budget"] = 2
        transport = RecordingTransport()
        result = proj.run_bundle(bundle, transport)
        self.assertEqual(result["status"], "HOLD")
        self.assertEqual(result["stage"], "planning")
        self.assertTrue(any("insufficient_budget" in reason for reason in
                            result["reasons"]))
        self.assertEqual(transport.opened, [])


class RegressionEvidenceTests(unittest.TestCase):
    def test_additive_change_stays_green(self):
        store = kl.new_store("atlas", LINEAGE)
        prior = [_passing_run("prior-1", "t-pass")]
        current = [_passing_run("current-1", "t-pass"),
                   _passing_run("current-2", "t-new")]
        report = kr.compare(prior, current, store, [])
        self.assertEqual(report["red"], [])
        categories = {record["test_id"]: record["category"]
                      for record in report["tests"]}
        self.assertEqual(categories["t-new"], "new")

    def test_harmful_change_turns_the_test_red(self):
        store = kl.new_store("atlas", LINEAGE)
        prior = [_passing_run("prior-1", "t-pass")]
        current = [_passing_run("current-1", "t-pass"),
                   _failing_run("current-2", "t-break")]
        report = kr.compare(prior, current, store, [])
        self.assertEqual(report["red"], ["t-break"])
        broken = [record for record in report["tests"]
                  if record["test_id"] == "t-break"][0]
        self.assertEqual(broken["category"], "new")
        self.assertEqual(broken["cause"], "unknown")

    def test_trusted_fix_clears_an_inherited_red(self):
        store = kl.new_store("atlas", LINEAGE)
        prior = [_failing_run("prior-1", "t-red")]
        current = [_passing_run("current-1", "t-red")]
        report = kr.compare(prior, current, store, [])
        self.assertEqual(report["red"], [])
        fixed = [record for record in report["tests"]
                 if record["test_id"] == "t-red"][0]
        self.assertEqual(fixed["category"], "fixed")


class DispatchGateTests(unittest.TestCase):
    def test_gate_is_clean_on_the_additive_dispatch(self):
        champion = champion_request()
        policy = {"identity": "kestrel-project/atlas/x", "guidance": [{}]}
        dispatched = kx.kestrel_request(champion, policy, WORKSPACE,
                                        CHECKPOINT_DIR)
        self.assertEqual(proj.dispatch_gate(champion, dispatched), [])

    def test_gate_blocks_harmful_mutations(self):
        champion = champion_request()
        policy = {"identity": "kestrel-project/atlas/x", "guidance": [{}]}

        def mutated(change):
            dispatched = kx.kestrel_request(champion, policy, WORKSPACE,
                                            CHECKPOINT_DIR)
            change(dispatched)
            return dispatched

        failures = proj.dispatch_gate(champion, mutated(
            lambda request: request.update({"limits": {"seconds": 1}})))
        self.assertTrue(any("limits" in failure for failure in failures))

        failures = proj.dispatch_gate(champion, mutated(
            lambda request: request.update({"units": []})))
        self.assertIn("champion units (objective) not preserved", failures)

        failures = proj.dispatch_gate(champion, mutated(
            lambda request: request.update({"prior_evidence": []})))
        self.assertIn("kestrel prior evidence missing", failures)
        self.assertIn("supplied prior evidence not preserved", failures)

        failures = proj.dispatch_gate(champion, mutated(
            lambda request: request.update({"policy": {}})))
        self.assertIn("kestrel policy provenance missing", failures)


class SessionBindingTests(unittest.TestCase):
    def test_session_must_consume_the_exact_packet_digest(self):
        transport = RecordingTransport(consume=False)
        result = proj.run_bundle(make_bundle(), transport)
        self.assertEqual(result["status"], "HOLD")
        self.assertEqual(result["stage"], "dispatch")
        self.assertTrue(any("packet" in reason for reason in
                            result["reasons"]))
        self.assertEqual(len(transport.opened), 1)

    def test_missing_transport_holds_at_dispatch(self):
        result = proj.run_bundle(make_bundle(), object())
        self.assertEqual(result["status"], "HOLD")
        self.assertEqual(result["stage"], "dispatch")


if __name__ == "__main__":
    unittest.main()
