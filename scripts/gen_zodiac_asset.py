#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Generate and verify the versioned zodiac taboo asset from repository-owned data.

Sources (both inside this repository, no external copyright assumptions):
  - git history commit effe4f1:zodiac.go  (12 zodiac taboo glyph sets)
  - docs/zodiac_shu.md                    (rat favored/taboo glyph lists by stroke)

Use --check to verify that the committed asset and manifest match the generator
without modifying files.
"""
from __future__ import annotations

import hashlib
import json
import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
OUT_DIR = ROOT / "asset" / "zodiac"
ASSET = OUT_DIR / "zodiac-taboo.json"
MANIFEST = OUT_DIR / "MANIFEST.json"
SOURCE_COMMIT = "effe4f10679b0d02fecc4d8da869f2b6c69e1277"
ASSET_VERSION = "zodiac-taboo-1"

BRANCHES = {
    "Rat": ("子", "鼠"),
    "Cow": ("丑", "牛"),
    "Tiger": ("寅", "虎"),
    "Rabbit": ("卯", "兔"),
    "Dragon": ("辰", "龙"),
    "Snake": ("巳", "蛇"),
    "Horse": ("午", "马"),
    "Sheep": ("未", "羊"),
    "Monkey": ("申", "猴"),
    "Chicken": ("酉", "鸡"),
    "Dog": ("戌", "狗"),
    "Pig": ("亥", "猪"),
}
CJK = re.compile(r"[\u3400-\u9fff]")


def glyphs(text: str) -> str:
    return "".join(sorted(set(CJK.findall(text))))


def historical_taboo() -> dict[str, str]:
    src = subprocess.check_output(
        ["git", "show", f"{SOURCE_COMMIT}:zodiac.go"],
        cwd=ROOT, text=True, encoding="utf-8")
    result: dict[str, str] = {}
    for name, body in re.findall(r"Zodiac(\w+):\s*\{(.*?)\n\s*\},", src, re.S):
        m = re.search(r"Ji:\s*`([^`]*)`", body)
        if m:
            result[name] = glyphs(m.group(1))
    return result


def rat_document_lists() -> tuple[str, str]:
    doc = (ROOT / "docs" / "zodiac_shu.md").read_text(encoding="utf-8")
    xi = "".join(re.findall(r"^鼠喜\s*\d+划\s*\n(.+)$", doc, re.M))
    ji = "".join(re.findall(r"^鼠忌\s*\d+划\s*\n(.+)$", doc, re.M))
    return glyphs(xi), glyphs(ji)


def build() -> tuple[bytes, bytes]:
    hist = historical_taboo()
    if set(hist) != set(BRANCHES):
        raise RuntimeError(f"historical zodiac coverage mismatch: {sorted(set(BRANCHES) - set(hist))}")
    rat_xi, rat_ji = rat_document_lists()
    records = []
    for name, (branch, zodiac) in BRANCHES.items():
        taboo = hist[name]
        favored = ""
        sources = [f"git:{SOURCE_COMMIT}:zodiac.go"]
        if name == "Rat":
            taboo = glyphs(taboo + rat_ji)
            favored = rat_xi
            sources.append("docs/zodiac_shu.md")
        records.append({
            "branch": branch,
            "zodiac": zodiac,
            "taboo_glyphs": taboo,
            "favored_glyphs": favored,
            "favored_covered": bool(favored),
            "source": ";".join(sources),
        })
    raw = (json.dumps(records, ensure_ascii=False, indent=2) + "\n").encode("utf-8")
    manifest = {
        "asset_version": ASSET_VERSION,
        "record_count": len(records),
        "sha256": hashlib.sha256(raw).hexdigest(),
        "field_floors": {
            "branch": 1.0,
            "zodiac": 1.0,
            "taboo_glyphs": 1.0,
            "source": 1.0,
        },
    }
    man = (json.dumps(manifest, ensure_ascii=False, indent=2) + "\n").encode("utf-8")
    return raw, man


def main() -> int:
    raw, man = build()
    if "--check" in sys.argv:
        ok = ASSET.is_file() and MANIFEST.is_file() and ASSET.read_bytes() == raw and MANIFEST.read_bytes() == man
        print(json.dumps({"passes": ok, "asset_version": ASSET_VERSION,
                          "record_count": len(json.loads(raw)),
                          "sha256": hashlib.sha256(raw).hexdigest()}, ensure_ascii=False, indent=2))
        return 0 if ok else 1
    OUT_DIR.mkdir(parents=True, exist_ok=True)
    ASSET.write_bytes(raw)
    MANIFEST.write_bytes(man)
    print(json.dumps({"written": True, "asset_version": ASSET_VERSION,
                      "record_count": len(json.loads(raw)),
                      "sha256": hashlib.sha256(raw).hexdigest(),
                      "favored_covered": [r["zodiac"] for r in json.loads(raw) if r["favored_covered"]]},
                     ensure_ascii=False, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
