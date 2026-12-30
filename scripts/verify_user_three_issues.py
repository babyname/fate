#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Real user-flow acceptance for the three repeatedly reported issues.

Drives the actual home form, progressive insertion timeline, real mouse click
on the explore tab, and the same-name official entry dialog.

Evidence: tests/acceptance/v4.4.0/evidence/user-three-issues-acceptance.json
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
    binary = Path(tempfile.gettempdir()) / "fate-user-flow-server.exe"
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
            ["node", "scripts/verify_user_three_issues_ui.mjs", str(EV)],
            cwd=str(ROOT), env=env, capture_output=True, text=True,
        )
        try:
            report = json.loads(ui.stdout.strip().splitlines()[-1])
        except Exception:
            report = {"passes": False, "error": ui.stdout[-500:], "stderr": ui.stderr[-500:]}
    finally:
        proc.terminate()
        try:
            proc.wait(timeout=10)
        except subprocess.TimeoutExpired:
            proc.kill()
    (EV / "user-three-issues-acceptance.json").write_text(
        json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(report, ensure_ascii=False, indent=2))
    return 0 if report.get("passes") is True else 1


if __name__ == "__main__":
    sys.exit(main())
