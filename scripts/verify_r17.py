#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Reproducible acceptance for R-17 (zodiac taboo asset, score granularity,
stable ordering and full命理 reference display).

Evidence: tests/acceptance/v4.4.0/evidence/r17-acceptance.json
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


def build_server() -> Path:
    binary = Path(tempfile.gettempdir()) / "fate-r17-server.exe"
    subprocess.run(["go", "build", "-o", str(binary), "./cmd/server"],
                   cwd=str(ROOT), check=True, capture_output=True, text=True)
    return binary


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


def wait_done(base: str, task_id: str, timeout: float = 180) -> dict:
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        status = get(base, f"/api/v1/status?task_id={task_id}")
        if status.get("state") == "done":
            return status
        if status.get("state") == "failed":
            raise RuntimeError(status.get("error") or "generation failed")
        time.sleep(0.2)
    raise TimeoutError("generation did not finish")


def main() -> int:
    EV.mkdir(parents=True, exist_ok=True)
    checks = []

    def check(name: str, ok: bool, detail: dict) -> None:
        checks.append({"name": name, "pass": bool(ok), "detail": detail})

    asset = subprocess.run([sys.executable, "scripts/gen_zodiac_asset.py", "--check"],
                           cwd=str(ROOT), capture_output=True, text=True)
    try:
        a_report = json.loads(asset.stdout)
    except ValueError:
        a_report = {}
    check("zodiac asset reproducible and checksummed",
          asset.returncode == 0 and a_report.get("passes") is True
          and a_report.get("record_count") == 12
          and a_report.get("sha256") == "6ee6f1513481d11c7f47c3e6a076ccaddefe6b8872c013901f9ffae29e1e6cda",
          a_report)

    base = f"http://127.0.0.1:{free_port()}"
    binary = build_server()
    proc = subprocess.Popen([str(binary), "-addr", base.removeprefix("http://"), "-no-browser"],
                            cwd=str(ROOT), stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        wait_ready(base, proc)
        first = post(base, "/api/v1/generate", BODY)
        second = post(base, "/api/v1/generate", BODY)
        tid = first["task_id"]
        wait_done(base, tid)
        check("repeat request hits deterministic cache",
              first.get("cached") is False and second.get("cached") is True
              and first.get("task_id") == second.get("task_id"),
              {"first": first.get("task_id"), "cached_second": second.get("cached")})

        p1 = get(base, f"/api/v1/names?task_id={tid}&page=1&size=100")
        p2 = get(base, f"/api/v1/names?task_id={tid}&page=1&size=100")
        names = p1.get("names") or []
        distinct = {n["score"] for n in names}
        two_decimals = sum(1 for n in names if round(n["score"] * 100) % 10 != 0)
        check("score granularity eliminates flat top-100 tie",
              len(names) == 100 and len(distinct) >= 20 and two_decimals >= 10,
              {"distinct_scores": len(distinct), "non_tenth_scores": two_decimals,
               "first": names[0]["score"], "last": names[-1]["score"]})
        check("paged results are byte-identical across reads", p1 == p2,
              {"equal": p1 == p2})

        sample = names[0]
        q = urllib.parse.urlencode({
            "task_id": tid, "char1": sample["char1"]["char"], "char2": sample["char2"]["char"],
        })
        detail = get(base, "/api/v1/name_detail?" + q)
        nr = detail.get("name_result") or {}
        wx = nr.get("wu_xing") or {}
        zs = nr.get("zodiac") or {}
        wx_fields = ("xi", "ji", "ri_zhu_qiang_ruo", "tiao_hou_shen",
                     "yong_shen", "chou_shen", "geju_name", "analysis")
        check("all命理 reference fields exposed",
              all(k in wx for k in wx_fields) and bool(wx.get("ri_zhu_qiang_ruo"))
              and bool(wx.get("tiao_hou_shen")),
              {k: wx.get(k) for k in wx_fields})
        check("zodiac taboo section matches asset version",
              zs.get("asset_version") == "zodiac-taboo-1"
              and isinstance(zs.get("favored_chars"), list)
              and isinstance(zs.get("taboo_chars"), list)
              and zs.get("branch") == "亥",
              zs)

        js = sorted((ROOT / "resources/static/js").glob("index.*.js"))
        bundle = js[0].read_text(encoding="utf-8") if js else ""
        check("static bundle contains R-17 UI copy",
              ("生肖与星座" in bundle) and ("星座分析仅作文化参考" in bundle)
              and ("仇神（参考）" in bundle) and ("日主强弱" in bundle),
              {"bundle": js[0].name if js else "none"})

        ui = subprocess.run(["node", "scripts/verify_detail_ui.mjs", tid, base],
                            cwd=str(ROOT), capture_output=True, text=True, timeout=120)
        try:
            dom = json.loads(ui.stdout.strip().splitlines()[-1])
        except (ValueError, IndexError):
            dom = {}
        check("real browser renders full reference, zodiac taboo and 2-decimal scores",
              ui.returncode == 0 and dom.get("passes") is True,
              {"rc": ui.returncode, "checks": dom.get("checks"), "dom": dom.get("dom"),
               "stderr": ui.stderr[-300:]})
    finally:
        proc.terminate()
        try:
            proc.wait(timeout=5)
        except subprocess.TimeoutExpired:
            proc.kill()

    report = {"passes": all(c["pass"] for c in checks), "checks": checks}
    (EV / "r17-acceptance.json").write_text(
        json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    for c in checks:
        print("PASS" if c["pass"] else "FAIL", c["name"])
    return 0 if report["passes"] else 1


if __name__ == "__main__":
    raise SystemExit(main())
