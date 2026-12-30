#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Reproducible acceptance for the three reported web defects.

1. First generation is asynchronous with an immediate first preview batch and
   progressive insertion (no blocking 15-45s spinner).
2. 精选好名 / 更多推荐 / 候选名册 are disjoint; the unified catalogue covers
   all 9993 remaining ranks with poetry filtering and page-based pagination.
3. Same-name lookup official links are direct service pages and verified in
   both HTTP and a real browser.

Evidence: tests/acceptance/v4.4.0/evidence/three-fixes-acceptance.json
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


def post(base: str, path: str, payload: dict) -> tuple[float, dict]:
    req = urllib.request.Request(
        base + path,
        data=json.dumps(payload, ensure_ascii=False).encode("utf-8"),
        method="POST",
        headers={"Content-Type": "application/json"},
    )
    started = time.monotonic()
    with urllib.request.urlopen(req, timeout=30) as resp:
        return round(time.monotonic() - started, 3), json.load(resp)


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

    binary = Path(tempfile.gettempdir()) / "fate-three-fixes-server.exe"
    subprocess.run(["go", "build", "-o", str(binary), "./cmd/server"],
                   cwd=str(ROOT), check=True, capture_output=True, text=True)
    base = f"http://127.0.0.1:{free_port()}"
    proc = subprocess.Popen(
        [str(binary), "-addr", base.removeprefix("http://"), "-no-browser"],
        cwd=str(ROOT), stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
    )
    try:
        wait_ready(base, proc)
        t0 = time.monotonic()
        gen_s, first = post(base, "/api/v1/generate", BODY)
        tid = first["task_id"]
        check("async generate returns computing task immediately",
              gen_s < 2.0 and first.get("state") == "computing" and first.get("cached") is False,
              {"elapsed_s": gen_s, "state": first.get("state"), "task_id": tid})

        dup_s, dup = post(base, "/api/v1/generate", BODY)
        check("duplicate in-flight request reuses the same task",
              dup.get("cached") is True and dup.get("task_id") == tid and dup_s < 1.0,
              {"elapsed_s": dup_s, "cached": dup.get("cached"), "task_id": dup.get("task_id")})

        first_preview = None
        preview_counts: list[int] = []
        done_at = None
        deadline = time.monotonic() + 120
        while time.monotonic() < deadline:
            status = get(base, f"/api/v1/status?task_id={tid}")
            if status.get("state") == "failed":
                raise RuntimeError(status.get("error") or "generation failed")
            if status.get("ready") and first_preview is None:
                res = get(base, f"/api/v1/result?task_id={tid}")
                first_preview = {
                    "elapsed_s": round(time.monotonic() - t0, 3),
                    "batch": status.get("batch"),
                    "total": status.get("total"),
                    "names": len(res.get("top_names") or []),
                }
            if status.get("ready"):
                res = get(base, f"/api/v1/result?task_id={tid}")
                count = len(res.get("top_names") or [])
                if not preview_counts or preview_counts[-1] != count:
                    preview_counts.append(count)
            if status.get("state") == "done":
                done_at = round(time.monotonic() - t0, 3)
                break
            time.sleep(0.15)
        check("first preview batch arrives before full completion",
              first_preview is not None and first_preview["elapsed_s"] < done_at
              and first_preview["names"] > 0 and done_at is not None,
              {"first_preview": first_preview, "done_s": done_at, "preview_counts": preview_counts})
        check("generation completes with full 10000-candidate table",
              done_at is not None and get(base, f"/api/v1/status?task_id={tid}").get("total") == 10000,
              {"done_s": done_at})

        featured = get(base, f"/api/v1/names?task_id={tid}&page=1&size=7&start=0")
        catalogue = get(base, f"/api/v1/names?task_id={tid}&page=1&size=20&start=7")
        explore1 = get(base, f"/api/v1/explore?task_id={tid}&count=20")
        explore2 = get(base, f"/api/v1/explore?task_id={tid}&count=20")
        explore3 = get(base, f"/api/v1/explore?task_id={tid}&count=20&offset=20")
        f_names = {n["full_name"] for n in featured["names"]}
        c_names = {n["full_name"] for n in catalogue["names"]}
        e1 = [f"{n['char1']}{n['char2']}" for n in explore1["names"]]
        e2 = [f"{n['char1']}{n['char2']}" for n in explore2["names"]]
        e3 = [f"{n['char1']}{n['char2']}" for n in explore3["names"]]
        surname = featured["names"][0]["surname"]
        e_full = {surname + x for x in e1}
        check("catalogue excludes featured names and starts at rank 8",
              len(f_names) == 7 and len(c_names) == 20 and not (f_names & c_names)
              and featured["names"][0]["rank"] == 1
              and catalogue["names"][0]["rank"] == 8
              and catalogue["total"] == 9993,
              {"featured_count": len(f_names), "catalogue_total": catalogue["total"],
               "first_catalogue_rank": catalogue["names"][0]["rank"],
               "overlap": len(f_names & c_names)})
        last_page = get(base, f"/api/v1/names?task_id={tid}&page=50&size=200&start=7")
        poetry = get(base, f"/api/v1/names?task_id={tid}&page=1&size=20&start=7&has_poetry=true")
        check("unified catalogue pages through all 9993 ranks and filters by poetry",
              len(last_page["names"]) == 193 and last_page["page"] == 50
              and poetry["total"] > 0 and poetry["total"] < 9993
              and all(n["char1"]["has_poetry"] or n["char2"]["has_poetry"] for n in poetry["names"]),
              {"last_page_count": len(last_page["names"]), "last_page": last_page["page"],
               "poetry_total": poetry["total"], "poetry_sample": len(poetry["names"])})
        check("explore pool is disjoint, idempotent and paginated",
              explore1["total"] == 9000 and len(e1) == 20 and e1 == e2
              and not (e_full & c_names) and not (e_full & f_names)
              and len(e1 + e3) == 40 and len(set(e1 + e3)) == 40,
              {"explore_total": explore1["total"], "idempotent": e1 == e2,
               "overlap_catalogue": len(e_full & c_names),
               "overlap_featured": len(e_full & f_names),
               "distinct_two_pages": len(set(e1 + e3))})
        check("explore exhausted returns JSON array",
              get(base, f"/api/v1/explore?task_id={tid}&count=20&offset=9000")["names"] == [],
              {"offset": 9000, "names": []})

        # Fresh task so the browser observes the computing state and first batch.
        _, ui_first = post(base, "/api/v1/generate", dict(BODY, surname="张"))
        env = dict(os.environ, FATE_BASE=base)
        ui = subprocess.run(
            ["node", "scripts/verify_three_fixes_ui.mjs", ui_first["task_id"],
             "tests/acceptance/v4.4.0/evidence/three-fixes-ui.json",
             "tests/acceptance/v4.4.0/evidence"],
            cwd=str(ROOT), env=env, capture_output=True, text=True, timeout=180,
        )
        ui_path = EV / "three-fixes-ui.json"
        ui_report = json.loads(ui_path.read_text(encoding="utf-8")) if ui_path.is_file() else {}
        check("real browser renders progress, progressive results and single catalogue",
              ui.returncode == 0 and ui_report.get("passes") is True,
              {"rc": ui.returncode, "report": ui_report, "stderr": ui.stderr[-400:]})

        links = subprocess.run(
            [sys.executable, "scripts/check_same_name_links.py",
             "--out", "tests/acceptance/v4.4.0/evidence/same-name-links-probe.json"],
            cwd=str(ROOT), capture_output=True, text=True, timeout=240,
        )
        try:
            link_report = json.loads(links.stdout)
        except ValueError:
            link_report = {}
        check("all same-name official links pass HTTP and real-browser probes",
              links.returncode == 0 and link_report.get("passes") is True
              and len(link_report.get("links", [])) >= 5
              and all(r.get("browser_pass") is True for r in link_report.get("links", [])),
              {"rc": links.returncode, "links": [
                  {"url": r.get("url"), "http": r.get("status"),
                   "browser": r.get("browser_pass"), "title": r.get("browser_title")}
                  for r in link_report.get("links", [])],
               "stderr": links.stderr[-600:]})
    finally:
        proc.terminate()
        try:
            proc.wait(timeout=5)
        except subprocess.TimeoutExpired:
            proc.kill()

    report = {"passes": all(c["pass"] for c in checks), "checks": checks}
    path = EV / "three-fixes-acceptance.json"
    path.write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    for c in checks:
        print(f"{'PASS' if c['pass'] else 'FAIL'} {c['name']}")
    print(json.dumps(report, ensure_ascii=False, indent=2))
    return 0 if report["passes"] else 1


if __name__ == "__main__":
    sys.exit(main())
