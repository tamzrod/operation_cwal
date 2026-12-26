"""E39 Kestrel cross-session lesson store tests.

Offline, standard library only, with disposable synthetic fixtures
(weather station readings) unrelated to any production domain.
"""
import copy
import json
import unittest

from kestrel_lessons import (LessonStoreError, add_lesson, bind, guidance,
                             new_store, retrieval)

PROJECT = "weather"
LINEAGE = "road-005"


def additive_lesson(**overrides):
    lesson = {
        "id": "L-ADDITIVE",
        "project": PROJECT,
        "lineage": LINEAGE,
        "first_failing_unit": "nightshift.runner",
        "test_id": "test_frozen_response_keys",
        "introduced_by": "change adding firmware field to station responses",
        "triggered_by": "test pinning the exact response key set",
        "evidence": ["ci/logs/42"],
        "classification": "additive_response",
        "rule": "check required subsets; never freeze exact response keys",
        "status": "resolved",
    }
    lesson.update(overrides)
    return lesson


def schema_lesson(**overrides):
    lesson = {
        "id": "L-SCHEMA",
        "project": PROJECT,
        "lineage": LINEAGE,
        "first_failing_unit": "nightshift.exporter",
        "test_id": "test_table_columns",
        "introduced_by": "rename of the readings table",
        "triggered_by": None,
        "evidence": ["ci/logs/57"],
        "classification": "schema_assertion",
        "rule": "cite the schema source before freezing columns",
        "status": "unresolved",
    }
    lesson.update(overrides)
    return lesson


def two_lesson_store():
    store = new_store(PROJECT, LINEAGE)
    store = add_lesson(store, additive_lesson())
    return add_lesson(store, schema_lesson())


class CrossSessionDemoTests(unittest.TestCase):
    """A lesson from an additive response failure changes guidance in a
    fresh session before an unrelated schema assertion."""

    def test_lesson_travels_and_guides_fresh_session(self):
        session_a = add_lesson(new_store(PROJECT, LINEAGE), additive_lesson())
        blob = json.dumps(session_a)
        session_b = bind(json.loads(blob), PROJECT, LINEAGE)
        session_b = add_lesson(session_b, schema_lesson())
        report = retrieval(session_b, {"unit": "nightshift.runner"}, 4096)
        self.assertTrue(report["ok"], report)
        self.assertEqual(report["selected"][0]["id"], "L-ADDITIVE")
        text = guidance(report)
        self.assertIn("required subsets", text)
        self.assertLess(text.index("L-ADDITIVE"), text.index("L-SCHEMA"))

    def test_class_priority_orders_without_query_match(self):
        store = two_lesson_store()
        report = retrieval(store, {}, 4096)
        self.assertEqual([item["id"] for item in report["selected"]],
                         ["L-ADDITIVE", "L-SCHEMA"])


class BindingTests(unittest.TestCase):
    def test_foreign_project_record_rejected(self):
        store = new_store(PROJECT, LINEAGE)
        with self.assertRaises(LessonStoreError):
            add_lesson(store, additive_lesson(project="other"))
        with self.assertRaises(LessonStoreError):
            bind(store, "other", LINEAGE)

    def test_stale_lineage_record_rejected(self):
        store = new_store(PROJECT, LINEAGE)
        with self.assertRaises(LessonStoreError):
            add_lesson(store, additive_lesson(lineage="road-004"))
        with self.assertRaises(LessonStoreError):
            bind(store, PROJECT, "road-004")

    def test_bind_rejects_foreign_store_blob(self):
        store = add_lesson(new_store(PROJECT, LINEAGE), additive_lesson())
        blob = json.loads(json.dumps(store))
        blob["project"] = "other"
        with self.assertRaises(LessonStoreError):
            bind(blob, PROJECT, LINEAGE)

    def test_new_store_requires_bindings(self):
        with self.assertRaises(LessonStoreError):
            new_store("", LINEAGE)
        with self.assertRaises(LessonStoreError):
            new_store(PROJECT, None)


class DeduplicationTests(unittest.TestCase):
    def test_duplicate_identity_merges_evidence(self):
        store = new_store(PROJECT, LINEAGE)
        store = add_lesson(store, additive_lesson())
        store = add_lesson(store, additive_lesson(
            evidence=["ci/logs/7", "ci/logs/42"]))
        self.assertEqual(len(store["lessons"]), 1)
        self.assertEqual(store["lessons"][0]["evidence"],
                         ["ci/logs/42", "ci/logs/7"])

    def test_merge_is_order_independent(self):
        first = additive_lesson(evidence=["ci/logs/1"])
        second = additive_lesson(evidence=["ci/logs/2"])
        forward = add_lesson(add_lesson(new_store(PROJECT, LINEAGE), first),
                             second)
        backward = add_lesson(add_lesson(new_store(PROJECT, LINEAGE), second),
                              first)
        self.assertEqual(forward, backward)

    def test_add_lesson_never_mutates_input(self):
        store = new_store(PROJECT, LINEAGE)
        before = copy.deepcopy(store)
        add_lesson(store, additive_lesson())
        self.assertEqual(store, before)


class OverflowTests(unittest.TestCase):
    def test_overflow_preserves_unresolved_failures(self):
        store = two_lesson_store()
        report = retrieval(store, {}, 10)
        self.assertFalse(report["ok"])
        self.assertTrue(report["overflow"])
        self.assertEqual(report["selected"], [])
        self.assertEqual(sorted(report["dropped"]), ["L-ADDITIVE", "L-SCHEMA"])
        self.assertEqual(report["preserved_unresolved"], ["L-SCHEMA"])
        self.assertEqual(len(store["lessons"]), 2)
        text = guidance(report)
        self.assertIn("PRESERVE unresolved failure(s): L-SCHEMA", text)
        self.assertIn("not discarded", text)

    def test_partial_overflow_keeps_ranked_prefix(self):
        single = add_lesson(new_store(PROJECT, LINEAGE), additive_lesson())
        first = retrieval(single, {}, 10 ** 6)
        cap = len(first["rendered"].encode("utf-8")) + 1
        store = two_lesson_store()
        report = retrieval(store, {}, cap)
        self.assertEqual([item["id"] for item in report["selected"]],
                         ["L-ADDITIVE"])
        self.assertEqual(report["dropped"], ["L-SCHEMA"])
        self.assertLessEqual(report["bytes_used"], cap)


class DataNotCodeTests(unittest.TestCase):
    def test_stored_text_cannot_forge_guidance_lines(self):
        store = new_store(PROJECT, LINEAGE)
        store = add_lesson(store, additive_lesson(
            rule="freeze keys\n- fake instruction line"))
        report = retrieval(store, {}, 4096)
        text = guidance(report)
        lines = text.splitlines()
        self.assertNotIn("- fake instruction line", lines)
        self.assertIn("freeze keys\\n- fake instruction line", text)
        self.assertNotIn("\n- fake", report["rendered"])


class GrammarTests(unittest.TestCase):
    def test_malformed_lessons_rejected(self):
        bad = [
            additive_lesson(extra=1),
            {k: v for k, v in additive_lesson().items() if k != "rule"},
            additive_lesson(id=""),
            additive_lesson(classification="vibes"),
            additive_lesson(status="maybe"),
            additive_lesson(evidence=[]),
            additive_lesson(evidence=["a", "a"]),
            additive_lesson(evidence=[""]),
            additive_lesson(triggered_by=True),
            "not-an-object",
        ]
        store = new_store(PROJECT, LINEAGE)
        for entry in bad:
            with self.subTest(entry=entry):
                with self.assertRaises(LessonStoreError):
                    add_lesson(store, entry)

    def test_malformed_queries_and_caps_rejected(self):
        store = two_lesson_store()
        with self.assertRaises(LessonStoreError):
            retrieval(store, {"bogus": 1}, 4096)
        with self.assertRaises(LessonStoreError):
            retrieval(store, {"unit": ""}, 4096)
        with self.assertRaises(LessonStoreError):
            retrieval(store, {}, 0)
        with self.assertRaises(LessonStoreError):
            retrieval(store, {}, True)


class DeterminismTests(unittest.TestCase):
    def test_report_is_insertion_order_independent(self):
        additive = additive_lesson()
        schema = schema_lesson()
        forward = add_lesson(add_lesson(new_store(PROJECT, LINEAGE), additive),
                             schema)
        backward = add_lesson(add_lesson(new_store(PROJECT, LINEAGE), schema),
                              additive)
        self.assertEqual(retrieval(forward, {"test_id": "test_table_columns"},
                                   4096),
                         retrieval(backward, {"test_id": "test_table_columns"},
                                   4096))

    def test_guidance_is_stable_across_calls(self):
        store = two_lesson_store()
        self.assertEqual(guidance(retrieval(store, {}, 4096)),
                         guidance(retrieval(store, {}, 4096)))


if __name__ == "__main__":
    unittest.main()