"""E53 integrated correction replay: one offline CLI over the real APIs.

Exercises the actual E49-E52 modules (arena_analysis gate inputs,
loop_recovery, kestrel_project, historical_validation) plus the existing
Arena and Kestrel runners through a disposable recording transport.
Deterministic JSON only; no network, hooks, live services or scoring.
"""
import copy
import hashlib
import json
import sys
import tempfile
from pathlib import Path

import arena_champion as ac
import historical_validation as hv
import kestrel_project as kp
import kestrel_runner as krt
import loop_recovery as lr
import test_kestrel_project as tkp

NIGHTSHIFT = Path(__file__).resolve().parent
HV_DIR = NIGHTSHIFT.parent / "benchmark" / "ab02-redacted"
COMMAND = "python3 -B evolution/nightshift/correction_replay.py"
REPLAY_ID = "v3-p004-e53-integrated-correction-replay"
LIMITATIONS = [
    "offline standard library only; no network, hooks or live services",
    "synthetic project bundles; no live project data or sessions",
    "disposable temporary workspaces; nothing is retained or replayed",
    "no AB03, no scoring changes, no deployment, no self-certification",
]


def _digest(value):
    return hashlib.sha256(
        json.dumps(value, sort_keys=True).encode("utf-8")).hexdigest()


def replay_loop_recovery():
    """The 43 identical probes stop early; recovery never replays writes."""
    log = lr.reproduce_identical_probes()
    tracker = lr.ProgressTracker()
    probes = log.receipts(lr.PROBE_ACTION)
    stopped_after = None
    for observed, receipt in enumerate(probes, start=1):
        state = tracker.observe(receipt)
        if state["status"] == "stalled":
            stopped_after = observed
            break
    evidence = lr.collect_evidence(log)
    recorded = {"head": "e" * 40, "owner": "e53-replay-owner"}
    request = {"op_id": "e53-replay-op", "recorded": dict(recorded),
               "proof": {}}
    missing = lr.attempt_recovery(log, tracker, request)
    request["proof"] = {"idle": True, "head": recorded["head"],
                        "owner": recorded["owner"]}
    verified = lr.attempt_recovery(log, tracker, request)
    replay = lr.attempt_recovery(log, tracker, request)
    other = dict(request, op_id="e53-replay-op-2")
    recurrence = lr.attempt_recovery(log, tracker, other)
    writes = log.receipts(lr.WRITE_ACTION)
    return {
        "api": "loop_recovery.reproduce_identical_probes/ProgressTracker/"
               "attempt_recovery",
        "probes_total": len(probes),
        "stopped_after": stopped_after,
        "stopped_early": stopped_after is not None
                         and stopped_after < len(probes),
        "evidence": evidence,
        "missing_proof": missing,
        "verified_recovery": verified,
        "idempotent_replay": replay,
        "recurrence": recurrence,
        "write_receipts": len(writes),
        "writes_replayed": any(r.get("replayed") for r in writes),
    }


def replay_historical_gate(directory=None):
    """The actual historical projection passes the independent gate."""
    directory = Path(directory) if directory is not None else HV_DIR
    result = hv.run_gate(directory)
    identity = result.get("identity") or {}
    return {
        "api": "historical_validation.run_gate",
        "fixture": "benchmark/ab02-redacted" if directory == HV_DIR
                   else "injected",
        "ok": result["ok"],
        "official_through": result["official_through"],
        "identity_digest": _digest(identity),
        "identity_files": len(identity),
        "discrepancies": len(result["discrepancies"]),
        "discrepancy_checks": sorted({d["check"]
                                      for d in result["discrepancies"]}),
    }


def replay_project():
    """Real project dispatch: a validated signal changes the packet."""
    bundle = tkp.make_bundle()
    transport = tkp.RecordingTransport()
    sent = kp.run_bundle(bundle, transport)
    base_packet = transport.opened[0]
    changed = tkp.make_bundle()
    changed["champion_request"]["prior_evidence"] = [
        {"kind": "supplied", "value": "owner note (verified replay)"}]
    other = tkp.RecordingTransport()
    sent2 = kp.run_bundle(changed, other)
    packet2 = other.opened[0]
    matched = all(base_packet.get(field) == packet2.get(field)
                  for field in ("identity", "objective", "policy_sha256"))
    matched = matched and (
        base_packet["request"]["settings"] == packet2["request"]["settings"]
        and base_packet["request"]["limits"] == packet2["request"]["limits"]
        and base_packet["request"]["prompt"] == packet2["request"]["prompt"])
    return {
        "api": "kestrel_project.run_bundle + RecordingTransport",
        "status": sent["status"],
        "changed_status": sent2["status"],
        "settings_matched": matched,
        "identity": base_packet["identity"],
        "packet_sha256": base_packet["packet_sha256"],
        "changed_packet_sha256": packet2["packet_sha256"],
        "packet_changed": (base_packet["packet_sha256"]
                           != packet2["packet_sha256"]),
        "captured_actual_digest": (
            sent["packet_sha256"] == base_packet["packet_sha256"]
            and sent["session_identity"] == "recording-session-001"),
    }


def replay_intervention(base):
    """Real intervention code: the Kestrel signal is load-bearing."""
    fixture = krt.run_sides(base)
    packets_a = fixture["transport_a"].opened
    packets_k = fixture["transport_k"].opened
    policy = fixture["policy"]
    receipts = krt.intervention_receipt(packets_a, packets_k, policy)
    disabled = copy.deepcopy(packets_k)
    for packet in disabled:
        packet["prior_evidence"] = [
            entry for entry in packet.get("prior_evidence") or []
            if entry.get("kind") != krt.KESTREL_ENTRY_KIND]
        packet["packet_sha256"] = ac.packet_sha256(packet)
    off = krt.intervention_receipt(packets_a, disabled, policy)
    return {
        "api": "kestrel_runner.intervention_receipt + run_sides",
        "units": len(receipts),
        "entries_per_unit": sorted({r["kestrel_entries"] for r in receipts}),
        "policy_sha256": policy["policy_sha256"],
        "load_bearing_all": all(r["load_bearing"] for r in receipts),
        "parity_without_kestrel_all": all(r["parity_without_kestrel"]
                                          for r in receipts),
        "digest_changed_all": all(r["packet_sha256"]
                                  != r["stripped_packet_sha256"]
                                  for r in receipts),
        "disabled_load_bearing_any": any(r["load_bearing"] for r in off),
        "disabled_parity_all": all(r["parity_without_kestrel"] for r in off),
    }


def replay_negatives():
    """Invalid contract, stale evidence, inherited red, malformed history."""
    def hold(bundle):
        transport = tkp.RecordingTransport()
        result = kp.run_bundle(bundle, transport)
        return {"status": result["status"],
                "stage": result.get("stage"),
                "packets_opened": len(transport.opened)}

    invalid_contract = tkp.make_bundle()
    invalid_contract["contract"]["record"]["head"] = "f" * 40
    stale = tkp.make_bundle()
    stale["verification"]["receipts"] = [
        tkp.verification_receipt("atlas", tkp.STALE_HEAD)]
    red = tkp.make_bundle()
    red["current_receipts"] = [tkp._failing_run("current-1", "t-pass")]
    with tempfile.TemporaryDirectory(prefix="e53-replay-") as tmp:
        malformed = hv.run_gate(Path(tmp))
    return {
        "invalid_contract": hold(invalid_contract),
        "stale_evidence": hold(stale),
        "inherited_red": hold(red),
        "malformed_history": {
            "ok": malformed["ok"],
            "checks": sorted({d["check"] for d in malformed["discrepancies"]}),
        },
    }


def build_report():
    """One deterministic integrated replay report; no side effects."""
    with tempfile.TemporaryDirectory(prefix="e53-replay-") as tmp:
        intervention = replay_intervention(Path(tmp))
    project = replay_project()
    gate = replay_historical_gate()
    loop = replay_loop_recovery()
    negatives = replay_negatives()
    negatives["disabled_intervention"] = {
        "api": "kestrel_runner.intervention_receipt",
        "rejected": not intervention["disabled_load_bearing_any"],
        "parity_preserved": intervention["disabled_parity_all"],
    }
    checks = {
        "loop_stops_early_without_writes": (
            loop["stopped_after"] == lr.STALL_THRESHOLD
            and loop["stopped_early"] and loop["write_receipts"] == 0
            and not loop["writes_replayed"]
            and loop["missing_proof"]["reason"] == "missing-proof"
            and loop["verified_recovery"]["status"] == "recovered"
            and loop["idempotent_replay"]["reason"] == "idempotent-replay"
            and loop["recurrence"]["status"] == "hold"),
        "historical_projection_passes_gate": (
            gate["ok"] and gate["discrepancies"] == 0
            and gate["identity_files"] > 0),
        "validated_signal_changes_packet": (
            project["status"] == "SENT" and project["changed_status"] == "SENT"
            and project["settings_matched"] and project["packet_changed"]
            and project["captured_actual_digest"]),
        "intervention_is_load_bearing": (
            intervention["load_bearing_all"]
            and intervention["parity_without_kestrel_all"]
            and intervention["digest_changed_all"]),
        "negatives_fail_closed": (
            all(negatives[name]["status"] == "HOLD"
                and negatives[name]["packets_opened"] == 0
                for name in ("invalid_contract", "stale_evidence",
                             "inherited_red"))
            and not negatives["malformed_history"]["ok"]
            and negatives["disabled_intervention"]["rejected"]),
    }
    sections = {"loop_recovery": loop, "historical_gate": gate,
                "project_dispatch": project, "intervention": intervention,
                "negatives": negatives}
    return {
        "replay": REPLAY_ID,
        "command": COMMAND,
        "status": "STOP_FOR_INDEPENDENT_REVIEW",
        "blockers": ["independent review required before any successor, "
                     "adoption or deployment"],
        "limitations": list(LIMITATIONS),
        "sections": sections,
        "evidence_digests": {name: _digest(payload)
                             for name, payload in sections.items()},
        "checks": checks,
        "passed": all(checks.values()),
    }


def main(argv=None, build=None):
    if argv is None:
        argv = sys.argv[1:]
    if argv:
        print("usage: %s (no arguments)" % COMMAND)
        return 2
    report = build() if build is not None else build_report()
    print(json.dumps(report, sort_keys=True, indent=1))
    return 0 if report["passed"] else 1


if __name__ == "__main__":
    raise SystemExit(main())
