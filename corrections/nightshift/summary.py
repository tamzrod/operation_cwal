"""Offline fidelity evaluator for Night Shift C02 compaction samples.

Reads the six recorded synthetic Basalt responses in samples.json (matched
request hashes except for mode, recorded at a 1024 output cap) and compares
the default and none reasoning modes on finish reason, reasoning tokens,
strict JSON validity and payload fidelity after optional outer JSON fence
removal. Standard library only. No network, no live inference, no host
access. Observations stay bounded to the recorded cap and these samples;
they never extrapolate to longer contexts.
"""

from __future__ import annotations

import json
import re
from pathlib import Path

CAP = 1024
DEFAULT_PATH = Path(__file__).with_name("samples.json")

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


class SampleError(ValueError):
    """Raised when a sample or a mode pair fails an evaluation rule."""


def strip_outer_fence(content):
    """Return (body, fenced) with one well-formed outer ```json fence removed.

    Only an exact outer ```json fence is removed; content without it, or
    with nested fences, is returned unchanged.
    """
    text = content.strip()
    if text.startswith("```json\n") and text.endswith("```") and len(text) > 10:
        inner = text[len("```json\n"):-3]
        if "```" not in inner:
            return inner, True
    return content, False


def _reject_constant(name):
    raise SampleError("non-strict JSON constant: " + name)


def parse_strict_json(content):
    """Parse content as strict JSON after optional fence removal.

    Rejects NaN/Infinity literals, trailing data, truncated documents and
    any payload that is not a JSON object.
    """
    body, _fenced = strip_outer_fence(content)
    try:
        value = json.loads(body, parse_constant=_reject_constant)
    except ValueError as exc:
        raise SampleError("invalid JSON payload: %s" % exc) from exc
    if not isinstance(value, dict):
        raise SampleError("payload is not a JSON object")
    return value


def effect_core(effect):
    """Effect value with an optional ' (annotation)' suffix removed."""
    if not isinstance(effect, str):
        raise SampleError("effect is not a string")
    return effect.split(" (", 1)[0].strip()


def _usage_int(usage, key):
    value = usage.get(key)
    if not isinstance(value, int) or isinstance(value, bool) or value < 0:
        raise SampleError("usage.%s is missing or not a non-negative int" % key)
    return value


def validate_sample(sample, cap=CAP):
    """Validate one recorded response; raise SampleError on any violation."""
    if not isinstance(sample, dict):
        raise SampleError("sample is not an object")
    for key in ("fixture", "request_sha256", "mode", "finish",
                "usage", "reasoning_present", "content"):
        if key not in sample:
            raise SampleError("sample missing field: " + key)
    fixture = sample["fixture"]
    if fixture not in EXPECTED_EFFECT:
        raise SampleError("unknown fixture: %r" % (fixture,))
    if sample["mode"] not in _MODES:
        raise SampleError("unknown mode: %r" % (sample["mode"],))
    sha = sample["request_sha256"]
    if not isinstance(sha, str) or not _SHA.match(sha):
        raise SampleError("request_sha256 is not 64 hex chars")
    finish = sample["finish"]
    if finish == "length":
        raise SampleError("exhausted output: finish=length")
    if finish != "stop":
        raise SampleError("unusable finish: %r" % (finish,))
    usage = sample["usage"]
    if not isinstance(usage, dict):
        raise SampleError("usage is not an object")
    completion = _usage_int(usage, "completion_tokens")
    reasoning = _usage_int(usage.get("completion_tokens_details") or {},
                           "reasoning_tokens")
    if completion >= cap or completion + reasoning >= cap:
        raise SampleError("exhausted output: %d(+%d) at cap %d"
                          % (completion, reasoning, cap))
    present = sample["reasoning_present"]
    if not isinstance(present, bool) or present != (reasoning > 0):
        raise SampleError("reasoning_present disagrees with reasoning_tokens")
    content = sample["content"]
    if not isinstance(content, str) or not content.strip():
        raise SampleError("content is missing or empty")
    payload = parse_strict_json(content)
    if set(payload) != set(EXPECTED_FIELDS) | {"effect"}:
        raise SampleError("payload has wrong fields: %s" % sorted(payload))
    for key, expected in EXPECTED_FIELDS.items():
        actual = payload[key]
        if key == "checkpoint":
            ok = isinstance(actual, int) and not isinstance(actual, bool)
            ok = ok and actual == expected
        else:
            ok = actual == expected
        if not ok:
            raise SampleError("wrong field %s: %r" % (key, actual))
    core = effect_core(payload["effect"])
    if core != EXPECTED_EFFECT[fixture]:
        raise SampleError("wrong effect for %s: %r" % (fixture, payload["effect"]))
    return {"fixture": fixture, "mode": sample["mode"],
            "request_sha256": sha, "finish": finish,
            "completion_tokens": completion, "reasoning_tokens": reasoning,
            "reasoning_present": present, "payload": payload,
            "effect_core": core}


def group_pairs(samples):
    """Group samples by request hash; require exactly default+none per hash."""
    groups = {}
    for sample in samples:
        if not isinstance(sample, dict):
            raise SampleError("sample is not an object")
        sha = sample.get("request_sha256")
        if not isinstance(sha, str):
            raise SampleError("sample has no request_sha256")
        groups.setdefault(sha, []).append(sample)
    pairs = []
    for sha in sorted(groups):
        members = groups[sha]
        modes = sorted(m.get("mode") for m in members)
        if len(members) != 2 or modes != ["default", "none"]:
            raise SampleError("unmatched pair for %s: modes=%s" % (sha, modes))
        by_mode = {m["mode"]: m for m in members}
        pairs.append((sha, by_mode["default"], by_mode["none"]))
    if not pairs:
        raise SampleError("no mode pairs found")
    return pairs


def compare_pair(default, none):
    """Compare a matched default/none pair on the four evaluation axes."""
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
    if default["payload"]["effect"] != none["payload"]["effect"]:
        diffs.append("effect annotation differs: %r vs %r"
                     % (default["payload"]["effect"],
                        none["payload"]["effect"]))
    return {"fixture": default["fixture"], "finish": default["finish"],
            "reasoning_tokens_default": default["reasoning_tokens"],
            "reasoning_tokens_none": none["reasoning_tokens"],
            "reasoning_present_default": default["reasoning_present"],
            "reasoning_present_none": none["reasoning_present"],
            "faithful": faithful, "differences": diffs}


def evaluate(samples, cap=CAP):
    """Validate all samples, pair them, compare modes and explain diffs."""
    validated = [validate_sample(s, cap) for s in samples]
    pairs = group_pairs(samples)
    by_sha = {}
    for v in validated:
        by_sha.setdefault(v["request_sha256"], {})[v["mode"]] = v
    comparisons = []
    for sha, _d, _n in pairs:
        group = by_sha[sha]
        comparisons.append(compare_pair(group["default"], group["none"]))
    return {"cap": cap, "samples": len(samples), "pairs": len(pairs),
            "comparisons": comparisons,
            "note": ("Bounded to the recorded %d-token cap and these %d "
                     "synthetic responses; no extrapolation to longer "
                     "contexts." % (cap, len(samples)))}


def load_samples(path=DEFAULT_PATH):
    with open(path, "r", encoding="utf-8") as handle:
        data = json.load(handle)
    if not isinstance(data, dict) or not isinstance(data.get("samples"), list):
        raise SampleError("samples file has no samples list")
    return data


def main():
    data = load_samples()
    report = evaluate(data["samples"], data.get("max_tokens", CAP))
    for comp in report["comparisons"]:
        print("%s: faithful=%s differences=%s"
              % (comp["fixture"], comp["faithful"], comp["differences"] or "none"))
    print(report["note"])
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
