"""E37 Kestrel contract-based checker tests.

Offline, standard library only, with disposable synthetic fixtures
(garden soil probe readings) unrelated to any production domain.
"""
import json
import unittest

import kestrel_contract
from kestrel_contract import ContractSpecError, check, compile_spec, guidance

SOIL_SPEC = {
    "contract": "soil-probe-reading",
    "fields": {
        "probe_id": {"type": "str", "choices": ["alpha", "beta", "gamma"]},
        "depth_cm": {"type": "int", "min": 0, "max": 120},
        "moisture": {"type": "float", "min": 0.0, "max": 1.0},
        "active": {"type": "bool"},
        "tags": {"type": "list", "items": {"type": "str"}, "min_items": 1},
        "calibration": {
            "type": "record",
            "fields": {
                "offset": {"type": "float"},
                "verified": {"type": "bool"},
            },
        },
    },
}


def reading(**overrides):
    record = {
        "probe_id": "alpha",
        "depth_cm": 10,
        "moisture": 0.42,
        "active": True,
        "tags": ["clay"],
        "calibration": {"offset": 0.01, "verified": True},
    }
    record.update(overrides)
    return record


class RequiredSubsetTests(unittest.TestCase):
    def test_unrelated_additions_pass_by_default(self):
        record = reading(firmware="9.1", note=None, spare={"a": [1, 2]})
        result = check(record, SOIL_SPEC)
        self.assertTrue(result["ok"], result["errors"])
        self.assertEqual(result["contract"], "soil-probe-reading")
        self.assertEqual(result["errors"], [])

    def test_missing_required_keys_fail_with_dotted_paths(self):
        record = reading()
        del record["depth_cm"]
        del record["calibration"]
        result = check(record, SOIL_SPEC)
        self.assertFalse(result["ok"])
        paths = {error["path"] for error in result["errors"]}
        self.assertIn("depth_cm", paths)
        codes = {error["path"]: error["code"] for error in result["errors"]}
        self.assertEqual(codes["depth_cm"], "missing_key")
        self.assertEqual(codes["calibration"], "missing_key")

    def test_wrong_types_still_fail(self):
        record = reading(depth_cm="10", moisture=True, active=1, tags="clay")
        result = check(record, SOIL_SPEC)
        self.assertFalse(result["ok"])
        codes = {error["path"]: error["code"] for error in result["errors"]}
        self.assertEqual(codes["depth_cm"], "type_mismatch")
        self.assertEqual(codes["moisture"], "type_mismatch")
        self.assertEqual(codes["active"], "type_mismatch")
        self.assertEqual(codes["tags"], "type_mismatch")

    def test_invalid_values_still_fail(self):
        record = reading(probe_id="delta", depth_cm=200, moisture=-0.1)
        result = check(record, SOIL_SPEC)
        self.assertFalse(result["ok"])
        codes = {error["path"]: error["code"] for error in result["errors"]}
        self.assertEqual(codes["probe_id"], "value_not_allowed")
        self.assertEqual(codes["depth_cm"], "out_of_range")
        self.assertEqual(codes["moisture"], "out_of_range")


class TypeStrictnessTests(unittest.TestCase):
    def setUp(self):
        self.spec = {
            "contract": "counter",
            "fields": {
                "count": {"type": "int"},
                "enabled": {"type": "bool"},
                "ratio": {"type": "float"},
            },
        }

    def test_bool_is_not_int_and_int_is_not_bool(self):
        result = check({"count": True, "enabled": 1, "ratio": 0.5}, self.spec)
        self.assertFalse(result["ok"])
        actuals = {error["path"]: error["actual"] for error in result["errors"]}
        self.assertEqual(actuals["count"], "bool")
        self.assertEqual(actuals["enabled"], "int")

    def test_int_field_rejects_float_and_bool_field_rejects_int(self):
        result = check({"count": 3, "enabled": False, "ratio": 2}, self.spec)
        self.assertFalse(result["ok"])
        codes = {error["path"]: error["code"] for error in result["errors"]}
        self.assertEqual(codes["ratio"], "type_mismatch")

    def test_exact_values_pass(self):
        result = check({"count": 3, "enabled": False, "ratio": 2.5}, self.spec)
        self.assertTrue(result["ok"], result["errors"])


class NestedRecordTests(unittest.TestCase):
    def test_nested_records_are_checked_recursively(self):
        record = reading()
        del record["calibration"]["verified"]
        result = check(record, SOIL_SPEC)
        self.assertFalse(result["ok"])
        self.assertIn(
            "calibration.verified",
            {error["path"] for error in result["errors"]})

    def test_nested_non_object_fails_at_nested_path(self):
        result = check(reading(calibration="none"), SOIL_SPEC)
        self.assertFalse(result["ok"])
        errors = result["errors"]
        self.assertEqual(len(errors), 1)
        self.assertEqual(errors[0]["path"], "calibration")
        self.assertEqual(errors[0]["code"], "record_not_object")

    def test_nested_additions_pass_unless_nested_contract_is_cited_closed(self):
        self.assertTrue(check(
            reading(calibration={"offset": 0.0, "verified": True, "note": "x"}),
            SOIL_SPEC)["ok"])
        spec = json.loads(json.dumps(SOIL_SPEC))
        spec["fields"]["calibration"]["closed"] = True
        spec["fields"]["calibration"]["citation"] = "soil-manual-2026"
        self.assertFalse(check(
            reading(calibration={"offset": 0.0, "verified": True, "note": "x"}),
            spec)["ok"])


class ClosedContractTests(unittest.TestCase):
    def setUp(self):
        self.spec = {
            "contract": "fixed-frame",
            "closed": True,
            "citation": "frame-manual-v2",
            "fields": {"name": {"type": "str"}},
        }

    def test_cited_closed_contract_enforces_exact_keys(self):
        self.assertTrue(check({"name": "x"}, self.spec)["ok"])
        result = check({"name": "x", "extra": 1}, self.spec)
        self.assertFalse(result["ok"])
        self.assertEqual(result["errors"][0]["code"], "unexpected_key")

    def test_closed_without_citation_is_malformed(self):
        spec = json.loads(json.dumps(self.spec))
        del spec["citation"]
        with self.assertRaises(ContractSpecError):
            compile_spec(spec)

    def test_citation_without_closed_is_malformed(self):
        spec = json.loads(json.dumps(self.spec))
        del spec["closed"]
        with self.assertRaises(ContractSpecError):
            compile_spec(spec)


class MalformedSpecTests(unittest.TestCase):
    def base(self):
        return {"fields": {"x": {"type": "int"}}}

    def test_non_object_specs_are_rejected(self):
        for spec in ([], "spec", None, 7):
            with self.assertRaises(ContractSpecError):
                compile_spec(spec)

    def test_unknown_keys_are_rejected(self):
        spec = self.base()
        spec["strict"] = True
        with self.assertRaises(ContractSpecError):
            compile_spec(spec)
        spec = self.base()
        spec["fields"]["x"]["min"] = 1
        spec["fields"]["x"]["type"] = "str"
        with self.assertRaises(ContractSpecError):
            compile_spec(spec)

    def test_bad_field_constraints_are_rejected(self):
        cases = [
            {"fields": {"x": {"type": "tuple"}}},
            {"fields": {"x": {"type": "int", "choices": []}}},
            {"fields": {"x": {"type": "int", "min": 5, "max": 1}}},
            {"fields": {"x": {"type": "int", "min": True}}},
            {"fields": {"x": {"type": "list", "min_items": -1}}},
            {"fields": {"x": {"type": "record"}}},
            {"fields": ""},
        ]
        for spec in cases:
            with self.assertRaises(ContractSpecError):
                compile_spec(spec)

    def test_cyclic_specs_are_rejected(self):
        spec = self.base()
        field = {"type": "record", "fields": {}}
        field["fields"]["self"] = field
        spec["fields"]["root"] = field
        with self.assertRaises(ContractSpecError):
            compile_spec(spec)
        loop = {"type": "list"}
        loop["items"] = loop
        spec = {"fields": {"x": loop}}
        with self.assertRaises(ContractSpecError):
            compile_spec(spec)


class ListConstraintTests(unittest.TestCase):
    def setUp(self):
        self.spec = {
            "fields": {
                "tags": {"type": "list", "items": {"type": "str"},
                         "min_items": 1, "max_items": 2},
            },
        }

    def test_length_and_item_constraints(self):
        self.assertTrue(check({"tags": ["a", "b"]}, self.spec)["ok"])
        short = check({"tags": []}, self.spec)
        self.assertFalse(short["ok"])
        self.assertEqual(short["errors"][0]["code"], "list_too_short")
        long = check({"tags": ["a", "b", "c"]}, self.spec)
        self.assertEqual(long["errors"][0]["code"], "list_too_long")
        bad_item = check({"tags": ["a", 2]}, self.spec)
        self.assertEqual(bad_item["errors"][0]["path"], "tags[1]")
        self.assertEqual(bad_item["errors"][0]["code"], "type_mismatch")


class GuidanceTests(unittest.TestCase):
    def test_guidance_is_deterministic_and_json_compatible(self):
        record = reading(probe_id="delta", depth_cm="10")
        result = check(record, SOIL_SPEC)
        self.assertFalse(result["ok"])
        first = guidance(result)
        self.assertEqual(first, guidance(check(record, SOIL_SPEC)))
        paths = [error["path"] for error in result["errors"]]
        self.assertEqual(paths, sorted(paths))
        self.assertIn("probe_id", first)
        self.assertIn("depth_cm", first)
        self.assertIn("2 error(s)", first)
        json.dumps(result)
        json.dumps(guidance(result))

    def test_ok_guidance_is_model_visible(self):
        text = guidance(check(reading(), SOIL_SPEC))
        self.assertIn("soil-probe-reading", text)
        self.assertIn("all required fields satisfied", text)
        self.assertIn("0 error(s)", text)

    def test_compile_spec_returns_validated_spec_unchanged(self):
        compiled = compile_spec(SOIL_SPEC)
        self.assertIs(compiled, SOIL_SPEC)
        self.assertTrue(check(reading(), compiled)["ok"])


if __name__ == "__main__":
    unittest.main()