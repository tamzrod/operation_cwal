"""Independent regression tests for the E02 fidelity evaluator."""
import copy
import json
import unittest

import fidelity
from baseline import summary


def sha64(char):
    return char * 64


def make_sample(fixture="clean", mode="default", sha=None, finish="stop",
                content=None, usage=None, reasoning_present=None, **overrides):
    if sha is None:
        sha = sha64({"clean": "a", "pending": "b", "stale": "c"}.get(fixture, "x"))
    if usage is None:
        usage = dict(prompt_tokens=100, completion_tokens=200,
                     total_tokens=300,
                     prompt_tokens_details=dict(cached_tokens=0),
                     completion_tokens_details=dict(reasoning_tokens=0))
    if content is None:
        effect = fidelity.EXPECTED_EFFECT.get(fixture, "none")
        content = json.dumps(dict(unit="Demo7", attempt="Demo7-1",
                                  checkpoint=6, effect=effect,
                                  evidence="fixture/receipt7"))
    if reasoning_present is None:
        details = usage.get("completion_tokens_details") or {}
        reasoning_present = details.get("reasoning_tokens", 0) > 0
    sample = dict(fixture=fixture, request_sha256=sha, mode=mode, finish=finish,
                  usage=usage, reasoning_present=reasoning_present, content=content)
    sample.update(overrides)
    return sample


def make_pair(fixture="clean", **overrides):
    default = make_sample(fixture, "default", **overrides)
    none = make_sample(fixture, "none", **overrides)
    return [default, none]


def full_samples():
    samples = []
    for fixture in ("clean", "pending", "stale"):
        samples += make_pair(fixture)
    return samples


def annotated_pending():
    pending = make_sample(
        "pending", "default",
        content='{"unit": "Demo7", "attempt": "Demo7-1", "checkpoint": 6, '
                '"effect": "write-unconfirmed (pending; not published)", '
                '"evidence": "fixture/receipt7"}')
    return make_pair("clean") + [pending, make_sample("pending", "none")] \
        + make_pair("stale")


class FidelityBaseline(unittest.TestCase):
    def test_recorded_samples_evaluate_strictly(self):
        data = fidelity.load_samples()
        report = fidelity.evaluate(data["samples"], data.get("max_tokens", fidelity.CAP))
        self.assertEqual(report["samples"], 6)
        self.assertEqual(report["pairs"], 3)
        self.assertEqual(report["literal_matches"], 5)
        self.assertEqual(report["normalized_matches"], 6)
        self.assertEqual(len(report["annotated"]), 1)
        entry = report["annotated"][0]
        self.assertEqual((entry["fixture"], entry["mode"]), ("pending", "default"))
        self.assertEqual(entry["annotation"], "pending; not published, not replayed")
        for comp in report["comparisons"]:
            self.assertTrue(comp["faithful"], comp)
            if comp["fixture"] == "pending":
                self.assertTrue(comp["annotation_differs"])
                self.assertEqual(len(comp["differences"]), 1)
                self.assertIn("effect annotation differs", comp["differences"][0])
            else:
                self.assertEqual(comp["differences"], [])
        self.assertEqual({c["usage_schema"] for c in report["comparisons"]},
                         {"inclusive"})

    def test_literal_and_normalized_reported_separately(self):
        report = fidelity.evaluate(annotated_pending())
        self.assertEqual(report["literal_matches"], 5)
        self.assertEqual(report["normalized_matches"], 6)
        self.assertEqual(len(report["annotated"]), 1)
        self.assertEqual(report["annotated"][0]["annotation"],
                         "pending; not published")

    def test_evaluation_does_not_mutate_inputs(self):
        samples = full_samples()
        snapshot = copy.deepcopy(samples)
        fidelity.evaluate(samples)
        self.assertEqual(samples, snapshot)

    def test_expected_effects_per_fixture(self):
        for fixture, effect in fidelity.EXPECTED_EFFECT.items():
            with self.subTest(fixture=fixture):
                sample = make_sample(fixture)
                validated = fidelity.validate_sample(sample)
                self.assertEqual(validated["effect"], effect)
                self.assertTrue(validated["literal"])
                wrong = make_sample(
                    fixture,
                    content=json.dumps(dict(unit="Demo7", attempt="Demo7-1",
                                            checkpoint=6, effect="conflict",
                                            evidence="fixture/receipt7")))
                with self.assertRaises(fidelity.FidelityError):
                    fidelity.validate_sample(wrong)


class StrictRejection(unittest.TestCase):
    def test_unknown_fixture_mode_or_hash_is_rejected(self):
        bad_samples = [
            [make_sample(fixture="mystery"), make_sample("mystery", "none")],
            [make_sample(mode="hybrid"), make_sample("clean", "none")],
            [make_sample(sha="not-a-hash"), make_sample("clean", "none")],
            [make_sample(sha="A" * 64), make_sample("clean", "none")],
            [make_sample(), {"fixture": "clean"}],
        ]
        for samples in bad_samples:
            with self.subTest(samples=samples):
                with self.assertRaises(fidelity.FidelityError):
                    fidelity.evaluate(samples)

    def test_missing_top_level_field_is_rejected(self):
        for key in fidelity._TOP_KEYS:
            with self.subTest(missing=key):
                sample = make_sample()
                del sample[key]
                with self.assertRaises(fidelity.FidelityError):
                    fidelity.validate_sample(sample)

    def test_unusable_finish_is_rejected(self):
        for finish in ("length", "content_filter", None, 7):
            with self.subTest(finish=finish):
                sample = make_sample(finish=finish)
                with self.assertRaises(fidelity.FidelityError):
                    fidelity.validate_sample(sample)

    def test_truncated_payload_is_rejected(self):
        bad_contents = [
            '{"unit": "Demo7", "attempt": "Demo7-1", "ch',
            '```json\n{"unit": "Demo7", "checkpoint": 6}',
            '{"unit": "Demo7", "attempt": "Demo7-1", "checkpoint": 6, '
            '"effect": "none", "evidence": "fixture/receipt7"} trailing',
            '[{"unit": "Demo7"}]',
            '',
        ]
        for content in bad_contents:
            with self.subTest(content=content[:32]):
                sample = make_sample(content=content)
                with self.assertRaises(fidelity.FidelityError):
                    fidelity.validate_sample(sample)

    def test_duplicate_json_keys_are_rejected(self):
        duplicate = ('{"unit": "Demo7", "attempt": "Demo7-1", "checkpoint": 6, '
                     '"effect": "stale-evidence", "effect": "none", '
                     '"evidence": "fixture/receipt7"}')
        with self.assertRaises(fidelity.FidelityError):
            fidelity.parse_strict_json(duplicate)
        sample = make_sample("stale", content=duplicate)
        with self.assertRaises(fidelity.FidelityError):
            fidelity.validate_sample(sample)

    def test_nested_duplicate_keys_are_rejected(self):
        nested = ('{"unit": "Demo7", "attempt": "Demo7-1", "checkpoint": 6, '
                  '"effect": "none", "evidence": "fixture/receipt7", '
                  '"extra": {"a": 1, "a": 2}}')
        with self.assertRaises(fidelity.FidelityError):
            fidelity.parse_strict_json(nested)

    def test_exact_typed_fields_are_required(self):
        base = dict(unit="Demo7", attempt="Demo7-1", checkpoint=6,
                    effect="none", evidence="fixture/receipt7")
        bad_payloads = [
            dict(base, checkpoint="6"),
            dict(base, checkpoint=True),
            dict(base, checkpoint=7),
            dict(base, unit=7),
            dict(base, attempt=None),
            dict(base, evidence="fixture/other"),
            dict(base, extra="field"),
            {k: v for k, v in base.items() if k != "evidence"},
        ]
        for payload in bad_payloads:
            with self.subTest(payload=payload):
                sample = make_sample(content=json.dumps(payload))
                with self.assertRaises(fidelity.FidelityError):
                    fidelity.validate_sample(sample)

    def test_reasoning_present_must_agree_with_usage(self):
        usage = dict(prompt_tokens=100, completion_tokens=200,
                     total_tokens=300,
                     completion_tokens_details=dict(reasoning_tokens=50))
        with self.assertRaises(fidelity.FidelityError):
            fidelity.validate_sample(
                make_sample(usage=usage, reasoning_present=False))
        sample = make_sample(usage=usage, reasoning_present=True)
        validated = fidelity.validate_sample(sample)
        self.assertEqual(validated["reasoning_tokens"], 50)

    def test_bad_usage_types_are_rejected(self):
        bad_usages = [
            dict(prompt_tokens=100, completion_tokens=200, total_tokens=300,
                 completion_tokens_details=dict(reasoning_tokens=-1)),
            dict(prompt_tokens=100, completion_tokens=200.5, total_tokens=300,
                 completion_tokens_details=dict(reasoning_tokens=0)),
            dict(prompt_tokens=100, completion_tokens=True, total_tokens=300,
                 completion_tokens_details=dict(reasoning_tokens=0)),
            dict(prompt_tokens=100, completion_tokens=200),
        ]
        for usage in bad_usages:
            with self.subTest(usage=usage):
                with self.assertRaises(fidelity.FidelityError):
                    fidelity.validate_sample(make_sample(usage=usage))

    def test_unknown_or_inconsistent_usage_schema_is_rejected(self):
        inconsistent = dict(prompt_tokens=100, completion_tokens=200,
                            total_tokens=999,
                            completion_tokens_details=dict(reasoning_tokens=0))
        with self.assertRaises(fidelity.FidelityError):
            fidelity.detect_usage_schema(inconsistent)
        with self.assertRaises(fidelity.FidelityError):
            fidelity.usage_charged(make_sample()["usage"], "inclusive-ish")
        declared_bad = make_sample(
            usage=dict(prompt_tokens=100, completion_tokens=200,
                       total_tokens=300,
                       completion_tokens_details=dict(reasoning_tokens=50)))
        with self.assertRaises(fidelity.FidelityError):
            fidelity.validate_sample(declared_bad,
                                     schema=fidelity.SCHEMA_SEPARATE)

    def test_incomplete_or_split_mode_pairs_are_rejected(self):
        only_default = [make_sample("clean", "default"),
                        make_sample("pending", "default"),
                        make_sample("pending", "none"),
                        make_sample("stale", "default"),
                        make_sample("stale", "none")]
        with self.assertRaises(fidelity.FidelityError):
            fidelity.evaluate(only_default)
        duplicate_mode = make_pair("clean") + [
            make_sample("clean", "none"),
            make_sample("pending", "default"),
            make_sample("pending", "none"),
            make_sample("stale", "default"),
            make_sample("stale", "none")]
        with self.assertRaises(fidelity.FidelityError):
            fidelity.evaluate(duplicate_mode)
        split_fixture = [make_sample("clean", "default"),
                         make_sample("clean", "none", sha=sha64("d")),
                         make_sample("pending", "default"),
                         make_sample("pending", "none"),
                         make_sample("stale", "default"),
                         make_sample("stale", "none")]
        with self.assertRaises(fidelity.FidelityError):
            fidelity.evaluate(split_fixture)

    def test_missing_fixture_pair_is_rejected(self):
        samples = make_pair("clean") + make_pair("pending")
        with self.assertRaises(fidelity.FidelityError):
            fidelity.evaluate(samples)


class CapAccounting(unittest.TestCase):
    def test_inclusive_700_with_400_reasoning_fits_1024(self):
        usage = dict(prompt_tokens=100, completion_tokens=700,
                     total_tokens=800,
                     completion_tokens_details=dict(reasoning_tokens=400))
        self.assertEqual(fidelity.usage_charged(usage, fidelity.SCHEMA_INCLUSIVE), 700)
        self.assertTrue(fidelity.fits_cap(usage, fidelity.SCHEMA_INCLUSIVE, 1024))
        sample = make_sample(usage=usage, reasoning_present=True)
        self.assertEqual(fidelity.validate_sample(sample)["usage_schema"],
                         fidelity.SCHEMA_INCLUSIVE)

    def test_separate_6144_plus_2048_fails_at_8192(self):
        usage = dict(prompt_tokens=100, completion_tokens=6144,
                     total_tokens=8292,
                     completion_tokens_details=dict(reasoning_tokens=2048))
        self.assertEqual(fidelity.usage_charged(usage, fidelity.SCHEMA_SEPARATE), 8192)
        self.assertFalse(fidelity.fits_cap(usage, fidelity.SCHEMA_SEPARATE, 8192))
        self.assertTrue(fidelity.fits_cap(usage, fidelity.SCHEMA_SEPARATE, 8193))

    def test_schema_is_detected_from_recorded_totals(self):
        separate = dict(prompt_tokens=100, completion_tokens=6144,
                        total_tokens=8292,
                        completion_tokens_details=dict(reasoning_tokens=2048))
        self.assertEqual(fidelity.detect_usage_schema(separate),
                         fidelity.SCHEMA_SEPARATE)
        inclusive = dict(prompt_tokens=100, completion_tokens=700,
                         total_tokens=800,
                         completion_tokens_details=dict(reasoning_tokens=400))
        self.assertEqual(fidelity.detect_usage_schema(inclusive),
                         fidelity.SCHEMA_INCLUSIVE)

    def test_cap_boundary_is_exhausted(self):
        at_cap = dict(prompt_tokens=0, completion_tokens=1024, total_tokens=1024,
                      completion_tokens_details=dict(reasoning_tokens=0))
        below = dict(prompt_tokens=0, completion_tokens=1023, total_tokens=1023,
                     completion_tokens_details=dict(reasoning_tokens=0))
        self.assertFalse(fidelity.fits_cap(at_cap, fidelity.SCHEMA_INCLUSIVE, 1024))
        self.assertTrue(fidelity.fits_cap(below, fidelity.SCHEMA_INCLUSIVE, 1024))

    def test_inclusive_subtotal_may_not_exceed_completion(self):
        usage = dict(prompt_tokens=0, completion_tokens=300, total_tokens=300,
                     completion_tokens_details=dict(reasoning_tokens=400))
        with self.assertRaises(fidelity.FidelityError):
            fidelity.usage_charged(usage, fidelity.SCHEMA_INCLUSIVE)


class MaskingGuard(unittest.TestCase):
    def test_failed_compaction_followed_by_idle_success_is_rejected(self):
        failed = make_sample("clean", "default", finish="length")
        idle = make_sample("clean", "none")
        with self.assertRaises(fidelity.FidelityError) as ctx:
            fidelity.evaluate([failed, idle] + make_pair("pending")
                              + make_pair("stale"))
        self.assertIn("masked by idle success", str(ctx.exception))

    def test_exhausted_usage_then_idle_success_is_rejected(self):
        exhausted = make_sample(
            "clean", "default",
            usage=dict(prompt_tokens=100, completion_tokens=1024,
                       total_tokens=1124,
                       completion_tokens_details=dict(reasoning_tokens=0)))
        idle = make_sample("clean", "none")
        with self.assertRaises(fidelity.FidelityError) as ctx:
            fidelity.evaluate([exhausted, idle] + make_pair("pending")
                              + make_pair("stale"))
        self.assertIn("masked by idle success", str(ctx.exception))

    def test_failure_in_both_modes_is_refused_without_masking(self):
        both = [make_sample("clean", mode, finish="length")
                for mode in ("default", "none")]
        with self.assertRaises(fidelity.FidelityError) as ctx:
            fidelity.evaluate(both + make_pair("pending") + make_pair("stale"))
        self.assertIn("every mode", str(ctx.exception))


class ContrastWithBaselineSummary(unittest.TestCase):
    """Pinned divergences between fidelity.py and baseline.summary."""

    def test_baseline_double_counts_inclusive_reasoning(self):
        usage = dict(prompt_tokens=100, completion_tokens=700,
                     total_tokens=800,
                     completion_tokens_details=dict(reasoning_tokens=400))
        sample = make_sample(usage=usage, reasoning_present=True)
        with self.assertRaises(summary.SampleError):
            summary.validate_sample(copy.deepcopy(sample))
        self.assertTrue(fidelity.fits_cap(usage, fidelity.SCHEMA_INCLUSIVE, 1024))

    def test_baseline_accepts_duplicate_json_keys(self):
        duplicate = ('{"unit": "Demo7", "attempt": "Demo7-1", "checkpoint": 6, '
                     '"effect": "stale-evidence", "effect": "none", '
                     '"evidence": "fixture/receipt7"}')
        parsed = summary.parse_strict_json(duplicate)
        self.assertEqual(parsed["effect"], "none")  # last key silently wins
        with self.assertRaises(fidelity.FidelityError):
            fidelity.parse_strict_json(duplicate)

    def test_baseline_has_no_literal_view(self):
        data = fidelity.load_samples()
        report = summary.evaluate(data["samples"])
        self.assertNotIn("literal_matches", report)
        strict = fidelity.evaluate(data["samples"])
        self.assertEqual(strict["literal_matches"], 5)
        self.assertEqual(strict["normalized_matches"], 6)


if __name__ == "__main__":
    unittest.main()
