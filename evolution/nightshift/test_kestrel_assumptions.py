"""E38 Kestrel pre-publication assumption review tests.

Offline, standard library only, with disposable synthetic fixtures
(weather station readings) unrelated to any production domain.
"""
import copy
import json
import unittest

from kestrel_assumptions import (AssumptionReviewError, compile_requirements,
                                 guidance, review)

WEATHER_SPEC = {
    "contract": "station-reading",
    "fields": {
        "station_id": {"type": "str", "choices": ["north", "south"]},
        "temp_c": {"type": "float", "min": -90.0, "max": 60.0},
        "observed_at": {"type": "str"},
    },
}

READING = {"station_id": "north", "temp_c": 12.5, "observed_at": "06:00"}

SKY_SPEC = {
    "contract": "sky-code",
    "fields": {
        "code": {"type": "str", "choices": ["clear", "cloudy", "rain"]},
        "label": {"type": "str"},
    },
    "closed": True,
    "citation": "weather-api.md#codes",
}

SKY_RECORD = {"code": "clear", "label": "Clear"}


def requirements():
    return [
        {"id": "REQ-READING", "source": "weather-api.md#reading",
         "fields": ["station_id", "temp_c", "observed_at"],
         "tables": ["stations", "readings"],
         "columns": ["station_id", "temp_c"],
         "spec": WEATHER_SPEC},
        {"id": "REQ-SKY", "source": "weather-api.md#codes", "closed": True,
         "fields": ["clear", "cloudy", "rain"], "spec": SKY_SPEC},
        {"id": "REQ-COLUMN-ORDER", "source": "weather-api.md#column-order",
         "order": True,
         "columns": ["station_id", "temp_c", "observed_at"]},
    ]


def subset_check(requirement="REQ-READING", record=None, check_id="t_subset"):
    check = {"id": check_id, "assertion": "subset", "requirement": requirement}
    if record is not None:
        check["record"] = record
    return check


class SchemaAdditionTests(unittest.TestCase):
    def test_compatible_additions_pass(self):
        record = dict(READING, firmware="9.1", note=None, spare={"a": [1]})
        report = review(requirements(), [subset_check(record=record)])
        self.assertTrue(report["ok"], report)
        entry = report["checks"][0]
        self.assertEqual(entry["verdict"], "supported")
        self.assertTrue(entry["details"]["check"]["ok"])

    def test_subset_without_record_stays_supported(self):
        report = review(requirements(), [subset_check()])
        entry = report["checks"][0]
        self.assertEqual(entry["verdict"], "supported")
        self.assertIsNone(entry["details"]["record"])
        self.assertTrue(report["ok"])


class RequiredDataTests(unittest.TestCase):
    def test_loss_of_required_data_fails(self):
        record = dict(READING)
        del record["temp_c"]
        report = review(requirements(), [subset_check(record=record)])
        entry = report["checks"][0]
        self.assertEqual(entry["verdict"], "failing")
        self.assertFalse(report["ok"])
        errors = entry["details"]["check"]["errors"]
        self.assertEqual([(e["path"], e["code"]) for e in errors],
                         [("temp_c", "missing_key")])
        self.assertIn("temp_c", entry["details"]["guidance"])

    def test_corruption_of_required_data_fails(self):
        record = dict(READING, temp_c="warm", station_id="zulu")
        report = review(requirements(), [subset_check(record=record)])
        entry = report["checks"][0]
        self.assertEqual(entry["verdict"], "failing")
        codes = {e["path"]: e["code"]
                 for e in entry["details"]["check"]["errors"]}
        self.assertEqual(codes["temp_c"], "type_mismatch")
        self.assertEqual(codes["station_id"], "value_not_allowed")


class ClosedSetTests(unittest.TestCase):
    def test_closed_set_still_rejects_unexpected_keys(self):
        record = dict(SKY_RECORD, extra=1)
        report = review(requirements(),
                        [subset_check(requirement="REQ-SKY", record=record)])
        entry = report["checks"][0]
        self.assertEqual(entry["verdict"], "failing")
        errors = entry["details"]["check"]["errors"]
        self.assertEqual([(e["path"], e["code"]) for e in errors],
                         [("extra", "unexpected_key")])

    def test_exact_freeze_matching_cited_closed_set_supported(self):
        check = {"id": "t_sky_freeze", "assertion": "exact_fields",
                 "requirement": "REQ-SKY",
                 "values": ["clear", "cloudy", "rain"]}
        report = review(requirements(), [check])
        entry = report["checks"][0]
        self.assertEqual(entry["verdict"], "supported")
        self.assertEqual(entry["details"]["source"], "weather-api.md#codes")
        self.assertTrue(report["ok"])


class UnsupportedFreezeTests(unittest.TestCase):
    def test_non_closed_table_freeze_flagged(self):
        check = {"id": "t_tables", "assertion": "exact_tables",
                 "requirement": "REQ-READING",
                 "values": ["stations", "readings", "runs", "attempts",
                            "evidence"]}
        report = review(requirements(), [check])
        self.assertFalse(report["ok"])
        entry = report["checks"][0]
        self.assertEqual(entry["verdict"], "flagged")
        self.assertIn("not an explicit closed set", entry["reason"])
        self.assertEqual(entry["details"]["declared"],
                         ["readings", "stations"])
        self.assertEqual(entry["details"]["source"], "weather-api.md#reading")

    def test_frozen_entries_beyond_cited_set_flagged(self):
        check = {"id": "t_sky_extra", "assertion": "exact_fields",
                 "requirement": "REQ-SKY",
                 "values": ["clear", "cloudy", "rain", "fog"]}
        report = review(requirements(), [check])
        entry = report["checks"][0]
        self.assertEqual(entry["verdict"], "flagged")
        self.assertEqual(entry["details"]["unsupported"], ["fog"])
        self.assertEqual(entry["details"]["missing"], [])
        self.assertIn("beyond the citation", entry["reason"])
        self.assertIn("restrict the assertion to the cited entries",
                      entry["action"])

    def test_freeze_without_requirement_flagged(self):
        check = {"id": "t_columns", "assertion": "exact_columns",
                 "requirement": None, "values": ["station_id", "temp_c"]}
        report = review(requirements(), [check])
        entry = report["checks"][0]
        self.assertEqual(entry["verdict"], "flagged")
        self.assertIn("cites no explicit requirement", entry["reason"])
        self.assertTrue(entry["action"])

    def test_weakened_closed_set_flagged(self):
        check = {"id": "t_sky_weakened", "assertion": "exact_fields",
                 "requirement": "REQ-SKY", "values": ["clear", "cloudy"]}
        report = review(requirements(), [check])
        entry = report["checks"][0]
        self.assertEqual(entry["verdict"], "flagged")
        self.assertEqual(entry["details"]["missing"], ["rain"])
        self.assertIn("do not weaken", entry["action"])


class OrderTests(unittest.TestCase):
    def order_check(self, values, requirement="REQ-COLUMN-ORDER",
                    check_id="t_order"):
        return {"id": check_id, "assertion": "order",
                "requirement": requirement, "dimension": "columns",
                "values": values}

    def test_pinned_order_supported(self):
        report = review(requirements(),
                        [self.order_check(["station_id", "temp_c",
                                           "observed_at"])])
        entry = report["checks"][0]
        self.assertEqual(entry["verdict"], "supported")
        self.assertTrue(report["ok"])

    def test_reordered_sequence_flagged(self):
        report = review(requirements(),
                        [self.order_check(["temp_c", "station_id",
                                           "observed_at"])])
        entry = report["checks"][0]
        self.assertEqual(entry["verdict"], "flagged")
        self.assertEqual(entry["details"]["unsupported"], [])
        self.assertEqual(entry["details"]["missing"], [])
        self.assertIn("does not match the pinned", entry["reason"])

    def test_order_without_pin_flagged(self):
        report = review(requirements(),
                        [self.order_check(["station_id", "temp_c",
                                           "observed_at"],
                                          requirement="REQ-READING")])
        entry = report["checks"][0]
        self.assertEqual(entry["verdict"], "flagged")
        self.assertIn("does not pin", entry["reason"])


class ReportTests(unittest.TestCase):
    def mixed(self):
        return requirements(), [
            subset_check(record=dict(READING, firmware="9.1"),
                         check_id="b_subset"),
            {"id": "a_tables", "assertion": "exact_tables",
             "requirement": "REQ-READING",
             "values": ["stations", "readings", "runs"]},
            {"id": "c_sky", "assertion": "exact_fields",
             "requirement": "REQ-SKY",
             "values": ["clear", "cloudy", "rain"]},
        ]

    def test_every_check_reported_and_inputs_untouched(self):
        reqs, checks = self.mixed()
        before = copy.deepcopy((reqs, checks))
        report = review(reqs, checks)
        self.assertEqual([c["id"] for c in report["checks"]],
                         ["a_tables", "b_subset", "c_sky"])
        self.assertEqual(report["summary"],
                         {"total": 3, "supported": 2, "flagged": 1,
                          "failing": 0})
        self.assertEqual((reqs, checks), before)

    def test_report_and_guidance_are_deterministic(self):
        reqs, checks = self.mixed()
        first = review(reqs, checks)
        second = review(copy.deepcopy(reqs), copy.deepcopy(checks))
        self.assertEqual(json.dumps(first, sort_keys=True),
                         json.dumps(second, sort_keys=True))
        self.assertEqual(guidance(first), guidance(second))
        self.assertIn("a_tables", guidance(first))
        self.assertIn("action:", guidance(first))
        self.assertIn("2 supported, 1 flagged, 0 failing, 3 total",
                      guidance(first))


class MalformedTests(unittest.TestCase):
    def rejects(self, reqs, checks):
        with self.assertRaises(AssumptionReviewError):
            review(reqs, checks)

    def test_compile_requirements_keyed_and_validated(self):
        compiled = compile_requirements(requirements())
        self.assertEqual(sorted(compiled),
                         ["REQ-COLUMN-ORDER", "REQ-READING", "REQ-SKY"])
        self.assertTrue(compiled["REQ-SKY"]["closed"])
        with self.assertRaises(AssumptionReviewError):
            compile_requirements({"id": "x"})

    def test_malformed_requirements_rejected(self):
        def mutated(change):
            reqs = requirements()
            change(reqs)
            return reqs
        self.rejects(mutated(lambda r: r[0].update(typo=True)),
                     [subset_check()])
        self.rejects(mutated(lambda r: r.append(dict(r[0]))),
                     [subset_check()])
        self.rejects(mutated(lambda r: r[0].update(source="")),
                     [subset_check()])
        self.rejects(mutated(lambda r: r[0].update(tables=["a", "a"])),
                     [subset_check()])
        self.rejects(mutated(lambda r: r[1].update(closed="yes")),
                     [subset_check()])
        self.rejects(mutated(lambda r: r[0].update(
            spec={"fields": {"x": {"type": "blob"}}})), [subset_check()])

    def test_malformed_checks_rejected(self):
        reqs = requirements()
        self.rejects(reqs, [{"id": "x", "assertion": "exact_row",
                             "requirement": None, "values": ["a"]}])
        self.rejects(reqs, [subset_check(requirement="REQ-MISSING")])
        self.rejects(reqs, [dict(subset_check(), values=["a"])])
        self.rejects(reqs, [{"id": "x", "assertion": "exact_tables",
                             "requirement": "REQ-READING"}])
        self.rejects(reqs, [{"id": "x", "assertion": "order",
                             "requirement": "REQ-COLUMN-ORDER",
                             "values": ["a"]}])
        self.rejects(reqs, [dict(subset_check(), assertion="exact_tables",
                                 values=["a"], record=READING)])
        self.rejects(reqs, [{"id": "x", "assertion": "exact_tables",
                             "requirement": "REQ-READING", "values": []}])
        self.rejects(reqs, [subset_check(check_id="dup"),
                            subset_check(check_id="dup",
                                         requirement="REQ-SKY")])


if __name__ == "__main__":
    unittest.main()
