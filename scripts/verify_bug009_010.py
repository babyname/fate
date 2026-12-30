#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Self-contained acceptance for BUG-009 and BUG-010.

Builds and starts a temporary server on a free loopback port, drives the real
browser via CDP, and writes JSON evidence into tests/acceptance/v4.4.0/evidence/.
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


def free_port() -> int:
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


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
    binary = Path(tempfile.gettempdir()) / "fate-bug009-010-server.exe"
    subprocess.run(["go", "build", "-o", str(binary), "./cmd/server"],
                   cwd=str(ROOT), check=True, capture_output=True, text=True)
    base = f"http://127.0.0.1:{free_port()}"
    proc = subprocess.Popen(
        [str(binary), "-addr", base.removeprefix("http://"), "-no-browser"],
        cwd=str(ROOT), stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
    )
    try:
        wait_ready(base, proc)
        env = dict(os.environ, FATE_BASE=base)
        ui = subprocess.run(
            ["node", "scripts/verify_bug009_010_ui.mjs", str(EV)],
            cwd=str(ROOT), env=env, capture_output=True, text=True,
        )
        payload = ui.stdout.strip()
        try:
            report = json.loads(payload[payload.index("{"):])
        except Exception:
            report = {"passes": False, "error": ui.stdout[-600:], "stderr": ui.stderr[-600:]}
    finally:
        proc.terminate()
        try:
            proc.wait(timeout=10)
        except subprocess.TimeoutExpired:
            proc.kill()
    (EV / "bug009-010-acceptance.json").write_text(
        json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(report, ensure_ascii=False, indent=2))
    return 0 if report.get("passes") is True else 1


if __name__ == "__main__":
    sys.exit(main())
