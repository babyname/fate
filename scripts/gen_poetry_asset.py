#!/usr/bin/env python3
"""Generate the versioned, read-only poetry-origin asset from repository history.

Source: data/poetry/poem_entries.json at SOURCE_COMMIT (chinese-poetry, MIT).
The asset is deterministic; --check verifies the committed files match.
"""
import argparse
import hashlib
import json
import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SOURCE_COMMIT = "920837be6c68254c0aa97af0339a64c611785da6"
SOURCE_PATH = "data/poetry/poem_entries.json"
ASSET_VERSION = "poetry-origin-1"
ASSET_DIR = ROOT / "asset" / "poetry"
DATA_FILE = ASSET_DIR / "poetry-origin.json"
MANIFEST_FILE = ASSET_DIR / "MANIFEST.json"

SENTENCE_SPLIT = re.compile(r"[，。！？；：、\n\r]+")
PUNCT = re.compile(r"[\s，。！？；：、（）()《》「」『』\"'·…—\-0-9A-Za-z]")


def read_source() -> list[dict]:
    blob = subprocess.check_output(
        ["git", "show", f"{SOURCE_COMMIT}:{SOURCE_PATH}"], cwd=ROOT
    )
    return json.loads(blob)


def lexicon_chars() -> set[str]:
    data = json.loads((ROOT / "resources" / "character.json").read_text(encoding="utf-8"))
    return {entry["char"] for entry in data if isinstance(entry, dict) and entry.get("char")}


def build() -> tuple[bytes, bytes]:
    poems = read_source()
    chars = lexicon_chars()
    best: dict[str, dict] = {}

    for poem in poems:
        title = (poem.get("Title") or "").strip()
        author = (poem.get("Author") or "").strip()
        dynasty = (poem.get("Dynasty") or "").strip()
        kind = (poem.get("Type") or "").strip()
        if not title or not author:
            continue
        for raw in SENTENCE_SPLIT.split(poem.get("Content") or ""):
            sentence = PUNCT.sub("", raw)
            if len(sentence) < 4 or len(sentence) > 40:
                continue
            for glyph in set(sentence):
                if glyph not in chars or glyph in best:
                    continue
                # Prefer concise, complete classical lines.
                best[glyph] = {
                    "title": title,
                    "author": author,
                    "dynasty": dynasty,
                    "sentence": raw.strip(),
                    "type": kind,
                }

    records = [
        {"char": glyph, "source": "chinese-poetry (MIT)", **best[glyph]}
        for glyph in sorted(best)
    ]
    data = (json.dumps(records, ensure_ascii=False, separators=(",", ":")) + "\n").encode("utf-8")
    manifest = {
        "asset_version": ASSET_VERSION,
        "record_count": len(records),
        "sha256": hashlib.sha256(data).hexdigest(),
        "field_floors": {
            "char": 1.0,
            "title": 1.0,
            "author": 1.0,
            "dynasty": 1.0,
            "sentence": 1.0,
            "source": 1.0,
        },
    }
    return data, (json.dumps(manifest, ensure_ascii=False, indent=2) + "\n").encode("utf-8")


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--check", action="store_true", help="verify committed asset reproducibility")
    args = parser.parse_args()
    data, manifest = build()
    if args.check:
        ok = DATA_FILE.read_bytes() == data and MANIFEST_FILE.read_bytes() == manifest
        print(f"check {'PASS' if ok else 'FAIL'} record_count={len(json.loads(data))} "
              f"sha256={hashlib.sha256(data).hexdigest()}")
        return 0 if ok else 1
    ASSET_DIR.mkdir(parents=True, exist_ok=True)
    DATA_FILE.write_bytes(data)
    MANIFEST_FILE.write_bytes(manifest)
    print(f"generated record_count={len(json.loads(data))} "
          f"bytes={len(data)} sha256={hashlib.sha256(data).hexdigest()}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
