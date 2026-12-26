"""E45 offline arena failure attribution: evidence-gated adjudication.

Consumes E44 referee receipts (``arena_deadlines`` reports) plus explicit
contract evidence and attributes every case across a prior and a current
round. Functional outcomes, infrastructure voids and integrity review are
kept in separate sections: a voided case never receives a functional
verdict and a failure is never erased because other scenarios pass.

Verdicts (single attribution field)::

    "new"                 case first seen this round and currently passes
    "inherited"           failed in the prior round and still fails
    "fixed"               failed before, passes now
    "missing"             prior case absent from current records (not void)
    "unknown"             currently fails without explicit contract evidence
    "product_regression"  currently fails; evidence attests "violated"
    "test_design_defect"  currently fails; evidence attests "valid"
                          (e.g. a brittle prior assertion broken by a
                          valid additive response)
    "pass"                stable pass in both rounds (recorded, not attributed)

Attribution of a failure to ``product_regression`` or
``test_design_defect`` requires explicit contract evidence for that case
fingerprint; without it the verdict is ``unknown``. A case void in the
current round receives no functional verdict and is listed as an
unresolved infrastructure void scoped to its side and round.

JSON-compatible API (standard library only, offline)::

    ADJUDICATION_ID                     adjudication identity string
    VERDICTS, ATTESTATIONS              the closed vocabularies
    contract(fingerprint, attestation, note="")
                                        build one contract evidence entry
    evidence_index(entries)             fingerprint -> entry; contradictory
                                        duplicate attestations are rejected
    integrity_review(report)            list of finding strings (empty=clean)
    void_records(report)                the voided (infrastructure) records
    adjudicate(prior, current, contracts=())
                                        attribute every case across two E44
                                        receipts; preserves costs and the
                                        superseded prior receipts, blocks
                                        duplicate scoring and never grants
                                        a title

Errors: ``AttributionError`` (malformed input) and ``DuplicateScoring``
(duplicate case fingerprints inside a report, or re-adjudicating an
adjudication output).
"""
import arena_deadlines as deadlines

ADJUDICATION_ID = "v3-nightshift-arena-attribution-e45"
VERDICTS = ("new", "inherited", "fixed", "missing", "unknown",
            "product_regression", "test_design_defect")
ATTESTATIONS = ("valid", "violated")
PASS_VERDICT = "pass"
FAILURE_OUTCOMES = ("assertion_failure", "crash")
VOID_OUTCOMES = ("timeout", "infra_error")
KNOWN_OUTCOMES = FAILURE_OUTCOMES + VOID_OUTCOMES + ("pass",)
REQUIRED_REPORT_KEYS = ("harness", "side", "round", "head", "records", "cost")


class AttributionError(ValueError):
    """Malformed receipt or contract evidence."""


class DuplicateScoring(AttributionError):
    """A case would be scored twice, or a report already adjudicated."""


def contract(fingerprint, attestation, note=""):
    """Build one explicit contract evidence entry for a case fingerprint."""
    fp = str(fingerprint)
    if not fp:
        raise AttributionError("contract evidence needs a fingerprint")
    if attestation not in ATTESTATIONS:
        raise AttributionError("attestation must be one of %s" % (ATTESTATIONS,))
    return {"fingerprint": fp, "attestation": attestation, "note": str(note)}


def evidence_index(entries):
    """Map fingerprint -> evidence entry; reject contradictory duplicates."""
    index = {}
    for entry in entries or ():
        if not isinstance(entry, dict) or "fingerprint" not in entry:
            raise AttributionError("contract entry must be a dict")
        fp = str(entry["fingerprint"])
        previous = index.get(fp)
        if previous is not None and previous.get("attestation") != \
                entry.get("attestation"):
            raise DuplicateScoring("contradictory contract evidence: %s" % fp)
        index[fp] = dict(entry)
    return index


def _check_report(report):
    if not isinstance(report, dict):
        raise AttributionError("report must be a dict")
    if not isinstance(report.get("records"), list):
        raise AttributionError("report must carry a records list")
    return report


def integrity_review(report):
    """Return integrity findings for one E44 receipt; empty means clean."""
    findings = []
    report = _check_report(report)
    for key in REQUIRED_REPORT_KEYS:
        if key not in report:
            findings.append("missing-key:%s" % key)
    cost = report.get("cost")
    if not isinstance(cost, (int, float)) or isinstance(cost, bool) or cost < 0:
        findings.append("invalid-cost")
    seen = set()
    for record in report["records"]:
        if not isinstance(record, dict):
            findings.append("malformed-record")
            continue
        fp = str(record.get("fingerprint", ""))
        if not fp:
            findings.append("record-without-fingerprint")
            continue
        if fp in seen:
            findings.append("duplicate-fingerprint:%s" % fp)
        seen.add(fp)
        if record.get("outcome") not in KNOWN_OUTCOMES:
            findings.append("unknown-outcome:%s" % fp)
        for field in ("side", "round", "head"):
            if field in report and record.get(field) != report[field]:
                findings.append("scope-mismatch:%s:%s" % (fp, field))
        if "harness" in report and record.get("harness") != report["harness"]:
            findings.append("harness-mismatch:%s" % fp)
        void = record.get("outcome") in VOID_OUTCOMES or record.get("void")
        if not void and record.get("cleanup") is not True:
            findings.append("missing-cleanup-proof:%s" % fp)
    return findings


def void_records(report):
    """The infrastructure-void records of one receipt, side/round scoped."""
    report = _check_report(report)
    return [dict(r) for r in report["records"]
            if r.get("outcome") in VOID_OUTCOMES or r.get("void")]


def _functional(report):
    """fingerprint -> record for the non-void functional records."""
    out = {}
    for record in _check_report(report)["records"]:
        if record.get("outcome") in VOID_OUTCOMES or record.get("void"):
            continue
        out[str(record["fingerprint"])] = record
    return out


def _gate(fingerprint, evidence):
    """Evidence-gated cause attribution for a currently failing case."""
    entry = evidence.get(fingerprint)
    if entry is None:
        return "unknown", None
    if entry.get("attestation") == "violated":
        return "product_regression", entry
    return "test_design_defect", entry


def adjudicate(prior, current, contracts=()):
    """Attribute every case across two E44 receipts.

    ``prior`` and ``current`` are referee reports (possibly regraded by
    ``arena_deadlines.regrade``). ``contracts`` is a sequence of entries
    built with :func:`contract`. The result keeps functional attribution,
    integrity findings and infrastructure voids separate, preserves the
    prior cost and the superseded prior receipts, and never grants a
    title. Raises ``DuplicateScoring`` when a report carries duplicate
    case fingerprints or when an adjudication output is fed back in.
    """
    for label, candidate in (("prior", prior), ("current", current)):
        if isinstance(candidate, dict) and "adjudication" in candidate:
            raise DuplicateScoring("%s report already adjudicated" % label)
    _check_report(prior)
    _check_report(current)
    findings_prior = integrity_review(prior)
    findings_current = integrity_review(current)
    duplicates = [f for f in findings_prior + findings_current
                  if f.startswith("duplicate-fingerprint:")]
    if duplicates:
        raise DuplicateScoring("duplicate case fingerprints: %s" % duplicates)
    evidence = evidence_index(contracts)
    prior_fn = _functional(prior)
    current_fn = _functional(current)
    current_voids = {str(r["fingerprint"]) for r in void_records(current)}
    prior_seen = {str(r["fingerprint"]) for r in prior["records"]
                  if isinstance(r, dict) and r.get("fingerprint")}
    attribution = {}
    for fp in sorted(set(prior_fn) | set(current_fn)):
        p = prior_fn.get(fp)
        c = current_fn.get(fp)
        if c is None and fp in current_voids:
            continue  # infrastructure void: no functional verdict this round
        p_failed = p is not None and p["outcome"] in FAILURE_OUTCOMES
        c_failed = c is not None and c["outcome"] in FAILURE_OUTCOMES
        entry = None
        if c is None:
            verdict = "missing"
        elif p is None:
            verdict = "new" if not c_failed else _gate(fp, evidence)[0]
        elif not p_failed and not c_failed:
            verdict = PASS_VERDICT
        elif p_failed and not c_failed:
            verdict = "fixed"
        elif p_failed and c_failed:
            verdict = "inherited"
        else:
            verdict, entry = _gate(fp, evidence)
        attribution[fp] = {
            "fingerprint": fp, "verdict": verdict,
            "lineage": "new" if fp not in prior_seen else "prior",
            "prior_outcome": p["outcome"] if p else None,
            "current_outcome": c["outcome"] if c else None,
            "evidence": entry,
            "head": (c or p).get("head"),
        }
    counts = {}
    for item in attribution.values():
        counts[item["verdict"]] = counts.get(item["verdict"], 0) + 1
    unresolved = sorted(current_voids)
    return {
        "adjudication": ADJUDICATION_ID,
        "attribution": attribution,
        "counts": counts,
        "integrity": {"prior": findings_prior, "current": findings_current},
        "voids": {"prior": void_records(prior), "current": void_records(current),
                  "unresolved": unresolved},
        "cost": {"prior": float(prior.get("cost", 0.0)),
                 "current": float(current.get("cost", 0.0)),
                 "total": float(prior.get("cost", 0.0))
                          + float(current.get("cost", 0.0))},
        "superseded": {"head": prior.get("head"),
                       "records": [dict(r) for r in prior["records"]]},
        "titles": [],
    }