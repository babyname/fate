#!/usr/bin/env python3
"""Acceptance check for every external same-name lookup link.

Reads the single source of truth (web/src/lib/same-name.ts and
web/src/components/naming/SameNameLookup.tsx), performs real HTTP GET
requests with a browser user-agent, and records status, body size, elapsed
time and required content keywords. Any unreachable, unusable or oversized
link fails with a non-zero exit code.
"""
import argparse
import json
import re
import subprocess
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
TS = ROOT / "web/src/lib/same-name.ts"
TSX = ROOT / "web/src/components/naming/SameNameLookup.tsx"
UA = ("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 "
      "(KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
TIMEOUT = 12
MAX_BYTES = 2 * 1024 * 1024  # 2 MiB: a browser landing page must not be a huge download.
# Keyword checks for JS-rendered portals are enforced by the real-browser probe
# (scripts/probe_same_name_browser.mjs), not by the raw HTTP HTML body.
KEYWORDS = {
    "ywtb.mps.gov.cn": (),
    "wsgaj.chutianyun.gov.cn": (),
    "ythpt.jsga.gov.cn": ("同名查询",),
    "msjw.gat.shandong.gov.cn": ("重名查询",),
    "www.ris.gov.tw": ("姓名統計", "全國姓名統計分析"),
}


def extract_links() -> list[dict]:
    src = TS.read_text(encoding="utf-8") + "\n" + TSX.read_text(encoding="utf-8")
    urls = re.findall(r"https://[A-Za-z0-9._~:/?#\[\]@!$&'()*+,;=%-]+", src)
    seen, out = set(), []
    for url in urls:
        url = url.rstrip("'\"`,);")
        if url in seen:
            continue
        seen.add(url)
        out.append(url)
    return out


def probe(url: str, attempts: int = 3) -> dict:
    host = urllib.parse.urlparse(url).netloc
    want = KEYWORDS.get(host, ())
    started = time.monotonic()
    row = {"url": url, "host": host, "status": None, "bytes": 0,
           "elapsed_s": 0.0, "keywords": list(want), "keyword_hits": [],
           "attempts": 0, "pass": False, "error": ""}
    for attempt in range(1, attempts + 1):
        row["attempts"] = attempt
        row["error"] = ""
        try:
            req = urllib.request.Request(url, headers={"User-Agent": UA})
            with urllib.request.urlopen(req, timeout=TIMEOUT) as resp:
                row["status"] = resp.status
                chunks, total = [], 0
                while True:
                    chunk = resp.read(65536)
                    if not chunk:
                        break
                    total += len(chunk)
                    if total > MAX_BYTES:
                        row["error"] = f"body exceeds {MAX_BYTES} bytes (too large for a lookup landing page)"
                        break
                    chunks.append(chunk)
                body = b"".join(chunks).decode("utf-8", "replace")
                row["bytes"] = total
                row["keyword_hits"] = [k for k in want if k in body]
                ok = (row["status"] == 200 and not row["error"]
                      and (not want or len(row["keyword_hits"]) == len(want)))
                row["pass"] = ok
                if not ok and not row["error"]:
                    row["error"] = "status or required content keywords mismatch"
        except Exception as exc:  # noqa: BLE001 - record the real transport error
            row["error"] = f"{type(exc).__name__}: {exc}"
        if row["pass"]:
            break
        time.sleep(0.5)
    row["elapsed_s"] = round(time.monotonic() - started, 3)
    return row


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", default="tests/acceptance/v4.4.0/evidence/same-name-links.json")
    args = ap.parse_args()
    rows = [probe(u) for u in extract_links()]

    # HTTP 200 does not prove Chrome can open the page (ERR_CONNECTION_CLOSED,
    # TLS/ALPN mismatch, JS error pages). Require a real-browser probe as well.
    browser_out = ROOT / "tests/acceptance/v4.4.0/evidence/same-name-browser-probe.json"
    browser = subprocess.run(
        ["node", "scripts/probe_same_name_browser.mjs", str(browser_out)],
        cwd=ROOT, capture_output=True, text=True, timeout=180,
    )
    print(browser.stdout.strip(), file=sys.stderr)
    if browser.returncode != 0 or not browser_out.is_file():
        print(f"real-browser link probe failed: {browser.stderr.strip()}", file=sys.stderr)
        browser_rows = []
    else:
        browser_rows = json.loads(browser_out.read_text(encoding="utf-8")).get("links", [])
    by_url = {r["url"]: r for r in browser_rows}
    for r in rows:
        br = by_url.get(r["url"])
        r["browser_pass"] = bool(br and br.get("pass"))
        r["browser_title"] = br.get("title", "") if br else ""
        r["browser_error_page"] = br.get("errorPage", True) if br else True
        r["pass"] = r["pass"] and r["browser_pass"]

    report = {"passes": bool(rows) and all(r["pass"] for r in rows),
              "timeout_s": TIMEOUT, "max_bytes": MAX_BYTES, "links": rows,
              "browser_probe": str(browser_out.relative_to(ROOT))}
    out = ROOT / args.out
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    for r in rows:
        print(f"{'PASS' if r['pass'] else 'FAIL'} {r['status']} {r['bytes']}B "
              f"{r['elapsed_s']}s http={r['browser_pass']} {r['url']} {r['error']}", file=sys.stderr)
    print(json.dumps(report, ensure_ascii=False))
    return 0 if report["passes"] else 1


if __name__ == "__main__":
    sys.exit(main())
