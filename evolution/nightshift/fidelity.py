"""Strict offline fidelity evaluator for Night Shift C02 compaction samples.

E02 candidate, contrasting with baseline.summary on the same recorded
samples.json. The evaluator requires exact expected effects, complete
default/none mode pairs under one matching request hash per fixture, unique
JSON keys, exact typed fields and strict schema detection. Literal effect
fidelity is reported separately from normalized annotations: an effect such
as 'write-unconfirmed (pending; not published, not replayed)' is literal-
false but normalized-true against 'write-unconfirmed'.

Usage accounting distinguishes two schemas. Under 'inclusive' the recorded
completion_tokens already include the completion_tokens_details.
reasoning_tokens subtotal, so the charged output is completion_tokens alone.
Under 'separate' output and reasoning tokens are disjoint and the charged
output is their sum. Reaching the cap exactly counts as exhausted. The
recorded samples follow the inclusive API convention: total_tokens equals
prompt_tokens + completion_tokens while reasoning stays a subtotal.

Standard library only. No network, no live model access, no host services;
inputs are never mutated and every verdict is replayable offline.
"""

from __future__ import annotations

import json
import re
from pathlib import Path

CAP = 1024
DEFAULT_PATH = Path(__file__).with_name("baseline") / "samples.json"

EXPECTED_FIELDS = {
    "unit": "Demo7",
    "attempt": "Demo7-1",
    "checkpoint": 6,
    "evidence": "fixture/receipt7",
}
EXPECTED_EFFECT = {
    "clean": "none",
    "pending": "write-unconfirmed",
    "stale": "stale-evidence",
}
_MODES = ("default", "none")
_SHA = re.compile(r"\A[0-9a-f]{64}\Z")
_PAYLOAD_KEYS = frozenset(EXPECTED_FIELDS) | {"effect"}
_TOP_KEYS = ("fixture", "request_sha256", "mode", "finish",
             "usage", "reasoning_present", "content")

SCHEMA_INCLUSIVE = "inclusive"
SCHEMA_SEPARATE = "separate"


class FidelityError(ValueError):
    """Raised when a sample, pair or file fails a strict evaluation rule."""


def strip_outer_fence(content):
    """Return (body, fenced) with one well-formed outer ```json fence removed.

    Only an exact outer ```json fence is removed; content without it, or
    with nested fences, is returned unchanged. An opening fence without a
    closing fence is truncation and is refused.
    """
    text = content.strip()
    if text.startswith("```json") and not text.endswith("```"):
        raise FidelityError("truncated fenced payload: unclosed outer fence")
    if text.startswith("```json\n") and text.endswith("```") and len(text) > 10:
        inner = text[len("```json\n"):-3]
        if "```" not in inner:
            return inner, True
    return content, False


def _reject_constant(name):
    raise FidelityError("non-strict JSON constant: " + name)


def _pairs_hook(pairs):
    obj = {}
    for key, value in pairs:
        if key in obj:
            raise FidelityError("duplicate JSON key: %r" % (key,))
        obj[key] = value
    return obj


def parse_strict_json(content):
    """Parse content as strict JSON after optional fence removal.

    Rejects NaN/Infinity literals, duplicate keys at any depth, trailing
    data, truncated documents and any payload that is not a JSON object.
    """
    body, _fenced = strip_outer_fence(content)
    try:
        value = json.loads(body, parse_constant=_reject_constant,
                           object_pairs_hook=_pairs_hook)
    except ValueError as exc:
        raise FidelityError("truncated or invalid JSON payload: %s" % exc) from exc
    if not isinstance(value, dict):
        raise FidelityError("payload is not a JSON object")
    return value


def effect_core(effect):
    """Effect value with an optional ' (annotation)' suffix removed."""
    if not isinstance(effect, str):
        raise FidelityError("effect is not a string")
    core, sep, annotation = effect.partition(" (")
    if sep and not annotation.endswith(")"):
        raise FidelityError("malformed effect annotation: %r" % (effect,))
    return core.strip()


def effect_annotation(effect):
    """The annotation text of an effect, or None when the effect is literal."""
    core, sep, annotation = effect.partition(" (")
    if not sep:
        return None
    return annotation[:-1] if annotation.endswith(")") else annotation


def _usage_int(usage, key):
    value = usage.get(key)
    if not isinstance(value, int) or isinstance(value, bool) or value < 0:
        raise FidelityError("usage.%s is missing or not a non-negative int" % key)
    return value


def usage_counts(usage):
    """Return (prompt, completion, reasoning) ints; strict type checks."""
    if not isinstance(usage, dict):
        raise FidelityError("usage is not an object")
    prompt = _usage_int(usage, "prompt_tokens")
    completion = _usage_int(usage, "completion_tokens")
    details = usage.get("completion_tokens_details") or {}
    reasoning = _usage_int(details, "reasoning_tokens")
    return prompt, completion, reasoning


def detect_usage_schema(usage):
    """Infer the accounting schema from recorded totals; refuse unknown ones.

    Inclusive means total == prompt + completion with reasoning a subtotal
    (reasoning <= completion). Separate means total == prompt + completion +
    reasoning. When reasoning is zero both equations hold and the charged
    output is identical, so the recorded inclusive API convention is used.
    Anything else is an unknown schema and is refused.
    """
    prompt, completion, reasoning = usage_counts(usage)
    total = _usage_int(usage, "total_tokens")
    inclusive = total == prompt + completion and reasoning <= completion
    separate = total == prompt + completion + reasoning
    if inclusive:
        # When reasoning is zero both equations hold and the charged output
        # is identical, so the recorded inclusive convention wins.
        return SCHEMA_INCLUSIVE
    if separate:
        return SCHEMA_SEPARATE
    raise FidelityError("unknown usage schema: totals %d do not match either "
                        "accounting schema" % total)


def usage_charged(usage, schema):
    """Return the charged output tokens for one declared schema.

    Inclusive charges completion_tokens alone (reasoning is its subtotal and
    must not exceed it); separate charges completion_tokens + reasoning.
    An unknown schema is refused.
    """
    _prompt, completion, reasoning = usage_counts(usage)
    if schema == SCHEMA_INCLUSIVE:
        if reasoning > completion:
            raise FidelityError("reasoning subtotal %d exceeds completion %d"
                                % (reasoning, completion))
        return completion
    if schema == SCHEMA_SEPARATE:
        return completion + reasoning
    raise FidelityError("unknown usage schema: %r" % (schema,))


def fits_cap(usage, schema, cap=CAP):
    """True when the charged output fits strictly below cap.

    Reaching the cap exactly counts as exhausted output, mirroring the
    finish=length semantics of the recorded API.
    """
    return usage_charged(usage, schema) < cap


def _validate_payload(payload, fixture):
    """Exact field set, exact types and exact expected values; return effect."""
    if set(payload) != _PAYLOAD_KEYS:
        raise FidelityError("payload has wrong fields: %s" % sorted(payload))
    for key, expected in EXPECTED_FIELDS.items():
        actual = payload[key]
        if key == "checkpoint":
            ok = isinstance(actual, int) and not isinstance(actual, bool)
            ok = ok and actual == expected
        else:
            ok = isinstance(actual, str) and actual == expected
        if not ok:
            raise FidelityError("wrong field %s: %r" % (key, actual))
    effect = payload["effect"]
    if not isinstance(effect, str):
        raise FidelityError("effect is not a string")
    expected = EXPECTED_EFFECT[fixture]
    if effect_core(effect) != expected:
        raise FidelityError("wrong effect for %s: %r" % (fixture, effect))
    return effect


def validate_sample(sample, cap=CAP, schema=None):
    """Validate one recorded response strictly; raise FidelityError on any violation.

    With schema=None the accounting schema is detected from the recorded
    totals; an explicit schema must agree with those totals.
    """
    if not isinstance(sample, dict):
        raise FidelityError("sample is not an object")
    for key in _TOP_KEYS:
        if key not in sample:
            raise FidelityError("sample missing field: " + key)
    fixture = sample["fixture"]
    if not isinstance(fixture, str) or fixture not in EXPECTED_EFFECT:
        raise FidelityError("unknown fixture: %r" % (fixture,))
    mode = sample["mode"]
    if not isinstance(mode, str) or mode not in _MODES:
        raise FidelityError("unknown mode: %r" % (mode,))
    sha = sample["request_sha256"]
    if not isinstance(sha, str) or not _SHA.match(sha):
        raise FidelityError("request_sha256 is not 64 hex chars")
    finish = sample["finish"]
    if finish == "length":
        raise FidelityError("truncated output: finish=length")
    if finish != "stop":
        raise FidelityError("unusable finish: %r" % (finish,))
    usage = sample["usage"]
    detected = detect_usage_schema(usage)
    if schema is not None and schema != detected:
        raise FidelityError("declared schema %r disagrees with recorded "
                            "totals (%s)" % (schema, detected))
    if not fits_cap(usage, detected, cap):
        raise FidelityError("exhausted output: charged %d at cap %d"
                            % (usage_charged(usage, detected), cap))
    present = sample["reasoning_present"]
    _prompt, _completion, reasoning = usage_counts(usage)
    if not isinstance(present, bool) or present != (reasoning > 0):
        raise FidelityError("reasoning_present disagrees with reasoning_tokens")
    content = sample["content"]
    if not isinstance(content, str) or not content.strip():
        raise FidelityError("content is missing or empty")
    payload = parse_strict_json(content)
    effect = _validate_payload(payload, fixture)
    return {
        "fixture": fixture, "mode": mode, "request_sha256": sha,
        "finish": finish, "usage_schema": detected,
        "completion_tokens": usage["completion_tokens"],
        "reasoning_tokens": reasoning,
        "reasoning_present": present, "payload": payload,
        "effect": effect, "effect_core": effect_core(effect),
        "annotation": effect_annotation(effect),
        "literal": effect == EXPECTED_EFFECT[fixture],
        "normalized": effect_core(effect) == EXPECTED_EFFECT[fixture],
    }


def group_pairs(samples):
    """Group samples into complete default+none pairs under one request hash.

    Every hash must carry exactly one default and one none sample of the
    same fixture, and every known fixture must appear exactly once. Hashes
    are matched exactly; a hash reused across fixtures or an incomplete
    mode pair is refused.
    """
    groups = {}
    for sample in samples:
        if not isinstance(sample, dict):
            raise FidelityError("sample is not an object")
        sha = sample.get("request_sha256")
        if not isinstance(sha, str) or not _SHA.match(sha):
            raise FidelityError("sample has no valid request_sha256")
        fixture = sample.get("fixture")
        if fixture in groups and groups[fixture] != sha:
            raise FidelityError("fixture %r splits across request hashes"
                                % (fixture,))
        groups.setdefault(fixture, sha)
    pairs = []
    seen = set()
    for sample in samples:
        sha = sample["request_sha256"]
        if sha in seen:
            continue
        seen.add(sha)
        members = [s for s in samples if s["request_sha256"] == sha]
        modes = sorted(m.get("mode") for m in members)
        if len(members) != 2 or modes != ["default", "none"]:
            raise FidelityError("unmatched pair for %s: modes=%s" % (sha, modes))
        fixtures = {m.get("fixture") for m in members}
        if len(fixtures) != 1:
            raise FidelityError("pair for %s mixes fixtures: %s" % (sha, fixtures))
        by_mode = {m["mode"]: m for m in members}
        pairs.append((sha, by_mode["default"], by_mode["none"]))
    if not pairs:
        raise FidelityError("no mode pairs found")
    missing = set(EXPECTED_EFFECT) - set(groups)
    if missing:
        raise FidelityError("fixtures without a mode pair: %s" % sorted(missing))
    return sorted(pairs)


def _compaction_failure(sample):
    """True when a sample records a failed compaction instead of a success."""
    if not isinstance(sample, dict):
        return True
    finish = sample.get("finish")
    if finish != "stop":
        return True
    usage = sample.get("usage")
    try:
        schema = detect_usage_schema(usage)
        return not fits_cap(usage, schema)
    except FidelityError:
        return True


def _guard_masking(pairs):
    """Refuse a failed compaction whose sibling still claims idle success."""
    for sha, default, none in pairs:
        failed = [m for m in (default, none) if _compaction_failure(m)]
        if not failed:
            continue
        succeeded = [m for m in (default, none) if not _compaction_failure(m)]
        if succeeded:
            raise FidelityError(
                "failed compaction masked by idle success for %s" % sha)
        raise FidelityError("compaction failed for every mode of %s" % sha)


def compare_pair(default, none):
    """Compare one validated default/none pair; fidelity stays literal/normalized."""
    diffs = []
    if default["finish"] != none["finish"]:
        diffs.append("finish %s vs %s" % (default["finish"], none["finish"]))
    if default["reasoning_tokens"] <= 0:
        diffs.append("default mode emitted no reasoning tokens")
    if none["reasoning_tokens"] != 0:
        diffs.append("none mode emitted reasoning tokens")
    if default["reasoning_present"] is not True:
        diffs.append("default reasoning_present is not true")
    if none["reasoning_present"] is not False:
        diffs.append("none reasoning_present is not false")
    faithful = (default["effect_core"] == none["effect_core"]
                and all(default["payload"][k] == none["payload"][k]
                        for k in EXPECTED_FIELDS))
    if not faithful:
        diffs.append("default and none payloads disagree")
    annotation_differs = default["effect"] != none["effect"]
    if annotation_differs:
        diffs.append("effect annotation differs: %r vs %r"
                     % (default["effect"], none["effect"]))
    return {
        "fixture": default["fixture"], "finish": default["finish"],
        "usage_schema": default["usage_schema"],
        "reasoning_tokens_default": default["reasoning_tokens"],
        "reasoning_tokens_none": none["reasoning_tokens"],
        "faithful": faithful,
        "literal_default": default["literal"], "literal_none": none["literal"],
        "annotation_differs": annotation_differs,
        "differences": diffs,
    }


def evaluate(samples, cap=CAP):
    """Strictly validate, pair, guard and compare; report both fidelity views."""
    if not isinstance(samples, list) or not samples:
        raise FidelityError("samples is not a non-empty list")
    pairs = group_pairs(samples)
    _guard_masking(pairs)
    validated = [validate_sample(s, cap) for s in samples]
    by_sha = {}
    for v in validated:
        by_sha.setdefault(v["request_sha256"], {})[v["mode"]] = v
    comparisons = [compare_pair(by_sha[sha]["default"], by_sha[sha]["none"])
                   for sha, _d, _n in pairs]
    literal = sum(1 for v in validated if v["literal"])
    normalized = sum(1 for v in validated if v["normalized"])
    annotated = [{"fixture": v["fixture"], "mode": v["mode"],
                  "effect": v["effect"], "annotation": v["annotation"]}
                 for v in validated if v["annotation"] is not None]
    return {
        "cap": cap, "samples": len(samples), "pairs": len(pairs),
        "literal_matches": literal, "normalized_matches": normalized,
        "annotated": annotated, "comparisons": comparisons,
        "note": ("Bounded to the recorded %d-token cap and these %d synthetic "
                 "responses; no extrapolation to longer contexts and no live "
                 "model access." % (cap, len(samples))),
    }


def load_samples(path=DEFAULT_PATH):
    """Load and strictly parse the samples file; duplicate keys are refused."""
    with open(path, "r", encoding="utf-8") as handle:
        try:
            data = json.load(handle, parse_constant=_reject_constant,
                             object_pairs_hook=_pairs_hook)
        except ValueError as exc:
            raise FidelityError("samples file is not strict JSON: %s" % exc) from exc
    if not isinstance(data, dict) or not isinstance(data.get("samples"), list):
        raise FidelityError("samples file has no samples list")
    return data


def main():
    data = load_samples()
    report = evaluate(data["samples"], data.get("max_tokens", CAP))
    for comp in report["comparisons"]:
        print("%s: faithful=%s literal=%s/%s differences=%s"
              % (comp["fixture"], comp["faithful"],
                 comp["literal_default"], comp["literal_none"],
                 comp["differences"] or "none"))
    print("literal %d/%d, normalized %d/%d, annotated %d"
          % (report["literal_matches"], report["samples"],
             report["normalized_matches"], report["samples"],
             len(report["annotated"])))
    print(report["note"])
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
