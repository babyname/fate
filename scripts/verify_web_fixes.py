"""Reproducible acceptance for web cache/detail fixes (BUG-004/005/007/008).

Starts an isolated loopback server process so cold vs cached generation timing
is reproducible on every run, then drives a real browser for DOM verification.
Evidence: tests/acceptance/v4.4.0/evidence/web-fixes.json and detail-fixed.png.
"""

import json
import socket
import subprocess
import sys
import tempfile
import time
import urllib.parse
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
EVIDENCE = ROOT / "tests/acceptance/v4.4.0/evidence"
BODY = {"surname": "李", "born": "1995/08/15 10:30", "sex": "boy", "poetry_mode": 0}


def free_port() -> int:
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def build_server() -> Path:
    binary = Path(tempfile.gettempdir()) / "fate-accept-server.exe"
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


def post(base: str, path: str, payload: dict) -> tuple[float, dict]:
    req = urllib.request.Request(
        base + path,
        data=json.dumps(payload, ensure_ascii=False).encode("utf-8"),
        method="POST",
        headers={"Content-Type": "application/json"},
    )
    started = time.monotonic()
    with urllib.request.urlopen(req, timeout=180) as resp:
        return round(time.monotonic() - started, 3), json.load(resp)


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
    base = f"http://127.0.0.1:{free_port()}"
    binary = build_server()
    proc = subprocess.Popen([str(binary), "-addr", base.removeprefix("http://"), "-no-browser"],
                            cwd=str(ROOT), stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    checks = []

    def check(name: str, ok: bool, detail: dict) -> None:
        checks.append({"name": name, "pass": bool(ok), "detail": detail})

    try:
        wait_ready(base, proc)
        t1, first = post(base, "/api/v1/generate", BODY)
        t2, second = post(base, "/api/v1/generate", BODY)
        check("first generation returns computing task immediately",
              first.get("cached") is False and first.get("state") == "computing" and t1 < 2,
              {"elapsed_s": t1, "cached": first.get("cached"), "task_id": first.get("task_id"),
               "state": first.get("state")})
        check("repeat generation reuses in-flight task",
              second.get("cached") is True and second.get("task_id") == first.get("task_id") and t2 < 1.0,
              {"elapsed_s": t2, "cached": second.get("cached"), "task_id": second.get("task_id")})
        t3, other = post(base, "/api/v1/generate", dict(BODY, poetry_mode=2))
        check("different request bypasses cache",
              other.get("cached") is False and other.get("task_id") != first.get("task_id"),
              {"elapsed_s": t3, "cached": other.get("cached"), "task_id": other.get("task_id")})

        tid = first["task_id"]
        done = wait_done(base, tid)
        check("completed generation yields full candidate table",
              done.get("total") == 10000 and done.get("batch", 0) >= 2,
              {"total": done.get("total"), "batch": done.get("batch")})
        page = get(base, f"/api/v1/names?task_id={tid}&page=1&size=20")
        names = page.get("names") or []
        check("names endpoint returns scored candidates", len(names) >= 20, {"count": len(names)})
        sample = names[0]
        zy = sample.get("zhou_yi") or {}
        zy_fields = ("ben_gua_name", "ben_gua_desc", "ben_gua_ji_xiong", "da_xiang",
                     "bian_gua_name", "bian_gua_desc", "bian_gua_ji_xiong",
                     "dong_yao_desc", "dong_yao_ci", "dong_yao_ji_xiong")
        missing = [k for k in zy_fields if not zy.get(k)]
        check("ZhouYi exposes primary/changed hexagram and moving-line text", not missing,
              {"name": sample.get("full_name"), "missing": missing,
               "ben_gua_name": zy.get("ben_gua_name"), "bian_gua_name": zy.get("bian_gua_name"),
               "dong_yao_desc": zy.get("dong_yao_desc"), "dong_yao_ci": (zy.get("dong_yao_ci") or "")[:80]})

        q = urllib.parse.urlencode({
            "task_id": tid,
            "char1": sample["char1"]["char"],
            "char2": sample["char2"]["char"],
        })
        detail = get(base, "/api/v1/name_detail?" + q)
        nr = detail.get("name_result") or {}
        check("name_detail matches ZhouYi fields",
              (nr.get("zhou_yi") or {}).get("dong_yao_ci") == zy.get("dong_yao_ci"),
              {"equal": (nr.get("zhou_yi") or {}).get("dong_yao_ci") == zy.get("dong_yao_ci")})
        origins = [c.get("poetry_origin") for c in (nr.get("char1") or {}, nr.get("char2") or {})
                   if c.get("poetry_origin")]
        check("poetry origin data is populated (BUG-004 fixed)",
              bool(origins) and all(all(o.get(k) for k in ("title", "author", "dynasty", "sentence"))
                                    for o in origins),
              {"has_poetry": nr.get("has_poetry"), "origins": origins})
        featured = get(base, f"/api/v1/names?task_id={tid}&page=1&size=7&start=0").get("names") or []
        catalogue = get(base, f"/api/v1/names?task_id={tid}&page=1&size=20&start=7").get("names") or []
        explore = get(base, f"/api/v1/explore?task_id={tid}&count=20").get("names") or []
        featured_names = {n["full_name"] for n in featured}
        catalogue_names = {n["full_name"] for n in catalogue}
        explore_names = {names[0]["surname"] + n["char1"] + n["char2"] for n in explore}
        check("featured, catalogue and explore are disjoint (BUG-006 fixed)",
              len(featured_names) == 7 and len(catalogue_names) == 20 and len(explore_names) == 20
              and not (featured_names & catalogue_names)
              and not (catalogue_names & explore_names)
              and not (featured_names & explore_names),
              {"featured": len(featured_names), "catalogue": len(catalogue_names),
               "explore": len(explore_names),
               "featured_catalogue_overlap": len(featured_names & catalogue_names),
               "catalogue_explore_overlap": len(catalogue_names & explore_names)})

        ui_script = ROOT / "scripts/verify_detail_ui.mjs"
        ui_ok = False
        ui_report: dict = {}
        if ui_script.is_file():
            ui_proc = subprocess.run(["node", str(ui_script), tid, base],
                                     cwd=str(ROOT), capture_output=True, text=True, timeout=120)
            ui_report = {"rc": ui_proc.returncode, "stdout": ui_proc.stdout.strip(),
                         "stderr": ui_proc.stderr.strip()[-600:]}
            try:
                ui_report["dom"] = json.loads(ui_proc.stdout.strip().splitlines()[-1])
                ui_ok = ui_proc.returncode == 0 and ui_report["dom"].get("passes") is True
            except (ValueError, IndexError):
                ui_ok = False
        check("real browser detail modal renders fixed layout", ui_ok, ui_report)
    finally:
        proc.terminate()
        try:
            proc.wait(timeout=5)
        except subprocess.TimeoutExpired:
            proc.kill()

    report = {
        "passes": all(c["pass"] for c in checks),
        "checks": checks,
        "evidence": {
            "web-fixes.json": "this file",
            "detail-fixed.png": "tests/acceptance/v4.4.0/evidence/detail-fixed.png",
        },
    }
    EVIDENCE.mkdir(parents=True, exist_ok=True)
    (EVIDENCE / "web-fixes.json").write_text(
        json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    for c in checks:
        print("PASS" if c["pass"] else "FAIL", c["name"])
    return 0 if report["passes"] else 1


if __name__ == "__main__":
    raise SystemExit(main())
