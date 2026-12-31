#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Reproducible acceptance for BUG-004 (poetry-origin citations in name detail).

Verifies asset reproducibility, API payload completeness and real-browser DOM
rendering with a screenshot.

Evidence: tests/acceptance/v4.4.0/evidence/poetry-origin-acceptance.json
"""
from __future__ import annotations

import json
import os
import socket
import subprocess
import sys
import tempfile
import time
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
EV = ROOT / "tests/acceptance/v4.4.0/evidence"
BODY = {"surname": "林", "born": "1995/08/15 10:30", "sex": "boy", "poetry_mode": 0}


def free_port() -> int:
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def get(base: str, path: str) -> dict:
    with urllib.request.urlopen(base + path, timeout=30) as resp:
        return json.load(resp)


def post(base: str, path: str, payload: dict) -> dict:
    req = urllib.request.Request(
        base + path,
        data=json.dumps(payload, ensure_ascii=False).encode("utf-8"),
        method="POST",
        headers={"Content-Type": "application/json"},
    )
    with urllib.request.urlopen(req, timeout=30) as resp:
        return json.load(resp)


def wait_ready(base: str, proc: subprocess.Popen, timeout: float = 180) -> None:
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if proc.poll() is not None:
            raise RuntimeError(f"server exited early rc={proc.returncode}")
        try:
            with urllib.request.urlopen(base + "/", timeout=2) as resp:
                if resp.status == 200:
                    return
        except Exception:
            time.sleep(0.1)
    raise RuntimeError("server did not become ready")


def main() -> int:
    EV.mkdir(parents=True, exist_ok=True)
    checks: list[dict] = []

    def check(name: str, ok: bool, detail: dict) -> None:
        checks.append({"name": name, "pass": bool(ok), "detail": detail})

    gen = subprocess.run(
        [sys.executable, "scripts/gen_poetry_asset.py", "--check"],
        cwd=str(ROOT), capture_output=True, text=True,
    )
    check("poetry asset reproducible and manifest-verified", gen.returncode == 0,
          {"stdout": gen.stdout.strip(), "stderr": gen.stderr.strip()})

    binary = Path(tempfile.gettempdir()) / "fate-poetry-origin-server.exe"
    build = subprocess.run(["go", "build", "-o", str(binary), "./cmd/server"],
                           cwd=str(ROOT), capture_output=True, text=True)
    check("server builds with embedded poetry asset", build.returncode == 0,
          {"stderr": build.stderr.strip()[-400:]})
    if build.returncode != 0:
        report = {"passes": False, "checks": checks}
        (EV / "poetry-origin-acceptance.json").write_text(
            json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
        return 1

    base = f"http://127.0.0.1:{free_port()}"
    proc = subprocess.Popen(
        [str(binary), "-addr", base.removeprefix("http://"), "-no-browser"],
        cwd=str(ROOT), stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
    )
    try:
        wait_ready(base, proc)
        first = post(base, "/api/v1/generate", BODY)
        tid = first["task_id"]
        deadline = time.monotonic() + 120
        while True:
            status = get(base, f"/api/v1/status?task_id={tid}")
            if status.get("state") in ("done", "error"):
                break
            if time.monotonic() > deadline:
                raise RuntimeError("generation timed out")
            time.sleep(0.2)
        check("generation completes", status.get("state") == "done", status)

        result = get(base, f"/api/v1/result?task_id={tid}")
        names = result.get("top_names", [])
        cited = []
        mismatches = []
        for n in names:
            for key in ("char1", "char2"):
                c = n[key]
                origin = c.get("poetry_origin")
                if origin and all(origin.get(k) for k in ("title", "author", "dynasty", "sentence")):
                    cited.append({"name": n["full_name"], "char": c["char"], "origin": origin})
                    if c.get("has_poetry") is not True:
                        mismatches.append({"name": n["full_name"], "key": key,
                                           "char": c["char"], "has_poetry": c.get("has_poetry"),
                                           "poetry_origin": True})
                elif c.get("has_poetry") is not False:
                    mismatches.append({"name": n["full_name"], "key": key,
                                       "char": c["char"], "has_poetry": c.get("has_poetry"),
                                       "poetry_origin": False})
        check("detail API returns real poetry citations",
              len(cited) >= 10 and not mismatches,
              {"top_names": len(names), "cited_chars": len(cited),
               "mismatches": mismatches[:5], "sample": cited[:3]})

        shot = EV / "poetry-origin-detail.png"
        env = dict(os.environ, FATE_BASE=base)
        ui = subprocess.run(
            ["node", "scripts/verify_poetry_origin_ui.mjs", tid, str(shot)],
            cwd=str(ROOT), env=env, capture_output=True, text=True,
        )
        try:
            dom = json.loads(ui.stdout.strip().splitlines()[-1])
        except Exception:
            dom = {"raw": ui.stdout[-500:], "stderr": ui.stderr[-500:]}
        check("real browser renders poetry citation and verse",
              ui.returncode == 0 and dom.get("passes") is True and shot.is_file(),
              dom)
    finally:
        proc.terminate()
        try:
            proc.wait(timeout=10)
        except subprocess.TimeoutExpired:
            proc.kill()

    report = {"passes": bool(checks) and all(c["pass"] for c in checks), "checks": checks}
    (EV / "poetry-origin-acceptance.json").write_text(
        json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    for c in checks:
        print(f"{'PASS' if c['pass'] else 'FAIL'} {c['name']}")
    return 0 if report["passes"] else 1


if __name__ == "__main__":
    sys.exit(main())
