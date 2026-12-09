#!/usr/bin/env python3
"""Synthetic tests for the M4 provider-agnostic inference runner.

These exercise the runner against a local stub HTTP server that speaks the same
chat-completions shape as the configured endpoint. They are instrument self-tests:
they prove the runner records real provenance, keeps each conversation fresh, never
writes credentials into evidence, and fails closed when the endpoint is absent or
unreachable.

They deliberately do NOT claim live integration. Live inference is exercised
separately and reported on its own; a stub proves the plumbing, not the model.

Run: python3 research/icc/comparative/test_runner.py
Exit 0 = all probes passed.
"""
import json
import pathlib
import shutil
import sys
import tempfile
import threading
from http.server import BaseHTTPRequestHandler, HTTPServer

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import harness  # noqa: E402

REQUESTS = []


class Stub(BaseHTTPRequestHandler):
    """Minimal OpenAI-compatible stub. Records what it was asked for."""

    def log_message(self, *args):  # silence per-request stderr noise
        pass

    def _send(self, code, payload):
        body = json.dumps(payload).encode("utf-8")
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.path.endswith("/models"):
            self._send(200, {"object": "list",
                             "data": [{"id": "stub-model", "object": "model"}]})
        else:
            self._send(404, {"error": "not found"})

    def do_POST(self):
        length = int(self.headers.get("Content-Length") or 0)
        payload = json.loads(self.rfile.read(length).decode("utf-8")) if length else {}
        REQUESTS.append({"path": self.path, "payload": payload,
                         "auth": self.headers.get("Authorization")})
        n = len(REQUESTS)
        self._send(200, {
            "id": f"stubcmpl-{n}",
            "object": "chat.completion",
            "model": "stub-model-reported",
            "choices": [{"index": 0, "finish_reason": "stop",
                         "message": {"role": "assistant", "content": f"ANSWER-{n}"}}],
            "usage": {"prompt_tokens": 10, "completion_tokens": 3, "total_tokens": 13},
        })


def start_stub():
    srv = HTTPServer(("127.0.0.1", 0), Stub)
    t = threading.Thread(target=srv.serve_forever, daemon=True)
    t.start()
    return srv, f"http://127.0.0.1:{srv.server_address[1]}/v1"


def make_run(tmp, name="run"):
    run = pathlib.Path(tmp) / name
    part = run / "participant"
    part.mkdir(parents=True, exist_ok=True)
    (part / "question.txt").write_text("What is retry?\n", encoding="utf-8")
    (part / "ARM.md").write_text("Arm C brief.\n", encoding="utf-8")
    return run


def expect_reject(label, fn):
    try:
        fn()
    except SystemExit as exc:
        return (label, True, f"refused: {str(exc)[:90]}")
    except Exception as exc:  # noqa: BLE001
        return (label, False, f"raised {type(exc).__name__}: {exc}")
    return (label, False, "accepted when it should have refused")


def main():
    results = []
    srv, base = start_stub()
    cfg = {"model": "stub-model", "settings": {"baseURL": base},
           "sampling": {"temperature": 0, "max_tokens": 64}}
    try:
        # 1. Probe reports reachability and the models actually listed.
        probe = harness.runner_probe(cfg)
        results.append(("probe-reachable", probe.get("reachable") is True
                        and "stub-model" in (probe.get("models") or []),
                        json.dumps(probe, sort_keys=True)[:120]))

        # 2. Completion returns real text plus observed provenance.
        res = harness.runner_complete(cfg, "hello")
        results.append(("completion-returns-text", res.get("ok") is True
                        and (res.get("text") or "").startswith("ANSWER-"),
                        json.dumps({k: res.get(k) for k in ("ok", "text", "reported_model")},
                                   sort_keys=True)[:160]))

        # 3. Provenance records endpoint, model, sampling and usage - not secrets.
        prov = harness.runner_provenance(cfg, res)
        has_prov = (prov.get("base_url") == base
                    and prov.get("reported_model") == "stub-model-reported"
                    and prov.get("usage", {}).get("total_tokens") == 13
                    and prov.get("sampling", {}).get("temperature") == 0)
        results.append(("provenance-complete", has_prov, json.dumps(prov, sort_keys=True)[:160]))

        # 4. No credential material is ever written into provenance.
        secret_cfg = {"model": "m", "settings": {"baseURL": base, "api_key_env": "STUB_TOKEN"},
                      "sampling": {}}
        prov2 = harness.runner_provenance(secret_cfg, res)
        blob = json.dumps(prov2)
        results.append(("provenance-no-secret", "Bearer" not in blob and "STUB_TOKEN=" not in blob
                        and prov2.get("credential_source") == "env:STUB_TOKEN",
                        f"credential_source={prov2.get('credential_source')}"))

        # 5. Missing credential env var fails closed rather than calling anonymously.
        import os
        os.environ.pop("STUB_TOKEN", None)
        results.append(expect_reject(
            "missing-credential-env-refused",
            lambda: harness.runner_complete(secret_cfg, "hi")))

        # 6. A configured credential is actually sent as a bearer token.
        os.environ["STUB_TOKEN"] = "unit-test-token"
        try:
            REQUESTS.clear()
            harness.runner_complete(secret_cfg, "hi")
            sent = [r for r in REQUESTS if r.get("auth")]
            results.append(("credential-sent-as-bearer",
                            bool(sent) and sent[-1]["auth"] == "Bearer unit-test-token",
                            f"auth={sent[-1]['auth'] if sent else None}"))
        finally:
            os.environ.pop("STUB_TOKEN", None)

        # 7. Each call is a fresh conversation: no session state carried between calls.
        REQUESTS.clear()
        harness.runner_complete(cfg, "first")
        harness.runner_complete(cfg, "second")
        payloads = [r["payload"] for r in REQUESTS]
        fresh = all(len(p.get("messages", [])) == 1 for p in payloads)
        results.append(("fresh-conversation-per-call", fresh and len(payloads) == 2,
                        f"calls={len(payloads)} messages_per_call="
                        f"{[len(p.get('messages', [])) for p in payloads]}"))

        # 8. Sampling parameters from config reach the request.
        REQUESTS.clear()
        harness.runner_complete(cfg, "hi")
        p = REQUESTS[-1]["payload"]
        results.append(("sampling-forwarded", p.get("temperature") == 0
                        and p.get("max_tokens") == 64,
                        json.dumps({k: p.get(k) for k in ("temperature", "max_tokens")})))

        # 9. Unreachable endpoint fails closed instead of pretending to succeed.
        dead = {"model": "m", "settings": {"baseURL": "http://127.0.0.1:9/v1"}}
        r = harness.runner_complete(dead, "hi")
        results.append(("unreachable-fails-closed", r.get("ok") is False and bool(r.get("error")),
                        f"error={str(r.get('error'))[:80]}"))

        # 10. No configuration at all fails closed with an actionable message.
        tmp = tempfile.mkdtemp(prefix="icc-runner-")
        try:
            run = make_run(tmp)
            missing = pathlib.Path(tmp) / "absent.json"
            results.append(expect_reject(
                "no-config-refused",
                lambda: harness.run_participant(run, config_path=missing)))
        finally:
            shutil.rmtree(tmp, ignore_errors=True)

        # 11. A real run records provenance and transcript artifacts.
        tmp = tempfile.mkdtemp(prefix="icc-runner-")
        try:
            run = make_run(tmp)
            cfgpath = pathlib.Path(tmp) / "runner.json"
            cfgpath.write_text(json.dumps(cfg), encoding="utf-8")
            prov = harness.run_participant(run, stage="initial", config_path=cfgpath)
            recorded = (run / harness.RUNNER_PROVENANCE_NAME).exists()
            transcript = (run / harness.RUNNER_TRANSCRIPT_NAME).exists()
            line = json.loads((run / harness.RUNNER_TRANSCRIPT_NAME).read_text().splitlines()[0])
            results.append(("run-records-provenance-and-transcript",
                            recorded and transcript and prov.get("ok") is not False
                            and line.get("ok") is True,
                            f"prov={recorded} transcript={transcript}"))

            # 12. The packet digest identifies exactly what the participant saw.
            listed = sorted(str(x.relative_to(run / "participant"))
                            for x in (run / "participant").rglob("*"))
            expected = harness.hashlib.sha256(
                json.dumps(listed, sort_keys=True).encode()).hexdigest()
            results.append(("packet-digest-recorded",
                            prov.get("packet_sha256") == expected,
                            f"recorded={str(prov.get('packet_sha256'))[:16]}"))
        finally:
            shutil.rmtree(tmp, ignore_errors=True)

        # 13. Packet reads are confined to the packet: traversal and absolute paths refused.
        tmp = tempfile.mkdtemp(prefix="icc-runner-")
        try:
            root = pathlib.Path(tmp) / "pkt"
            root.mkdir()
            (root / "ok.txt").write_text("inside", encoding="utf-8")
            (pathlib.Path(tmp) / "secret.txt").write_text("OUTSIDE", encoding="utf-8")
            harness.packet_read(root, "ok.txt")
            escapes = []
            for rel in ("../secret.txt", "/etc/passwd", "../../etc/shadow"):
                try:
                    harness.packet_read(root, rel)
                    escapes.append(rel)
                except SystemExit:
                    pass
            results.append(("packet-read-containment", not escapes,
                            f"escapes={escapes}"))

            # 14. Directory listing is confined the same way.
            listings = []
            for rel in ("../", "/etc"):
                try:
                    harness.packet_list(root, rel)
                    listings.append(rel)
                except SystemExit:
                    pass
            results.append(("packet-list-containment", not listings, f"escapes={listings}"))

            # 15. Listing works inside the packet and marks directories.
            (root / "sub").mkdir()
            listing = harness.packet_list(root, "")
            results.append(("packet-list-works", "ok.txt" in listing and "sub/" in listing,
                            listing.replace("\n", ",")[:80]))

            # 16. Answer extraction tolerates prose and fences but fails closed on junk.
            good = json.dumps({"retry": 1, "timeout": 2, "ttl": 3, "gateway_retry": 4})
            parsed = (harness.agent_answer(f"Here you go:\n```json\n{good}\n```\n")
                      and harness.agent_answer(good)
                      and harness.agent_answer("no json here") is None
                      and harness.agent_answer('{"retry": 1}') is None)
            results.append(("answer-extraction", bool(parsed),
                            "prose+fence parsed; prose-only and partial refused"))
        finally:
            shutil.rmtree(tmp, ignore_errors=True)

        # 17. The agent loop drives a tool-using conversation and records provenance.
        tmp = tempfile.mkdtemp(prefix="icc-runner-")
        try:
            run = make_run(tmp)
            cfgpath = pathlib.Path(tmp) / "runner.json"
            cfgpath.write_text(json.dumps(cfg), encoding="utf-8")
            out = harness.run_agent(run, stage="initial", config_path=cfgpath, max_steps=3)
            prov = out["provenance"]
            results.append(("agent-loop-runs-and-records",
                            prov.get("runner") == "agentic-packet-loop"
                            and prov.get("steps_used", 0) >= 1
                            and (run / harness.RUNNER_PROVENANCE_NAME).exists(),
                            f"steps={prov.get('steps_used')}"))

            # 18. The step budget is respected rather than looping unbounded.
            results.append(("agent-step-budget-respected",
                            prov.get("steps_used") <= 3 and prov.get("max_steps") == 3,
                            f"used={prov.get('steps_used')} max={prov.get('max_steps')}"))
        finally:
            shutil.rmtree(tmp, ignore_errors=True)

        # 20. Hard isolation: the sandbox argv exposes only the packet as writable.
        tmp = tempfile.mkdtemp(prefix="icc-runner-")
        try:
            part = pathlib.Path(tmp) / "packet"
            (part / "fixture").mkdir(parents=True)
            (part / "question.txt").write_text("q\n", encoding="utf-8")
            argv = harness.sandbox_argv(part, ["/bin/true"])
            joined = " ".join(argv)
            results.append(("sandbox-binds-packet-readwrite",
                            "--bind" in argv and str(part.resolve()) in argv
                            and "/packet" in argv,
                            f"binds={argv.count('--bind')}"))
            # The network namespace must NOT be unshared: the participant has to
            # reach the inference endpoint, and claiming otherwise would overstate.
            results.append(("sandbox-keeps-network",
                            "--unshare-net" not in argv,
                            "network retained by design"))
            # The packet must be the only writable mount: a read-only bind would let
            # the participant read but never record its own answer.
            ro_binds = [argv[i + 1] for i, a in enumerate(argv) if a == "--ro-bind"]
            results.append(("sandbox-packet-not-read-only",
                            str(part.resolve()) not in ro_binds,
                            f"ro_binds={len(ro_binds)}"))
        finally:
            shutil.rmtree(tmp, ignore_errors=True)

        # 21. Hard isolation refuses to run when the sandbox is unavailable, rather
        # than silently falling back to an unsandboxed run reported as isolated.
        tmp = tempfile.mkdtemp(prefix="icc-runner-")
        try:
            run = make_run(tmp)
            cfgpath = pathlib.Path(tmp) / "runner.json"
            cfgpath.write_text(json.dumps(cfg), encoding="utf-8")
            original = harness.sandbox_available
            harness.sandbox_available = lambda: (False, "probe-disabled")
            try:
                harness.run_agent_isolated(run, config_path=str(cfgpath))
                results.append(("isolated-refuses-without-sandbox", False,
                                "ran unsandboxed instead of refusing"))
            except SystemExit as exc:
                results.append(("isolated-refuses-without-sandbox",
                                "hard isolation unavailable" in str(exc),
                                str(exc)[:90]))
            finally:
                harness.sandbox_available = original
        finally:
            shutil.rmtree(tmp, ignore_errors=True)

        # 22. An explicitly requested config that does not exist fails closed instead
        # of silently falling back to a discovered endpoint.
        tmp = tempfile.mkdtemp(prefix="icc-runner-")
        try:
            run = make_run(tmp)
            missing = pathlib.Path(tmp) / "absent.json"
            results.append(expect_reject(
                "explicit-missing-config-refused",
                lambda: harness.runner_config(str(missing))))
        finally:
            shutil.rmtree(tmp, ignore_errors=True)

        # 23. Scoring rules are untouched by the runner work.
        tmp = tempfile.mkdtemp(prefix="icc-runner-")
        try:
            fixture = pathlib.Path(tmp) / "fixture"
            (fixture / "src/transport").mkdir(parents=True)
            (fixture / "src/storage").mkdir(parents=True)
            (fixture / "src/auth").mkdir(parents=True)
            (fixture / "src/gateway").mkdir(parents=True)
            for rel, key, val in (("src/transport/config.cfg", "retry", 1),
                                  ("src/storage/config.cfg", "timeout", 2),
                                  ("src/auth/keys.cfg", "ttl", 3),
                                  ("src/gateway/config.cfg", "retry_cap", 4)):
                (fixture / rel).write_text(f"{key}={val}\n", encoding="utf-8")
            t = harness.truth(fixture)
            results.append(("scoring-truth-unchanged",
                            t["retry"] == 1 and t["timeout"] == 2 and t["ttl"] == 3
                            and t["gateway_retry"] == min(1, 4),
                            json.dumps(t, sort_keys=True)))
        finally:
            shutil.rmtree(tmp, ignore_errors=True)
    finally:
        srv.shutdown()

    failed = [r for r in results if not r[1]]
    for label, passed, detail in results:
        print(f"{'PASS' if passed else 'FAIL'} {label}: {detail}")
    print(f"\n{len(results) - len(failed)}/{len(results)} probes passed")
    if failed:
        print("RUNNER TESTS FAIL")
        return 1
    print("RUNNER TESTS PASS")
    return 0


if __name__ == "__main__":
    sys.exit(main())