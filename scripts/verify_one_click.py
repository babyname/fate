#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Acceptance for the one-click Web launch flow (double-click binary -> Web UI).

Builds cmd/server, runs it in a clean directory with no database, verifies
first-run auto-seeding from the embedded lexicon, real name generation, and
that a second start reuses the local database without re-seeding.

Evidence: tests/acceptance/v4.4.0/evidence/one-click-acceptance.json
"""
from __future__ import annotations

import json
import socket
import subprocess
import sys
import tempfile
import time
import urllib.parse
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
EV = ROOT / "tests/acceptance/v4.4.0/evidence"
BODY = {"surname": "林", "born": "1995/08/15 10:30", "sex": "boy", "poetry_mode": 0}


def free_port() -> int:
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def wait_ready(base: str, proc: subprocess.Popen, timeout: float = 180) -> None:
    deadline = time.time() + timeout
    while time.time() < deadline:
        if proc.poll() is not None:
            raise RuntimeError(f"server exited early rc={proc.returncode}")
        try:
            with urllib.request.urlopen(base + "/", timeout=2) as resp:
                if resp.status == 200:
                    return
        except Exception:
            time.sleep(0.2)
    raise RuntimeError("server did not become ready")


def post(base: str, path: str, payload: dict) -> dict:
    req = urllib.request.Request(
        base + path,
        data=json.dumps(payload, ensure_ascii=False).encode("utf-8"),
        method="POST",
        headers={"Content-Type": "application/json"},
    )
    with urllib.request.urlopen(req, timeout=180) as resp:
        return json.load(resp)


def get(base: str, path: str) -> dict:
    with urllib.request.urlopen(base + path, timeout=30) as resp:
        return json.load(resp)


def stop(proc: subprocess.Popen) -> None:
    proc.terminate()
    try:
        proc.wait(timeout=5)
    except subprocess.TimeoutExpired:
        proc.kill()


def main() -> int:
    EV.mkdir(parents=True, exist_ok=True)
    checks: list[dict] = []

    def check(name: str, ok: bool, detail: dict) -> None:
        checks.append({"name": name, "pass": bool(ok), "detail": detail})

    binary = Path(tempfile.gettempdir()) / "fate-one-click-server.exe"
    subprocess.run(["go", "build", "-o", str(binary), "./cmd/server"],
                   cwd=str(ROOT), check=True, capture_output=True, text=True)

    with tempfile.TemporaryDirectory(prefix="fate-one-click-") as workdir:
        log_path = EV / "one-click-server.log"
        port = free_port()
        base = f"http://127.0.0.1:{port}"
        with log_path.open("wb") as log:
            proc = subprocess.Popen(
                [str(binary), "-addr", base.removeprefix("http://"), "-no-browser"],
                cwd=workdir, stdout=log, stderr=subprocess.STDOUT,
            )
            try:
                t0 = time.time()
                wait_ready(base, proc)
                startup = round(time.time() - t0, 2)
                db_files = sorted(p.name for p in Path(workdir).iterdir()
                                  if p.name in ("fate", "fate.db"))
                check("clean directory starts and auto-seeds embedded lexicon",
                      bool(db_files),
                      {"startup_seconds": startup, "db_files": db_files})
            finally:
                stop(proc)

        first_log = log_path.read_text(encoding="utf-8", errors="replace")
        check("first-run message confirms lexicon initialization",
              "首次运行，已初始化本地字库" in first_log and "FATE 已就绪" in first_log,
              {"log_excerpt": first_log[-400:]})

        # Second start: reuse existing DB, no re-seed, and real generation works.
        port2 = free_port()
        base2 = f"http://127.0.0.1:{port2}"
        with log_path.open("ab") as log:
            log.write(b"\n--- second start ---\n")
            proc2 = subprocess.Popen(
                [str(binary), "-addr", base2.removeprefix("http://"), "-no-browser"],
                cwd=workdir, stdout=log, stderr=subprocess.STDOUT,
            )
            try:
                wait_ready(base2, proc2)
                first = post(base2, "/api/v1/generate", BODY)
                tid = first["task_id"]
                for _ in range(900):
                    st = get(base2, "/api/v1/status?task_id=" + tid)
                    if st.get("state") == "done":
                        break
                    time.sleep(0.2)
                q = urllib.parse.urlencode({"task_id": tid, "page": 1, "size": 10})
                names = get(base2, "/api/v1/names?" + q).get("names") or []
                seeded = len(names) == 10 and all(n["score"] > 0 for n in names)
                check("generated candidates use seeded local database",
                      seeded, {"count": len(names), "first_score": names[0]["score"] if names else None})
                ui = urllib.request.urlopen(base2 + "/", timeout=10).read().decode("utf-8")
                check("embedded Web UI served from binary",
                      'id="root"' in ui and "index." in ui,
                      {"html_bytes": len(ui)})
            finally:
                stop(proc2)

        second_log = log_path.read_text(encoding="utf-8", errors="replace")
        re_seeded = "首次运行，已初始化本地字库" in second_log.split("--- second start ---")[-1]
        check("second start reuses database without re-seeding", not re_seeded,
              {"re_seeded": re_seeded})

    report = {"passes": all(c["pass"] for c in checks), "checks": checks}
    (EV / "one-click-acceptance.json").write_text(
        json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    for c in checks:
        print("PASS" if c["pass"] else "FAIL", c["name"])
    return 0 if report["passes"] else 1


if __name__ == "__main__":
    raise SystemExit(main())
