"""Synthetic integration tests for the I01 offline combination.

Combines C01 lookup, C02 evaluator and C03 decisions over matched
disposable long-ledger fixtures. No network, no Git, no live systems.
Each rule is covered by a real failure case plus a matched passing
control; attempt identity and counters must echo unchanged and no
registration or publication may ever be inferred.
"""

import copy
import hashlib
import json
import os
import tempfile
import unittest

import integration
import lookup as c01
import recovery as c03
import summary as c02
from integration import integrate
from summary import load_samples

ATTEMPT = "V3-ROAD-004-I01-ATTEMPT-1"
UPSTREAM = "b" * 40
PAYLOAD = dict(c02.EXPECTED_FIELDS, effect="none")


def make_observation(**over):
    """One clean registered attempt: published registration plus one draft."""
    observation = {
        "attempt": ATTEMPT,
        "retries": 0,
        "effect": c03.CLEAN_EFFECT,
        "receipts_verified": True,
        "byte_match": True,
        "registration": {"attempt": ATTEMPT, "upstream": UPSTREAM,
                         "published": True},
        "upstream": UPSTREAM,
        "remote": c03.TRUSTED_REMOTE,
        "exclusive_writer": True,
        "settled_idle": True,
        "queued_inputs": 0,
        "summary_ok": True,
        "drafts": ["integration.py"],
    }
    observation.update(over)
    return observation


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


def real_samples():
    return load_samples()["samples"]


def write_ledger(lines):
    """Create one disposable ledger file; caller removes it."""
    fd, path = tempfile.mkstemp(prefix="nightshift-ledger-", suffix=".txt")
    with os.fdopen(fd, "w", encoding="utf-8") as handle:
        handle.write("\n".join(lines) + "\n")
    return path


def write_binary_ledger(data):
    fd, path = tempfile.mkstemp(prefix="nightshift-ledger-", suffix=".bin")
    with os.fdopen(fd, "wb") as handle:
        handle.write(data)
    return path


def long_ledger(with_id=True):
    """A disposable ledger of 400 filler lines with the ID on the last."""
    filler = "ledger filler line " + "0123456789" * 10
    lines = [filler] * 400
    if with_id:
        lines.append("entry " + ATTEMPT + " recorded")
    return write_ledger(lines)


class LedgerCase(unittest.TestCase):
    def setUp(self):
        self.paths = []

    def ledger(self, path):
        self.paths.append(path)
        self.addCleanup(os.unlink, path)
        return path

    def clean_run(self, ledger_path, **over):
        return integrate(ledger_path, over.pop("attempt_id", ATTEMPT),
                         over.pop("samples", real_samples()),
                         over.pop("observation", make_observation()),
                         over.pop("budget", 4 * c03.PUBLICATION_COST),
                         **over)


class TestEvidence(LedgerCase):
    def test_clean_long_ledger_proceeds_with_exact_offset(self):
        path = self.ledger(long_ledger())
        result = self.clean_run(path, chunk_size=512)
        self.assertEqual(result["decision"], "proceed", result["reasons"])
        evidence = result["evidence"]
        self.assertTrue(evidence["found"])
        found = evidence["result"]
        self.assertLessEqual(found["encoded_bytes"], c01.MAX_RESULT_BYTES)
        with open(path, "rb") as handle:
            data = handle.read()
        self.assertEqual(data[found["offset"]:found["offset"] + len(ATTEMPT)],
                         ATTEMPT.encode("ascii"))
        self.assertEqual(found["source_sha256"], hashlib.sha256(data).hexdigest())

    def test_missing_id_is_review(self):
        path = self.ledger(long_ledger(with_id=False))
        result = self.clean_run(path)
        self.assertEqual(result["decision"], "review")
        self.assertIn(integration.MISSING_EVIDENCE, result["reasons"])

    def test_prefix_only_id_is_not_a_duplicate_match(self):
        path = self.ledger(write_ledger(["entry " + ATTEMPT + "0 recorded"]))
        result = self.clean_run(path)
        self.assertEqual(result["decision"], "review")
        self.assertIn(integration.MISSING_EVIDENCE, result["reasons"])

    def test_ambiguous_id_is_review(self):
        path = self.ledger(write_ledger(["entry " + ATTEMPT + " one",
                                         "entry " + ATTEMPT + " two"]))
        result = self.clean_run(path)
        self.assertEqual(result["decision"], "review")
        self.assertIn(integration.AMBIGUOUS_EVIDENCE, result["reasons"])

    def test_invalid_id_is_review(self):
        path = self.ledger(long_ledger())
        result = self.clean_run(path, attempt_id="bad id!")
        self.assertEqual(result["decision"], "review")
        self.assertIn(integration.INVALID_ID, result["reasons"])

    def test_malformed_utf8_ledger_is_review(self):
        path = self.ledger(write_binary_ledger(b"entry \xff\xfe " +
                                               ATTEMPT.encode("ascii")))
        result = self.clean_run(path)
        self.assertEqual(result["decision"], "review")
        self.assertIn(integration.MALFORMED_FIXTURE, result["reasons"])

    def test_byte_ceiling_holds_with_control_characters(self):
        adversarial = ("x" * 100 + "\x01" * 300 + ATTEMPT
                       + "\x01" * 300 + "x" * 100)
        path = self.ledger(write_ledger([adversarial]))
        result = self.clean_run(path)
        self.assertEqual(result["decision"], "proceed", result["reasons"])
        found = result["evidence"]["result"]
        self.assertLessEqual(found["encoded_bytes"], c01.MAX_RESULT_BYTES)
        wire = c01._wire(found)
        self.assertEqual(len(wire), found["encoded_bytes"])
        self.assertIn(ATTEMPT, found["excerpt"])


class TestFidelity(LedgerCase):
    def test_real_samples_are_faithful_control(self):
        result = self.clean_run(self.ledger(long_ledger()))
        report = result["fidelity"]["report"]
        self.assertEqual(report["pairs"], 3)
        for comp in report["comparisons"]:
            self.assertTrue(comp["faithful"], comp)
            self.assertGreater(comp["reasoning_tokens_default"], 0)
            self.assertEqual(comp["reasoning_tokens_none"], 0)

    def test_exhausted_output_is_review(self):
        sample = make_sample(usage={"completion_tokens": 6144,
                                    "completion_tokens_details":
                                        {"reasoning_tokens": 2048}})
        result = self.clean_run(self.ledger(long_ledger()),
                                samples=[sample], cap=8192)
        self.assertEqual(result["decision"], "review")
        self.assertIn(integration.FIDELITY_FAILED, result["reasons"])

    def test_wrong_fields_are_review(self):
        broken = {"unit": "Demo7", "attempt": "Demo7-1", "checkpoint": 6,
                  "effect": "none"}
        result = self.clean_run(self.ledger(long_ledger()),
                                samples=[make_sample(content=json.dumps(broken))])
        self.assertEqual(result["decision"], "review")
        self.assertIn(integration.FIDELITY_FAILED, result["reasons"])


class TestDecisions(LedgerCase):
    def setUp(self):
        super().setUp()
        self.path = self.ledger(long_ledger())

    def run_observation(self, **over):
        return self.clean_run(self.path, observation=make_observation(**over))

    def test_echoes_attempt_and_counters(self):
        result = self.run_observation(retries=2)
        self.assertEqual(result["attempt"], ATTEMPT)
        self.assertEqual(result["retries"], 2)

    def test_stale_evidence_is_review(self):
        result = self.run_observation(effect="stale-evidence")
        self.assertEqual(result["decision"], "review")
        self.assertIn("stale evidence effect", result["reasons"])

    def test_write_unconfirmed_is_review(self):
        result = self.run_observation(effect="write-unconfirmed")
        self.assertEqual(result["decision"], "review")
        self.assertIn("unconfirmed write effect", result["reasons"])

    def test_failed_summary_masked_by_idle_success_is_review(self):
        result = self.run_observation(summary_ok=False, settled_idle=True)
        self.assertEqual(result["decision"], "review")
        self.assertIn("failed summary masked by idle success",
                      result["reasons"])

    def test_plain_summary_failure_is_distinct(self):
        result = self.run_observation(summary_ok=False, settled_idle=False)
        self.assertEqual(result["decision"], "review")
        self.assertIn("summary failed", result["reasons"])

    def test_three_retries_is_review_and_two_is_not(self):
        limited = self.run_observation(retries=3)
        self.assertEqual(limited["decision"], "review")
        self.assertIn("retry limit of 3 reached", limited["reasons"])
        under = self.run_observation(retries=2)
        self.assertEqual(under["decision"], "proceed", under["reasons"])

    def test_remote_mismatch_control(self):
        result = self.run_observation(
            remote="https://example.invalid/other-repository.git")
        self.assertEqual(result["decision"], "review")
        self.assertIn("remote is not the trusted one", result["reasons"])

    def test_unpublished_registration_with_draft_is_review(self):
        registration = {"attempt": ATTEMPT, "upstream": UPSTREAM,
                        "published": False}
        result = self.run_observation(registration=registration)
        self.assertEqual(result["decision"], "review")
        self.assertIn("drafts exist before the registration is published",
                      result["reasons"])

    def test_published_without_draft_or_evidence_is_review(self):
        result = self.run_observation(drafts=[], receipts_verified=False)
        self.assertEqual(result["decision"], "review")
        self.assertIn("registered attempt has no draft and no completion "
                      "evidence", result["reasons"])

    def test_queued_inputs_and_shared_writer_are_review(self):
        queued = self.run_observation(queued_inputs=1)
        self.assertIn("queued inputs are present", queued["reasons"])
        shared = self.run_observation(exclusive_writer=False)
        self.assertIn("no exclusive writer", shared["reasons"])


class TestBudgetAndPurity(LedgerCase):
    def setUp(self):
        super().setUp()
        self.path = self.ledger(long_ledger())

    def phase(self, name, cost, durable):
        return {"name": name, "cost": cost, "durable": durable}

    def test_budget_splits_at_durable_boundaries(self):
        phases = [self.phase("a", 40, True), self.phase("b", 40, True),
                  self.phase("c", 40, False), self.phase("d", 40, True)]
        result = self.clean_run(self.path, phases=phases,
                                budget=c03.PUBLICATION_COST + 80)
        self.assertEqual(result["phases"], [["a", "b"], ["c", "d"]])
        self.assertEqual(result["decision"], "proceed", result["reasons"])

    def test_exhausted_budget_is_review(self):
        result = self.clean_run(self.path, phases=[self.phase("a", 0, True)],
                                budget=c03.PUBLICATION_COST - 1)
        self.assertEqual(result["decision"], "review")
        self.assertIn("publication budget exhausted before the phase",
                      result["reasons"])
        self.assertIn(integration.PLAN_REFUSED, result["reasons"])

    def test_non_durable_split_is_refused(self):
        phases = [self.phase("a", 40, False), self.phase("b", 40, True)]
        result = self.clean_run(self.path, phases=phases,
                                budget=c03.PUBLICATION_COST + 40)
        self.assertEqual(result["decision"], "review")
        self.assertIn(integration.PLAN_REFUSED, result["reasons"])

    def test_integrate_is_pure_and_deterministic(self):
        observation = make_observation()
        samples = real_samples()
        before_ledger = hashlib.sha256(open(self.path, "rb").read()).hexdigest()
        before_observation = copy.deepcopy(observation)
        before_samples = copy.deepcopy(samples)
        first = integrate(self.path, ATTEMPT, samples, observation,
                          4 * c03.PUBLICATION_COST)
        second = integrate(self.path, ATTEMPT, samples, observation,
                           4 * c03.PUBLICATION_COST)
        self.assertEqual(first, second)
        self.assertEqual(observation, before_observation)
        self.assertEqual(samples, before_samples)
        after_ledger = hashlib.sha256(open(self.path, "rb").read()).hexdigest()
        self.assertEqual(after_ledger, before_ledger)

    def test_result_shape_has_no_registration_claim(self):
        result = self.clean_run(self.path)
        self.assertEqual(set(result), {"decision", "reasons", "attempt",
                                       "retries", "evidence", "fidelity",
                                       "phases", "note"})
        self.assertFalse(hasattr(integration, "register"))

    def test_note_requires_independent_decision(self):
        result = self.clean_run(self.path)
        self.assertIn("independent decision is required", result["note"])


if __name__ == "__main__":
    unittest.main()
