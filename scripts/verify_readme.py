#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Reproducible acceptance for README documentation and Web UI screenshots.

Regenerates all screenshots from a freshly built server via real browser CDP,
verifies PNG dimensions and README image links, and runs the staged repo gate.

Evidence: tests/acceptance/v4.4.0/evidence/readme-acceptance.json
"""
from __future__ import annotations

import json
import os
import re
import socket
import struct
import subprocess
import sys
import tempfile
import time
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
EV = ROOT / "tests/acceptance/v4.4.0/evidence"
SHOTS = ("home.png", "results.png", "table.png", "cards.png",
         "detail.png", "detail-zhouyi.png")


def free_port() -> int:
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def wait_ready(base: str, proc: subprocess.Popen) -> None:
    for _ in range(300):
        if proc.poll() is not None:
            raise RuntimeError(f"server exited early rc={proc.returncode}")
        try:
            with urllib.request.urlopen(base + "/", timeout=2) as resp:
                if resp.status == 200:
                    return
        except Exception:
            time.sleep(0.1)
    raise RuntimeError("server did not become ready")


def png_size(path: Path) -> tuple[int, int]:
    data = path.read_bytes()[:24]
    if data[:8] != b"\x89PNG\r\n\x1a\n" or data[12:16] != b"IHDR":
        raise ValueError(f"not a PNG: {path.name}")
    return struct.unpack(">II", data[16:24])


def main() -> int:
    EV.mkdir(parents=True, exist_ok=True)
    checks: list[dict] = []

    def check(name: str, ok: bool, detail: dict) -> None:
        checks.append({"name": name, "pass": bool(ok), "detail": detail})

    # 1. Regenerate screenshots from a freshly built server (real browser DOM).
    base = f"http://127.0.0.1:{free_port()}"
    binary = Path(tempfile.gettempdir()) / "fate-readme-server.exe"
    subprocess.run(["go", "build", "-o", str(binary), "./cmd/server"],
                   cwd=str(ROOT), check=True, capture_output=True, text=True)
    proc = subprocess.Popen([str(binary), "-addr", base.removeprefix("http://"), "-no-browser"],
                            cwd=str(ROOT), stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        wait_ready(base, proc)
        env = dict(os.environ, FATE_BASE=base)
        cap = subprocess.run(["node", "scripts/capture-screenshots.mjs"],
                             cwd=str(ROOT), env=env, capture_output=True, text=True, timeout=180)
        captured = [line.removeprefix("captured ").strip()
                    for line in cap.stdout.splitlines() if line.startswith("captured ")]
        check("screenshots regenerated from live UI with DOM assertions",
              cap.returncode == 0 and tuple(captured) == SHOTS,
              {"rc": cap.returncode, "captured": captured, "stderr": cap.stderr[-300:]})
    finally:
        proc.terminate()
        try:
            proc.wait(timeout=5)
        except subprocess.TimeoutExpired:
            proc.kill()

    # 2. Verify all PNGs are valid, non-blank-sized and 1440x900.
    sizes = {}
    for name in SHOTS:
        p = ROOT / "docs" / "screenshots" / name
        sizes[name] = {"bytes": p.stat().st_size, "dimensions": png_size(p)} if p.is_file() else None
    check("all six screenshots are valid 1440x900 PNGs",
          all(v and v["bytes"] > 20000 and v["dimensions"] == (1440, 900)
              for v in sizes.values()),
          sizes)

    # 3. Verify both READMEs reference the exact same six images and current version.
    zh = (ROOT / "README.md").read_text(encoding="utf-8")
    en = (ROOT / "README_EN.md").read_text(encoding="utf-8")
    notes = (ROOT / "docs/screenshots/README.md").read_text(encoding="utf-8")
    zh_imgs = re.findall(r"!\[[^\]]*\]\((docs/screenshots/[^)]+)\)", zh)
    en_imgs = re.findall(r"!\[[^\]]*\]\((docs/screenshots/[^)]+)\)", en)
    expected = [f"docs/screenshots/{n}" for n in SHOTS]
    check("README.md and README_EN.md reference identical screenshot set",
          zh_imgs == expected and en_imgs == expected
          and all(n in notes for n in SHOTS),
          {"zh": zh_imgs, "en": en_imgs, "notes_lists_all": all(n in notes for n in SHOTS)})

    required = ("双击", "自动打开", "http://127.0.0.1:18080", "两位小数", "计分", "参考", "Releases")
    required_en = ("Double-click", "http://127.0.0.1:18080", "latest release")
    forbidden = ("结果固定与可复现", "goldenctl", "capture-screenshots.mjs",
                 "cmd/dbinit", "go run", "v4.3.0")
    zh_bad = [k for k in forbidden if k in zh]
    en_bad = [k for k in forbidden if k in en]
    check("README is user-facing: one-click flow, no developer commands",
          all(k in zh for k in required) and all(k in en for k in required_en)
          and not zh_bad and not en_bad,
          {"zh_missing": [k for k in required if k not in zh],
           "en_missing": [k for k in required_en if k not in en],
           "zh_forbidden": zh_bad, "en_forbidden": en_bad})

    goreleaser = (ROOT / ".goreleaser.yml").read_text(encoding="utf-8")
    check("release binary is the Web server",
          "id: fate\n    main: ./cmd/server\n    binary: fate" in goreleaser,
          {"primary_build": "cmd/server"})

    # 4. Staged repository gate (contracts, version, static bundles, BOM, format).
    gate = subprocess.run([sys.executable, "scripts/check_repo.py", "--staged"],
                          cwd=str(ROOT), capture_output=True, text=True)
    check("staged repository gate passes", gate.returncode == 0,
          {"rc": gate.returncode, "tail": gate.stdout.strip().splitlines()[-3:]})

    report = {"passes": all(c["pass"] for c in checks), "checks": checks}
    (EV / "readme-acceptance.json").write_text(
        json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    for c in checks:
        print("PASS" if c["pass"] else "FAIL", c["name"])
    return 0 if report["passes"] else 1


if __name__ == "__main__":
    raise SystemExit(main())
