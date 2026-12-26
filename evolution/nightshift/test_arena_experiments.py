"""E46 matched experiment tests: synthetic manifests, disposable fixtures.

Standard library only; offline; no shell. Every fixture is built in
memory or under private temporary paths inside the tests.
"""
import json
import unittest

from arena_experiments import (CONTROL, MANIFEST_ID, SIDES,
                               ExperimentError, attach_evidence, generate,
                               manifest_digest, resume, verify)


def task(name, seed=11, **over):
    base = {"task": name, "task_digest": "d-" + name,
            "model_revision": "rev-1",
            "limits": {"seconds": 90, "calls": 5},
            "permissions": ["read"], "evaluator": "ev-1", "context": "ctx",
            "environment": "env-1", "seed": seed}
    base.update(over)
    return base


def spec(tasks, rotations=2, briefs=None):
    count = len(tasks) * (2 * rotations + 3)
    return {"tasks": tasks, "rotations": rotations,
            "workspaces": ["w%d" % i for i in range(count)],
            "policies": {"champion": "pol-champ", "kestrel": "pol-kest",
                         "control": "pol-ctrl"},
            "briefs": briefs or {t["task"]: "SECRET-BRIEF-" + t["task"]
                                 for t in tasks}}


def clean_manifest(**kw):
    s = spec([task("t1"), task("t2")], **kw)
    m = generate(s)
    return attach_evidence(m, {c["cell_id"]: ["receipt-ok"]
                               for c in m["cells"]})


class TestGenerate(unittest.TestCase):
    def test_pairs_and_balances(self):
        m = generate(spec([task("t1"), task("t2")], rotations=4))
        cells = m["cells"]
        self.assertEqual(len(cells), 2 * (2 * 4 + 3))
        firsts = {"t1": {}, "t2": {}}
        for c in cells:
            if c["track"] == "task":
                side = c["order"][0]
                firsts[c["task"]][side] = firsts[c["task"]].get(side, 0) + 1
        for name in firsts:
            self.assertEqual(firsts[name], {"champion": 4, "kestrel": 4})
        raw = [c for c in cells if c["track"] == "raw_continuous"]
        self.assertEqual({c["side"] for c in raw}, set(SIDES) | {CONTROL})
        pins = {"champion": "pol-champ", "kestrel": "pol-kest",
                "control": "pol-ctrl"}
        for c in raw:
            self.assertEqual(c["policy"], pins[c["side"]])

    def test_seeds_persisted_and_workspaces_distinct(self):
        m = generate(spec([task("t1", seed=7)]))
        self.assertEqual(m["seeds"], {"t1": 7})
        self.assertTrue(all(c["seed"] == 7 for c in m["cells"]))
        ws = [c["workspace"] for c in m["cells"]]
        self.assertEqual(len(ws), len(set(ws)))

    def test_rejects_reused_digest(self):
        with self.assertRaises(ExperimentError):
            generate(spec([task("t1"), task("t2", task_digest="d-t1")]))

    def test_rejects_missing_matched_field(self):
        bad = task("t1")
        del bad["evaluator"]
        with self.assertRaises(ExperimentError):
            generate(spec([bad]))

    def test_rejects_bad_policies(self):
        s = spec([task("t1")])
        s["policies"]["kestrel"] = "pol-champ"
        with self.assertRaises(ExperimentError):
            generate(s)
        s = spec([task("t1")])
        s["policies"].pop("control")
        with self.assertRaises(ExperimentError):
            generate(s)

    def test_rejects_bad_shape(self):
        for bad in ({"tasks": [], "workspaces": ["w"], "policies": {}},
                    dict(spec([task("t1")]), rotations=3),
                    dict(spec([task("t1")]),
                         workspaces=["same", "same", "same", "same"]),
                    dict(spec([task("t1")]),
                         workspaces=["w0", "w1"])):
            with self.assertRaises(ExperimentError):
                generate(bad)
        with self.assertRaises(ExperimentError):
            generate(spec([task("t1", seed=None)]))


class TestVerify(unittest.TestCase):
    def test_clean_manifest(self):
        report = verify(clean_manifest())
        self.assertTrue(report["digest_ok"])
        self.assertEqual(report["findings"], [])
        self.assertEqual(report["confounds"], [])
        self.assertTrue(report["comparability"]["all"])
        self.assertEqual(report["titles"], [])
        self.assertFalse(report["live_trials"])
        dumped = json.dumps(report).lower()
        self.assertNotIn("winner", dumped)
        self.assertNotIn('"title"', dumped)

    def test_tampered_manifest(self):
        m = clean_manifest()
        m["cells"][0]["limits"] = {"seconds": 999, "calls": 5}
        report = verify(m)
        self.assertFalse(report["digest_ok"])
        self.assertIn("tampered-manifest", report["findings"])
        self.assertIn("budget-mismatch:%s" % m["cells"][0]["cell_id"],
                      report["findings"])

    def test_leaked_brief_and_missing_evidence(self):
        s = spec([task("t1")])
        m = generate(s)
        evidence = {c["cell_id"]: ["receipt-ok"] for c in m["cells"]}
        first = m["cells"][0]["cell_id"]
        evidence[first] = ["ran with SECRET-BRIEF-t1 attached"]
        del evidence[m["cells"][-1]["cell_id"]]
        attach_evidence(m, evidence)
        report = verify(m)
        self.assertIn("leaked-brief:%s" % first, report["findings"])
        self.assertIn("missing-evidence:%s" % m["cells"][-1]["cell_id"],
                      report["findings"])

    def test_duplicate_and_incomplete_cells(self):
        m = clean_manifest()
        m["cells"].append(dict(m["cells"][0]))
        del m["cells"][1]["seed"]
        attach_evidence(m, {})
        findings = verify(m)["findings"]
        self.assertIn("duplicate-cell:%s" % m["cells"][0]["cell_id"],
                      findings)
        self.assertIn("incomplete-cell:%s" % m["cells"][1]["cell_id"],
                      findings)

    def test_collisions_and_digest_reuse_are_confound(self):
        m = clean_manifest()
        m["cells"][2]["workspace"] = m["cells"][0]["workspace"]
        m["cells"][3]["policy"] = m["cells"][1]["policy"]
        other = next(c for c in m["cells"] if c["task"] == "t2")
        m["cells"][4]["matched"]["task_digest"] = other["matched"]["task_digest"]
        attach_evidence(m, {})
        report = verify(m)
        self.assertTrue(report["confounds"])
        kinds = {f.split(":")[0] for f in report["confounds"]}
        self.assertEqual(kinds, {"workspace-collision", "policy-collision",
                                 "digest-reuse"})

    def test_unbalanced_rotations_flagged(self):
        m = clean_manifest()
        for c in m["cells"]:
            if c["task"] == "t1" and c["track"] == "task":
                c["order"] = ["champion", "kestrel"]
        attach_evidence(m, {})
        self.assertIn("unbalanced-rotations:t1", verify(m)["findings"])

    def test_attach_rejects_unknown_cell(self):
        m = clean_manifest()
        with self.assertRaises(ExperimentError):
            attach_evidence(m, {"ghost": ["receipt"]})

    def test_digest_is_deterministic(self):
        m = clean_manifest()
        self.assertEqual(m["digest"], manifest_digest(json.loads(
            json.dumps(m))))


class TestResume(unittest.TestCase):
    def test_identical_resume_is_clean(self):
        m = clean_manifest()
        out = resume(m, json.loads(json.dumps(m)))
        self.assertTrue(out["resumable"])
        self.assertEqual(out["findings"], [])

    def test_drift_detected(self):
        m = clean_manifest()
        resumed = json.loads(json.dumps(m))
        resumed["cells"][0]["seed"] += 1
        out = resume(m, resumed)
        self.assertFalse(out["resumable"])
        self.assertIn("drift:%s:seed" % m["cells"][0]["cell_id"],
                      out["findings"])
        resumed["cells"].pop()
        out = resume(m, resumed)
        self.assertIn("drift:lost-cell:%s" % m["cells"][-1]["cell_id"],
                      out["findings"])
        resumed = json.loads(json.dumps(m))
        resumed["digest"] = "0" * 64
        out = resume(m, resumed)
        self.assertEqual(out["findings"], ["drift:manifest"])

    def test_module_identity(self):
        self.assertEqual(MANIFEST_ID, "v3-nightshift-arena-experiments-e46")


if __name__ == "__main__":
    unittest.main()
