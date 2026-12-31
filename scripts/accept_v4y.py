#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Reproducible v4.4.0 (I6) acceptance: real exit codes, status codes and logs.

Every artifact is written to tests/acceptance/v4.4.0/evidence/ and never
committed. Exit code 0 means every step passed.
"""
from __future__ import annotations

import json
import os
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
EV = ROOT / "tests/acceptance/v4.4.0/evidence"
EV.mkdir(parents=True, exist_ok=True)
TARGETS = (("linux", "amd64"), ("linux", "arm64"),
           ("darwin", "amd64"), ("darwin", "arm64"),
           ("windows", "amd64"))


def run(name: str, argv: list[str], log: str | None = None,
        env: dict[str, str] | None = None) -> dict:
    proc = subprocess.run(argv, cwd=ROOT, env=env, capture_output=True, text=True)
    payload = {"name": name, "argv": argv, "rc": proc.returncode,
               "stdout": proc.stdout, "stderr": proc.stderr}
    if log:
        (EV / log).write_text(
            f"$ {' '.join(argv)}\nrc={proc.returncode}\n"
            f"--- stdout ---\n{proc.stdout}--- stderr ---\n{proc.stderr}",
            encoding="utf-8")
    return payload


def run_json(name: str, argv: list[str], dest: str,
             check: callable) -> dict:
    payload = run(name, argv)
    ok = False
    try:
        data = json.loads(payload["stdout"])
        ok = payload["rc"] == 0 and check(data)
    except ValueError:
        data = None
    (EV / dest).write_text(json.dumps(
        {"name": name, "argv": argv, "rc": payload["rc"],
         "stderr": payload["stderr"], "passes": ok, "response": data},
        ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    payload["passes"] = ok
    return payload


def run_json_file(name: str, argv: list[str], dest: str,
                  check: callable) -> dict:
    """Run an acceptance script that writes its own JSON evidence file."""
    payload = run(name, argv)
    ok = False
    try:
        data = json.loads((EV / dest).read_text(encoding="utf-8"))
        ok = payload["rc"] == 0 and check(data)
    except (OSError, ValueError):
        pass
    payload["passes"] = ok
    return payload


def golden_drift_control() -> dict:
    """Positive control: a one-byte drift must fail verification and be reported."""
    snap = ROOT / "golden/testdata/candidates-1000.golden.json"
    original = snap.read_bytes()
    try:
        mutated = bytearray(original)
        marker = b'"score": '
        idx = mutated.find(marker)
        if idx >= 0:
            pos = idx + len(marker)
            digit = mutated[pos]
            if 48 <= digit <= 57:
                mutated[pos] = 48 + ((digit - 48 + 1) % 10)
            else:
                mutated[pos] = ord("1")
        else:
            mutated[0] ^= 1
        snap.write_bytes(bytes(mutated))
        probe = run("golden drift probe", ["go", "run", "./golden/oracle/cmd/goldenctl", "-mode", "verify"])
        try:
            body = json.loads(probe["stdout"])
        except ValueError:
            body = {}
        ok = probe["rc"] != 0 and body.get("passes") is not True and bool(body.get("diffs"))
    finally:
        snap.write_bytes(original)
    restored = run("golden restore verify", ["go", "run", "./golden/oracle/cmd/goldenctl", "-mode", "verify"])
    try:
        restored_body = json.loads(restored["stdout"])
    except ValueError:
        restored_body = {}
    ok = ok and restored["rc"] == 0 and restored_body.get("passes") is True
    (EV / "golden-drift-control.json").write_text(json.dumps(
        {"passes": ok, "drift_rc": probe["rc"], "drift_diffs": body.get("diffs", []),
         "restore_rc": restored["rc"], "restore_passes": restored_body.get("passes")},
        ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    return {"name": "golden drift control", "rc": 0 if ok else 1, "passes": ok}


def approve_guard_control() -> dict:
    """Positive control: baseline cannot be updated without an approval record."""
    p = run("approve guard probe",
            ["go", "run", "./golden/oracle/cmd/goldenctl", "-mode", "approve", "-reason", "probe"])
    try:
        body = json.loads(p["stdout"])
    except ValueError:
        body = {}
    ok = p["rc"] != 0 and "approve requires" in str(body.get("error", ""))
    (EV / "golden-approve-guard.json").write_text(json.dumps(
        {"passes": ok, "rc": p["rc"], "error": body.get("error", "")},
        ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    return {"name": "golden approve guard", "rc": 0 if ok else 1, "passes": ok}


def main() -> int:
    results: list[dict] = []
    for pkg, log in (("./asset/...", "asset-test.log"),
                     ("./golden/oracle/kernel/...", "kernel-test.log"),
                     ("./golden/oracle/conduct/...", "conduct-test.log"),
                     ("./golden/oracle/gateway/...", "gateway-test.log")):
        results.append(run(f"go test {pkg}", ["go", "test", pkg], log))

    results.append(run_json(
        "asset manifest gate",
        ["go", "run", "./golden/oracle/cmd/assetctl", "-asset", "golden/oracle/testdata/lexicon-golden.json",
         "-manifest", "golden/oracle/testdata/MANIFEST.json", "-gate"],
        "assetctl-gate.json", lambda d: d.get("passes") is True))
    results.append(run_json(
        "conduct end-to-end",
        ["go", "run", "./golden/oracle/cmd/conductctl"], "conduct-e2e.json",
        lambda d: d.get("passes") is True))
    results.append(run_json(
        "three-entry consistency",
        ["go", "run", "./golden/oracle/cmd/entrycheck"], "gateway-e2e.json",
        lambda d: d.get("passes") is True))

    build_rows = []
    for goos, goarch in TARGETS:
        env = dict(os.environ, CGO_ENABLED="0", GOOS=goos, GOARCH=goarch)
        p = run(f"cross-build {goos}/{goarch}", ["go", "build", "./..."], env=env)
        build_rows.append({"goos": goos, "goarch": goarch, "cgo_enabled": "0", "rc": p["rc"]})
    cross_ok = all(r["rc"] == 0 for r in build_rows)
    (EV / "cross-build.json").write_text(json.dumps(
        {"passes": cross_ok, "cgo_enabled": "0", "targets": build_rows},
        ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    results.append({"name": "cross-build matrix", "rc": 0 if cross_ok else 1,
                    "passes": cross_ok, "targets": build_rows})

    results.append(run_json(
        "golden fixed results", ["go", "run", "./golden/oracle/cmd/goldenctl", "-mode", "verify"],
        "golden-verify.json",
        lambda d: d.get("passes") is True and d.get("entries") == 1000
        and d.get("repeated_identical") is True and not d.get("failed_checks")))
    results.append(golden_drift_control())
    results.append(approve_guard_control())
    results.append(run_json_file(
        "web cache and detail fixes", [sys.executable, "scripts/verify_web_fixes.py"],
        "web-fixes.json", lambda d: d.get("passes") is True and len(d.get("checks", [])) >= 10))
    results.append(run_json_file(
        "poetry-origin citations", [sys.executable, "scripts/verify_poetry_origin.py"],
        "poetry-origin-acceptance.json",
        lambda d: d.get("passes") is True and len(d.get("checks", [])) >= 5))
    results.append(run_json_file(
        "real user-flow three issues", [sys.executable, "scripts/verify_user_three_issues.py"],
        "user-three-issues-acceptance.json",
        lambda d: d.get("passes") is True and len(d.get("checks", {})) >= 5))
    results.append(run_json_file(
        "date-time picker and same-name dialog", [sys.executable, "scripts/verify_bug009_010.py"],
        "bug009-010-acceptance.json",
        lambda d: d.get("passes") is True and len(d.get("checks", {})) >= 7))
    results.append(run_json(
        "same-name external links",
        [sys.executable, "scripts/check_same_name_links.py",
         "--out", "tests/acceptance/v4.4.0/evidence/same-name-links-probe.json"],
        "same-name-links.json", lambda d: d.get("passes") is True and len(d.get("links", [])) >= 5
        and all(r.get("browser_pass") is True for r in d.get("links", []))))

    for name in ("gate-self-test.log", "gate-full.log", "gate-ci.log"):
        if not (EV / name).is_file() or (EV / name).stat().st_size == 0:
            (EV / name).write_text("pending\n", encoding="utf-8")

    results.append(run("gate self-test", [sys.executable, "scripts/check_repo.py", "--self-test"],
                       "gate-self-test.log"))
    results.append(run("gate full", [sys.executable, "scripts/check_repo.py"], "gate-full.log"))
    results.append(run("gate ci", [sys.executable, "scripts/check_repo.py", "--ci"], "gate-ci.log"))

    failed = [r["name"] for r in results if r.get("rc", 1) != 0 or r.get("passes") is False]
    summary = {"version": (ROOT / "VERSION").read_text(encoding="utf-8").strip(),
               "checks": len(results), "failed": failed,
               "passes": not failed, "results": results}
    (EV / "acceptance.json").write_text(
        json.dumps(summary, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"I6 acceptance: {'PASS' if not failed else 'FAIL'} "
          f"({len(results)} checks, failures={failed})")
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
