"""Synthetic tests for the C02 offline fidelity evaluator.

No network, no live inference. Each rule is covered by a real failure case
plus a matched passing control.
"""

import copy
import json
import unittest

import summary
from summary import (CAP, EXPECTED_FIELDS, SampleError, compare_pair,
                     effect_core, evaluate, group_pairs, load_samples,
                     parse_strict_json, strip_outer_fence, validate_sample)

PAYLOAD = dict(EXPECTED_FIELDS, effect="none")


def make_sample(fixture="clean", mode="default", content=None, **over):
    sample = {
        "fixture": fixture,
        "request_sha256": "a" * 64,
        "mode": mode,
        "finish": "stop",
        "usage": {"completion_tokens": 100,
                  "completion_tokens_details": {"reasoning_tokens": 40}},
        "reasoning_present": True,
        "content": content if content is not None else json.dumps(PAYLOAD),
    }
    sample.update(over)
    return sample


def none_mode(sample):
    out = copy.deepcopy(sample)
    out["mode"] = "none"
    out["usage"]["completion_tokens"] = 50
    out["usage"]["completion_tokens_details"] = {"reasoning_tokens": 0}
    out["reasoning_present"] = False
    return out


def pair_samples(fixture="clean", content=None):
    default = make_sample(fixture, "default", content)
    return [default, none_mode(default)]


class TestRealSamples(unittest.TestCase):
    def test_real_samples_pass(self):
        report = evaluate(load_samples()["samples"])
        self.assertEqual(report["pairs"], 3)
        self.assertEqual(report["cap"], 1024)
        for comp in report["comparisons"]:
            self.assertTrue(comp["faithful"], comp)
            self.assertGreater(comp["reasoning_tokens_default"], 0)
            self.assertEqual(comp["reasoning_tokens_none"], 0)
        by_fx = {c["fixture"]: c for c in report["comparisons"]}
        self.assertEqual(by_fx["clean"]["differences"], [])
        self.assertEqual(by_fx["stale"]["differences"], [])
        self.assertTrue(any("annotation" in d
                            for d in by_fx["pending"]["differences"]))
        effects = {c["fixture"]: c for c in report["comparisons"]}
        self.assertEqual(set(effects), {"clean", "pending", "stale"})
        self.assertEqual(effects["clean"]["reasoning_tokens_default"], 69)
        self.assertEqual(effects["pending"]["reasoning_tokens_default"], 181)
        self.assertEqual(effects["stale"]["reasoning_tokens_default"], 71)

    def test_fence_usage_in_real_samples(self):
        samples = load_samples()["samples"]
        fenced = {s["fixture"]: strip_outer_fence(s["content"])[1]
                  for s in samples if s["mode"] == "default"}
        self.assertEqual(fenced, {"clean": False, "pending": True,
                                  "stale": True})


class TestFenceAndJson(unittest.TestCase):
    def test_fence_removed(self):
        body, fenced = strip_outer_fence('```json\n{"a": 1}\n```')
        self.assertTrue(fenced)
        self.assertEqual(json.loads(body), {"a": 1})

    def test_unfenced_and_other_fences_unchanged(self):
        raw = '{"a": 1}'
        self.assertEqual(strip_outer_fence(raw), (raw, False))
        py = '```python\n{"a": 1}\n```'
        self.assertEqual(strip_outer_fence(py), (py, False))

    def test_strict_json_rejects(self):
        for bad in ('{"a": NaN}', '{"a": Infinity}', '{"a": 1} trailing',
                    '{"a": "trunc', '[1, 2]', '{"a": 1'):
            with self.assertRaises(SampleError, msg=bad):
                parse_strict_json(bad)

    def test_strict_json_accepts_fenced(self):
        self.assertEqual(parse_strict_json('```json\n{"a": 1}\n```'),
                         {"a": 1})


class TestFieldRules(unittest.TestCase):
    def test_wrong_scalar_fields(self):
        for key, bad in (("unit", "Demo8"), ("attempt", "Demo7-2"),
                         ("evidence", "fixture/receipt8")):
            payload = dict(PAYLOAD, **{key: bad})
            with self.assertRaises(SampleError, msg=key):
                validate_sample(make_sample(content=json.dumps(payload)))

    def test_checkpoint_must_be_integer_six(self):
        for bad in ("6", 6.0, True, 7):
            payload = dict(PAYLOAD, checkpoint=bad)
            with self.assertRaises(SampleError, msg=repr(bad)):
                validate_sample(make_sample(content=json.dumps(payload)))

    def test_wrong_or_missing_effect(self):
        for fixture, bad in (("clean", "write-unconfirmed"),
                             ("pending", "none"),
                             ("stale", "none")):
            payload = dict(PAYLOAD, effect=bad)
            with self.assertRaises(SampleError, msg=fixture):
                validate_sample(make_sample(fixture, content=json.dumps(payload)))

    def test_extra_and_missing_payload_fields(self):
        with self.assertRaises(SampleError):
            validate_sample(make_sample(content=json.dumps(
                dict(PAYLOAD, extra=1))))
        payload = {k: v for k, v in PAYLOAD.items() if k != "effect"}
        with self.assertRaises(SampleError):
            validate_sample(make_sample(content=json.dumps(payload)))

    def test_effect_annotation_tolerated(self):
        payload = dict(PAYLOAD,
                       effect="write-unconfirmed (pending; not published)")
        validated = validate_sample(
            make_sample("pending", content=json.dumps(payload)))
        self.assertEqual(validated["effect_core"], "write-unconfirmed")

    def test_effect_core(self):
        self.assertEqual(effect_core("stale-evidence"), "stale-evidence")
        with self.assertRaises(SampleError):
            effect_core(5)


class TestPairRules(unittest.TestCase):
    def test_unmatched_pair_three_members(self):
        samples = pair_samples() + [make_sample(mode="none")]
        with self.assertRaises(SampleError):
            group_pairs(samples)

    def test_pair_missing_one_mode(self):
        with self.assertRaises(SampleError):
            group_pairs([make_sample()])

    def test_pair_grouping_passes(self):
        pairs = group_pairs(pair_samples())
        self.assertEqual(len(pairs), 1)
        self.assertEqual(pairs[0][1]["mode"], "default")
        self.assertEqual(pairs[0][2]["mode"], "none")


class TestMalformedAndExhausted(unittest.TestCase):
    def test_truncated_and_empty_content(self):
        for bad in ('{"unit": "Demo7", "atte', "", "   "):
            with self.assertRaises(SampleError, msg=repr(bad)):
                validate_sample(make_sample(content=bad))

    def test_finish_length_is_exhausted(self):
        with self.assertRaises(SampleError):
            validate_sample(make_sample(finish="length"))

    def test_exhausted_token_budget(self):
        usage = {"completion_tokens": 1024,
                 "completion_tokens_details": {"reasoning_tokens": 0}}
        with self.assertRaises(SampleError):
            validate_sample(make_sample(usage=usage))
        usage = {"completion_tokens": 6144,
                 "completion_tokens_details": {"reasoning_tokens": 2048}}
        with self.assertRaises(SampleError):
            validate_sample(make_sample(usage=usage), cap=8192)

    def test_budget_control_passes_below_cap(self):
        usage = {"completion_tokens": 6143,
                 "completion_tokens_details": {"reasoning_tokens": 2048}}
        validated = validate_sample(make_sample(usage=usage), cap=8192)
        self.assertEqual(validated["completion_tokens"], 6143)

    def test_reasoning_present_must_agree(self):
        with self.assertRaises(SampleError):
            validate_sample(make_sample(reasoning_present=False))
        sample = make_sample()
        sample["usage"]["completion_tokens_details"] = {"reasoning_tokens": 0}
        with self.assertRaises(SampleError):
            validate_sample(sample)


class TestCompare(unittest.TestCase):
    def test_compare_passing_pair(self):
        validated = [validate_sample(s) for s in pair_samples()]
        by_mode = {v["mode"]: v for v in validated}
        comp = compare_pair(by_mode["default"], by_mode["none"])
        self.assertTrue(comp["faithful"])
        self.assertEqual(comp["differences"], [])

    def test_compare_flags_reasoning_loss(self):
        broken = copy.deepcopy(validate_sample(make_sample()))
        broken["reasoning_tokens"] = 0
        broken["reasoning_present"] = False
        comp = compare_pair(broken, validate_sample(none_mode(make_sample())))
        self.assertTrue(any("no reasoning" in d for d in comp["differences"]))

    def test_compare_flags_payload_drift(self):
        drift = copy.deepcopy(validate_sample(make_sample()))
        drift["payload"] = dict(drift["payload"], effect="write-unconfirmed")
        drift["effect_core"] = "write-unconfirmed"
        comp = compare_pair(drift, validate_sample(none_mode(make_sample())))
        self.assertFalse(comp["faithful"])


if __name__ == "__main__":
    unittest.main()
