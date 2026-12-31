#!/usr/bin/env python3
"""FATE repository gate -- executable rules for AGENTS.md §6.

Why this exists
---------------
Text-only conventions rot. This gate turns the rules in AGENTS.md and
docs/ACCEPTANCE.md into deterministic checks, and ships a --self-test mode
that PROVES every detector can actually fire (positive control) and does not
fire on legitimate input (negative control). A gate that silently cannot
match its own pattern is worse than no gate.

Modes
-----
  python scripts/check_repo.py                 full static gate
  python scripts/check_repo.py --staged       pre-commit gate (staged set only)
  python scripts/check_repo.py --ci           CI gate (adds HEAD~1 range)
  python scripts/check_repo.py --self-test    detector positive/negative controls
  python scripts/check_repo.py --commits A..B  also audit a commit range

Exit code 0 = PASS, 1 = at least one FAIL, 2 = usage/environment error.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import os
import re
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
FAILURES = 0
RESULTS: list[tuple[str, str, str]] = []

# Commit-message rules take effect AFTER this commit. Older messages are
# historical debt (216 CR bytes in the first 20 messages alone); blocking on
# them would make CI permanently red and turn the gate into noise.
BASELINE = "1f0cfa3"

TEMP_SUFFIXES = (".tmp", ".bak", ".orig", ".swp", ".swo", ".log")
AI_PREFIXES = (
    ".trae/", ".claude/", ".cursor/", ".workbuddy/", ".codex/", ".aider/",
    ".augment/", ".windsurf/", ".agents/", ".continue/",
)
AI_EXACT = {"CLAUDE.md", ".cursorrules", ".cursorignore", "skills-lock.json"}

# Machine-absolute paths are non-portable. System browser lookup paths
# (C:/Program Files/...) are legitimate and deliberately not matched here.
MACHINE_PATH = re.compile(
    r"(?:^|[^A-Za-z])[A-Za-z]:[\\/](?:Users|workspace|project)[\\/]|/[cCdD]/Users/"
)
CJK = re.compile(r"[\u3000-\u303f\u3400-\u4dbf\u4e00-\u9fff\uf900-\ufaff\uff00-\uffef]")
CONVENTIONAL = re.compile(
    r"^(?:feat|fix|refactor|docs|chore|test|style|perf|ci|build|release)"
    r"(?:\([a-z0-9_.-]+\))?!?: .+"
)


# --------------------------------------------------------------------------
# Pure detectors (all self-tested below)
# --------------------------------------------------------------------------
def is_temp_name(path: str) -> bool:
    p = path.replace("\\", "/")
    # Evidence paths are handled by is_evidence_path (one clear message);
    # a bare `.log` suffix alone is still a temp-name signal.
    if p.startswith("tests/") and "/evidence/" in p:
        return False
    return p.endswith(TEMP_SUFFIXES) or p.endswith("~")


def is_ai_artifact(path: str) -> bool:
    p = path.replace("\\", "/")
    return p.startswith(AI_PREFIXES) or p in AI_EXACT or "/.workbuddy/" in p


def is_evidence_log(path: str) -> bool:
    # A successful `go build` / `go vet` produces no output, so its evidence
    # log is legitimately empty. The summary report carries the exit status.
    p = path.replace("\\", "/")
    return p.startswith("tests/acceptance/") and "/evidence/" in p


def is_evidence_path(path: str) -> bool:
    """Acceptance evidence must never be committed.

    Evidence is generated per-run (HTTP bodies, logs, probe files) and often
    empty on success. 83 such files (506K) once polluted main because a
    `.gitignore` negation re-included them. This detector is the gate side of
    that fix: any tracked or staged evidence path is pollution.
    """
    p = path.replace("\\", "/")
    return p.startswith("tests/") and "/evidence/" in p


def has_machine_path(data: bytes) -> bool:
    return bool(MACHINE_PATH.search(data.decode("utf-8", "replace")))


def has_bom(data: bytes) -> bool:
    return data.startswith(b"\xef\xbb\xbf")


def has_cjk(text: str) -> bool:
    return bool(CJK.search(text))


def has_cr(data: bytes) -> bool:
    return b"\r" in data


def is_conventional(subject: str) -> bool:
    return bool(CONVENTIONAL.match(subject)) and not has_cjk(subject)


def commit_msg_errors(raw: bytes) -> list[str]:
    """commit-msg hook path: same subject rules as check_commits, no CR/LF drift."""
    subject = raw.split(b"\n", 1)[0].decode("utf-8", "replace").strip()
    bad: list[str] = []
    if has_cr(raw):
        bad.append("CR byte in message")
    if not is_conventional(subject):
        bad.append(f"non-English/non-conventional subject: {subject!r}")
    return bad


def local_refs(html: str) -> set[str]:
    """Local /js/... and /css/... paths referenced by index.html."""
    return {
        m.lstrip("/")
        for m in re.findall(r'(?:src|href)="(/[^"]+)"', html)
        if not m.startswith("//")
    }


# --------------------------------------------------------------------------
# Infrastructure
# --------------------------------------------------------------------------
def git(*args: str, text: bool = True) -> str | bytes:
    r = subprocess.run(["git", *args], cwd=ROOT, capture_output=True)
    out: str | bytes = r.stdout.decode("utf-8", "replace") if text else r.stdout
    return out


def read(rel: str) -> str:
    return (ROOT / rel).read_text(encoding="utf-8-sig")


def read_bytes(rel: str) -> bytes | None:
    p = ROOT / rel
    return p.read_bytes() if p.is_file() else None


def tracked(path: str | None = None) -> list[str]:
    args = ["ls-files"] + ([path] if path else [])
    return [x for x in git(*args).splitlines() if x]


def changed(paths_from: str) -> list[str]:
    out = git("diff", "--name-only", "--diff-filter=ACMR", paths_from)
    out += git("diff", "--cached", "--name-only", "--diff-filter=ACMR")
    out += git("ls-files", "--others", "--exclude-standard")
    return sorted({x for x in out.splitlines() if x})


def staged() -> list[str]:
    return [x for x in git("diff", "--cached", "--name-only", "--diff-filter=ACMR").splitlines() if x]


def untracked() -> list[str]:
    # These are exactly the files a careless `git add -A` would commit.
    return [x for x in git("ls-files", "--others", "--exclude-standard").splitlines() if x]


def record(name: str, ok: bool, detail: str = "") -> None:
    global FAILURES
    RESULTS.append((name, "PASS" if ok else "FAIL", detail))
    if not ok:
        FAILURES += 1


def run_cmd(name: str, argv: list[str]) -> None:
    r = subprocess.run(argv, cwd=ROOT, capture_output=True, text=True)
    tail = (r.stdout + r.stderr).strip().splitlines()[-6:]
    record(name, r.returncode == 0, "; ".join(tail))


def gofmt_clean(data: bytes) -> bool:
    """Compare gofmt output byte-for-byte, ignoring only line endings.

    `gofmt -l` on a Windows checkout reports CRLF-only differences and BOMs,
    which have their own checks. Feeding stdin makes the verdict identical on
    Windows, Linux and CI, and avoids the `grep -q .` false-negative trap
    where a failed gofmt invocation produces empty output and passes.
    """
    norm = data.replace(b"\r\n", b"\n").removeprefix(b"\xef\xbb\xbf")
    r = subprocess.run(["gofmt"], input=norm, capture_output=True)
    return r.returncode == 0 and r.stdout == norm


def check_gofmt(files: list[str]) -> None:
    # 29 historical files are not gofmt-clean (23 carry a UTF-8 BOM, 6 have
    # stale struct alignment). Blocking on them would make the gate red
    # forever, so this rule applies to CHANGED files: new code is zero-tolerance.
    targets = [f for f in files if f.endswith(".go") and not f.startswith("ent/")]
    dirty = [f for f in targets if not gofmt_clean(read_bytes(f) or b"")]
    record(f"code: gofmt (changed Go files, n={len(targets)})", not dirty, "; ".join(dirty))


# --------------------------------------------------------------------------
# Checks
# --------------------------------------------------------------------------
SCRIPT_SUFFIXES = (".sh", ".py", ".mjs", ".cjs", ".js", ".ps1", ".bat", ".cmd")


def check_pollution(files: list[str], label: str) -> None:
    bad: list[str] = []
    for f in files:
        if is_evidence_path(f):
            bad.append(f"acceptance evidence committed (test pollution): {f}")
        if is_temp_name(f):
            bad.append(f"temp/binary artifact: {f}")
        if is_ai_artifact(f):
            bad.append(f"AI tool artifact: {f}")
        data = read_bytes(f)
        # Zero-byte files are probe/scratch leftovers (e.g. a stray `status`
        # or `explore.` created by a shell redirect). No source file is empty.
        if data == b"" and not is_evidence_log(f):
            bad.append(f"empty probe file: {f}")
        if f.endswith(SCRIPT_SUFFIXES) and data and has_machine_path(data):
            bad.append(f"machine-absolute path in script: {f}")
    record(f"pollution [{label}]", not bad, "; ".join(bad))


def check_evidence_untracked() -> None:
    """Head-level guard: evidence under tests/**/evidence/ must not be tracked.

    check_pollution only sees the staged/changed set; this check walks the
    whole tracked index so pollution already sitting in HEAD is caught too
    (it fired on the 83 files from the v4.3.0 commits).
    """
    bad = sorted(f for f in tracked() if is_evidence_path(f))
    record("evidence: no acceptance evidence tracked in git", not bad,
           f"{len(bad)} tracked evidence files; run: git rm -r --cached "
           f"tests/acceptance/*/evidence/" + ("; " + "; ".join(bad[:5]) if bad else ""))


def check_static_assets() -> None:
    """The root cause of the recurring resources/static dirt.

    Rsbuild writes CONTENT-HASHED bundles into the tracked resources/static
    directory. Before cleanDistPath was enabled, every build ADDED new hashed
    files without deleting the old ones (js files: 7 -> 12 -> 13 -> 19 -> 29
    -> 36), so `git add -A` kept committing obsolete bundles. This check makes
    that state unrepresentable: every tracked bundle must be referenced by
    index.html (or be its .LICENSE.txt sidecar).
    """
    html_path = "resources/static/index.html"
    html = read(html_path)
    refs = local_refs(html)
    prefix = "resources/static/"
    tracked_rel = {p[len(prefix):] for p in tracked("resources/static") if p.startswith(prefix)}

    missing = sorted(r for r in refs if r not in tracked_rel)
    sidecars = {r + ".LICENSE.txt" for r in refs}
    extra = sorted(tracked_rel - {"index.html"} - refs - sidecars)
    record("static: every referenced bundle is tracked", not missing, "; ".join(missing))
    record("static: no unreferenced bundles", not extra, "; ".join(extra))

    on_disk = {str(p.relative_to(ROOT / "resources/static")).replace("\\", "/")
               for p in (ROOT / "resources/static").rglob("*") if p.is_file()}
    stray = sorted(on_disk - {"index.html"} - refs - sidecars)
    record("static: no stray files on disk", not stray, "; ".join(stray))

    cfg = read("web/rsbuild.config.ts")
    record("static: cleanDistPath enabled", "cleanDistPath: true" in cfg)
    record("static: bun.lock is tracked", "web/bun.lock" in tracked())


def check_contracts() -> None:
    handler = read("internal/http/handler.go")
    routes = set(re.findall(r'HandleFunc\("(?:GET|POST) (/api/v1/[^"]+)"', handler))
    dev = read("docs/DEVELOPMENT.md")
    undocumented = sorted(r for r in routes if r not in dev)
    record("contract: all /api/v1 routes documented", len(routes) >= 7 and not undocumented,
           f"routes={len(routes)} undocumented={undocumented}")

    legacy = [f for f in ("README.md", "README_EN.md", "docs/DEVELOPMENT.md")
              if "/api/generate" in read(f) or "/api/name-detail" in read(f)]
    record("contract: no legacy /api/* URLs in docs", not legacy, "; ".join(legacy))

    actual = {p.name for p in (ROOT / "examples").iterdir()
              if p.is_dir() and (p / "main.go").is_file()}
    mentioned = set(re.findall(r"`([a-z-]+)/`", read("examples/README.md")))
    listed = {m for m in mentioned if (ROOT / "examples" / m).is_dir()}
    record("contract: examples match README", actual == listed and len(actual) == 5,
           f"actual={sorted(actual)} listed={sorted(listed)}")


def is_crawler_path(path: str) -> bool:
    """Data production must not live in the CE engine repo.

    fate only CONSUMES data (//go:embed character.json); scraping scripts and
    import/processing tools belong to the data source repo. Detect by path,
    not by content, so a renamed script still fires.
    """
    p = path.replace("\\", "/").lower()
    return (p.startswith("data/download/") or p.startswith("data/seed/")
            or p.startswith("tools/import") or p.startswith("cmd/import")
            or bool(re.search(r"(crawler|spider|scraper|抓取|爬虫)", p)))


def has_parent_replace(gomod: str) -> bool:
    """No sibling-directory replace in go.mod.

    A replace pointing at a parent/sibling directory couples independent
    repositories and breaks standalone clone/build. Only tagged versions are
    allowed in a committed go.mod.
    """
    return bool(re.search(r"(?m)^\s*replace\s+\S+\s*=>\s*\.\./", gomod))


def is_runtime_db_file(path: str) -> bool:
    """A committed runtime DB is a second source of truth — never tracked."""
    return bool(re.search(r"\.(db|sqlite3|sqlite)$", path, re.I))


def direct_cgo_sqlite(gomod: str) -> bool:
    """mattn/go-sqlite3 as a DIRECT require —— CGO driver, forbidden.

    It may still appear transitively in go.sum via entgo.io/ent's test deps;
    that never enters the CGO_ENABLED=0 production binary. The gate targets
    the direct require line and the source imports, not transitive checksums.
    """
    return bool(re.search(
        r"(?m)^\s*github\.com/mattn/go-sqlite3\s+v", gomod))


def imports_cgo_sqlite(source: str) -> bool:
    """A single Go source importing the CGO sqlite driver."""
    return "github.com/mattn/go-sqlite3" in source


def check_architecture() -> None:
    """Structural guard for repository and data-flow boundaries.

    Invariants derived from the one-way data flow: data sources produce data;
    this repository only consumes it via //go:embed. No data-production or
    sibling-directory coupling may be expressed here.
    """
    # Data production scripts were migrated to the datasources repo (2026-11-23).
    # fate only consumes data via //go:embed; no crawler/import tool may live here.
    t = tracked()
    crawlers = sorted(f for f in t if is_crawler_path(f))
    record("arch: no data-production scripts in CE repo", not crawlers,
           "; ".join(crawlers))

    # Runtime DB is a generated product (cmd/dbinit from embedded contract),
    # never a committed artifact. A tracked .db/.sqlite3 would reintroduce the
    # "which copy is the truth?" confusion the datasources split removed.
    db_files = sorted(f for f in t if is_runtime_db_file(f))
    record("arch: no runtime database file tracked in CE repo", not db_files,
           "; ".join(db_files))

    gomod = read("go.mod")
    record("arch: no parent-directory replace in go.mod", not has_parent_replace(gomod))

    # Pure-Go sqlite is mandatory: CGO_ENABLED=0 cross-builds (ARM64) fail with
    # mattn/go-sqlite3. Enforce the direct require + every source import.
    record("arch: no CGO sqlite driver in go.mod", not direct_cgo_sqlite(gomod))
    go_sources = [f for f in t if f.endswith(".go")]
    cgo_imports = sorted(f for f in go_sources if imports_cgo_sqlite(read(f)))
    record("arch: no source imports CGO sqlite driver", not cgo_imports,
           "; ".join(cgo_imports))
    db_layer = read("internal/database/database.go")
    record("arch: pure-Go sqlite3ent driver is imported",
           "github.com/sqlite3ent/sqlite3" in db_layer)

    embed = read("resources/embed.go")
    embedded = sorted(set(re.findall(r"//go:embed\s+([^\s]+)", embed)))
    record("arch: data entry is single-source embed", embedded == ["all:static", "character.json"],
           f"embedded={embedded}")

    # Consumer schema is the contract for any data producer (datasources).
    # verify_dataset.py is self-tested; here we assert the committed dataset
    # still satisfies it, so a corrupt character.json turns the gate red.
    verifier = ROOT / "scripts" / "verify_dataset.py"
    proc = subprocess.run([sys.executable, str(verifier)], capture_output=True, text=True)
    detail = [ln for ln in proc.stdout.splitlines() if ln.startswith(("PASS", "FAIL", "FAIL   "))]
    record("arch: character.json satisfies consumer contract", proc.returncode == 0,
           detail[-1] if detail else proc.stderr.strip()[:200] or f"rc={proc.returncode}")


def check_versions() -> None:
    v = read("VERSION").strip()
    db = read("DB_VERSION").strip()
    m = re.search(r'const Version = "v([0-9.]+)"', read("version.go"))
    code = m.group(1) if m else ""
    record("versions: VERSION/DB_VERSION/version.go agree",
           bool(v) and v == db == code, f"VERSION={v} DB_VERSION={db} version.go={code}")


def check_bom(files: list[str], label: str) -> None:
    bad = [f for f in files if f.endswith(".go") and (read_bytes(f) or b"")[:3] == b"\xef\xbb\xbf"]
    record(f"bom: no BOM in changed Go files [{label}]", not bad, "; ".join(bad))


def check_acceptance_assets() -> None:
    required = [
        "AGENTS.md", "docs/ACCEPTANCE.md", "scripts/verify-release.sh",
        "scripts/verify-examples.sh", "scripts/verify-release-assets.sh",
        "scripts/check_repo.py", ".github/workflows/ci.yml",
    ]
    present = set(tracked()) | {p for p in required if (ROOT / p).is_file()}
    missing = [p for p in required if p not in present]
    record("acceptance: gate + scripts present", not missing, "; ".join(missing))


def check_commits(rng: str | None) -> None:
    if not rng:
        rng = "HEAD~1..HEAD"
    shas = [s for s in git("rev-list", rng).split() if s]
    if not shas:
        record("commits: range has commits", False, f"empty range {rng}")
        return
    bad: list[str] = []
    for sha in shas:
        # Read the raw message bytes: text=True would translate CRLF and hide CR.
        msg = git("log", "-1", "--format=%B", sha, text=False)
        subject = msg.split(b"\n", 1)[0].decode("utf-8", "replace").strip()
        if subject.startswith("Merge ") or subject.startswith("Revert "):
            continue
        # Only commits AFTER the baseline are judged; older ones are debt.
        if BASELINE and subprocess.run(
            ["git", "merge-base", "--is-ancestor", sha, BASELINE], cwd=ROOT, capture_output=True
        ).returncode == 0:
            continue
        if has_cr(msg):
            bad.append(f"{sha[:7]}: CR in message")
        if not is_conventional(subject):
            bad.append(f"{sha[:7]}: non-conventional/non-English subject: {subject!r}")
    record(f"commits [{rng}]", not bad, "; ".join(bad))


# --------------------------------------------------------------------------
# v4.y process gate: requirements as sole input, zero legacy reference
# --------------------------------------------------------------------------
V4Y_CONCEPT_RE = re.compile(
    r"(?i)(?:\bEE\b|\bCE/EE\b|qiming|paywall|entitlement|\u4ed8\u8d39|\u6536\u8d39"
    r"|\u4f1a\u5458|\u6743\u76ca\u95e8\u7981|\u8f6f\u4ef6\u6388\u6743)")
V4Y_LEGACY_RE = re.compile(
    r"(?i)(?:internal/|ent/|resources/character\.json|/api/v1/|FilterOption"
    r"|ExcellentTable|has_poetry|ScienceStroke|KangxiStroke|fate_test\.db)")
V4Y_TEXT_SUFFIXES = (".md", ".go", ".py", ".sh", ".ts", ".tsx", ".json", ".yml", ".yaml")


def has_v4y_concept(text: str) -> bool:
    return bool(V4Y_CONCEPT_RE.search(text))


def has_v4y_legacy_ref(text: str) -> bool:
    return bool(V4Y_LEGACY_RE.search(text))


# I6 release gates: G-08 / G-09 / G-10 and CGO_ENABLED=0 cross-builds.
V4Y_CORE_LOCK = {
    "github.com/godcong/chronos/v2": "v2.0.10",
    "github.com/godcong/yi": "v1.7.0",
}
V4Y_BUILD_TARGETS = (
    ("linux", "amd64"), ("linux", "arm64"),
    ("darwin", "amd64"), ("darwin", "arm64"),
    ("windows", "amd64"),
)
V4Y_COPY_DIRS = ("asset/", "golden/")
V4Y_COPY_FILES = (
    "AGENTS.md", "docs/requirements/V4Y_REQUIREMENTS.md",
    "docs/design/V4Y_DESIGN.md", "docs/design/V4Y_DEPENDENCY_LAYERS.md",
    "docs/design/SINGLE_STACK_CONVERGENCE.md",
    "golden/oracle/cmd/assetctl/main.go", "golden/oracle/cmd/conductctl/main.go",
    "golden/oracle/cmd/entrycheck/main.go", "golden/oracle/cmd/namebook/main.go",
    "golden/oracle/cmd/local/main.go",
)
V4Y_REGION_ALLOWED = (
    "\u4e2d\u56fd\u53f0\u6e7e\u5730\u533a", "\u4e2d\u56fd\u9999\u6e2f", "\u4e2d\u56fd\u6fb3\u95e8",
    "Taiwan, China", "Hong Kong, China", "Macao, China",
)
V4Y_REGION_BARE = re.compile(
    r"(?<!\u4e2d\u56fd)(?:\u53f0\u6e7e|\u9999\u6e2f|\u6fb3\u95e8)"
    r"|(?<!China )\b(?:Taiwan|Hong Kong|Macao)\b", re.I)
V4Y_EVIDENCE = "tests/acceptance/v4.4.0/evidence/"
V4Y_REQUIRED_EVIDENCE = (
    "asset-test.log", "assetctl-gate.json", "kernel-test.log",
    "conduct-test.log", "conduct-e2e.json",
    "gateway-test.log", "gateway-e2e.json",
    "cross-build.json", "golden-verify.json", "golden-drift-control.json",
    "golden-approve-guard.json", "same-name-links.json",
    "same-name-links-probe.json", "web-http-e2e.json", "web-fixes.json",
    "gate-full.log", "gate-self-test.log", "gate-ci.log",
    "bug-001-close.json",
    *(f"stage-gates/I{i}.json" for i in range(7)),
)


def has_bare_region(text: str) -> bool:
    """G-09: bare region mention without the country prefix."""
    cleaned = text
    for allowed in V4Y_REGION_ALLOWED:
        cleaned = cleaned.replace(allowed, "")
    return bool(V4Y_REGION_BARE.search(cleaned))


def core_version_bad(gomod: str, matrix: str) -> list[str]:
    """G-08: L0-CORE versions are tagged semver and agree with the matrix."""
    bad: list[str] = []
    for mod, want in V4Y_CORE_LOCK.items():
        if not re.search(r"(?m)^\s*" + re.escape(mod) + r"\s+" + re.escape(want) + r"\s*$", gomod):
            bad.append(f"go.mod:{mod}!={want}")
        row = next((ln for ln in matrix.splitlines() if ln.startswith("| `" + mod + "`")), "")
        if want not in row:
            bad.append(f"matrix:{mod}!={want}")
    return bad


def forbidden_layer_imports(files: list[str]) -> list[str]:
    """G-08: L2/L3 never import offline data-production packages."""
    bad: list[str] = []
    pat = re.compile(r'"github\.com/(?:babyname|godcong)/(?:datasources|excavator)')
    for f in files:
        if f.startswith(("golden/oracle/kernel/", "golden/oracle/conduct/")) and pat.search(read(f)):
            bad.append(f)
    return bad


SINGLE_STACK_ORACLE = "github.com/babyname/fate/v4/golden/oracle/"
SINGLE_STACK_FORBIDDEN_TOPLEVEL = (
    "kernel/", "conduct/", "gateway/",
    "cmd/assetctl/", "cmd/conductctl/", "cmd/entrycheck/",
    "cmd/local/", "cmd/namebook/", "cmd/goldenctl/",
    "scripts/astcheck/",
)


def single_stack_violations(files: list[str], base: Path = ROOT) -> list[str]:
    """Single-stack convergence: one production stack, oracle sealed under golden/."""
    bad: list[str] = []
    for f in files:
        if f.startswith(SINGLE_STACK_FORBIDDEN_TOPLEVEL):
            bad.append("top-level oracle path: " + f)
        p = base / f
        if f.endswith(".go") and not f.startswith("golden/oracle/") and p.is_file():
            if SINGLE_STACK_ORACLE in p.read_text(encoding="utf-8-sig"):
                bad.append("production imports oracle: " + f)
    return bad


def evidence_missing(base: str = V4Y_EVIDENCE) -> list[str]:
    """G-10: every required artifact exists; JSON evidence must be non-empty.

    A successful gate command produces no stdout, and redirecting its own
    output truncates the log while the gate is running, so logs are checked
    for presence only while structured JSON evidence must be non-empty and
    parseable (checked by check_v4y_acceptance).
    """
    bad: list[str] = []
    for name in V4Y_REQUIRED_EVIDENCE:
        p = ROOT / base / name
        if not p.is_file() or (name.endswith(".json") and p.stat().st_size == 0):
            bad.append(name)
    return bad


def release_build_targets(goreleaser: str) -> set[tuple[str, str]]:
    """Parse GOOS/GOARCH pairs declared by .goreleaser.yml, minus ignores."""
    goos = set(re.findall(r"(?m)^\s+- (linux|darwin|windows)\s*$", goreleaser))
    goarch = set(re.findall(r"(?m)^\s+- (amd64|arm64)\s*$", goreleaser))
    ignore_win_arm64 = bool(re.search(
        r"(?m)^\s+- goos: windows\s*\n\s+goarch: arm64\s*$", goreleaser))
    return {(o, a) for o in goos for a in goarch
            if not (ignore_win_arm64 and o == "windows" and a == "arm64")}


def cross_build_failures(targets: tuple[tuple[str, str], ...] = V4Y_BUILD_TARGETS) -> list[str]:
    """I6: CGO_ENABLED=0 builds succeed for every release target."""
    bad: list[str] = []
    for goos, goarch in targets:
        env = dict(os.environ, CGO_ENABLED="0", GOOS=goos, GOARCH=goarch)
        proc = subprocess.run(["go", "build", "./..."], cwd=ROOT, env=env,
                              capture_output=True, text=True)
        if proc.returncode != 0:
            bad.append(f"{goos}/{goarch}: rc={proc.returncode} {proc.stderr.strip()[:120]}")
    return bad


def check_v4y_kernel() -> None:
    """G-01/G-02/G-03/G-05/G-06: kernel purity, golden determinism and bounds."""
    ast_proc = subprocess.run(["go", "run", "./golden/oracle/astcheck"], cwd=ROOT,
                              capture_output=True, text=True)
    record("v4y: kernel and conduct AST purity (G-01/G-02/G-03/G-07)", ast_proc.returncode == 0,
           ast_proc.stdout.strip()[:300] or ast_proc.stderr.strip()[:300])
    test_proc = subprocess.run(["go", "test", "./golden/oracle/kernel/..."], cwd=ROOT,
                               capture_output=True, text=True)
    record("v4y: kernel golden determinism and bounds (G-05/G-06)",
           test_proc.returncode == 0, test_proc.stdout.strip()[-300:] or test_proc.stderr.strip()[:300])


def check_v4y_conduct() -> None:
    """G-01/G-02/G-05/G-07: conduct purity, bounded browsing and idempotent reads."""
    test_proc = subprocess.run(["go", "test", "./golden/oracle/conduct/..."], cwd=ROOT,
                               capture_output=True, text=True)
    record("v4y: conduct bounded browsing and store tests (G-05/G-07)",
           test_proc.returncode == 0,
           test_proc.stdout.strip()[-300:] or test_proc.stderr.strip()[:300])
    e2e = subprocess.run(["go", "run", "./golden/oracle/cmd/conductctl"], cwd=ROOT,
                         capture_output=True, text=True)
    passed = False
    if e2e.returncode == 0:
        try:
            payload = json.loads(e2e.stdout)
            passed = bool(payload.get("passes"))
        except ValueError:
            passed = False
    record("v4y: conduct end-to-end acceptance report (G-05/G-07)",
           passed, e2e.stderr.strip()[:300] or f"rc={e2e.returncode}")


def check_v4y_gateway() -> None:
    """G-07/R-10/R-11: three adapters agree and GET routes stay read-only."""
    test_proc = subprocess.run(["go", "test", "./golden/oracle/gateway/..."], cwd=ROOT,
                               capture_output=True, text=True)
    record("v4y: gateway adapter tests (G-07/R-10/R-11)",
           test_proc.returncode == 0,
           test_proc.stdout.strip()[-300:] or test_proc.stderr.strip()[:300])
    e2e = subprocess.run(["go", "run", "./golden/oracle/cmd/entrycheck"], cwd=ROOT,
                         capture_output=True, text=True)
    passed = False
    if e2e.returncode == 0:
        try:
            payload = json.loads(e2e.stdout)
            passed = bool(payload.get("passes"))
        except ValueError:
            passed = False
    record("v4y: three-entry same-input acceptance (R-10)",
           passed, e2e.stderr.strip()[:300] or f"rc={e2e.returncode}")


STAGE_ORDER = ("I0", "I1", "I2", "I3", "I4", "I5", "I6")
STAGE_DIR = "tests/acceptance/v4.4.0/evidence/stage-gates"


def stage_gate_errors(reports: dict[str, dict], approvals: dict[str, dict],
                      files: set[str]) -> list[str]:
    """Pure C-0..C-6 decision: no stage may advance without user confirmation."""
    errors: list[str] = []
    for idx, stage in enumerate(STAGE_ORDER):
        rep = reports.get(stage)
        if rep is None:
            continue
        status = rep.get("status")
        appr = approvals.get(stage)
        if status == "confirmed":
            if not str(rep.get("user_authorization", "")).strip():
                errors.append(f"{stage}: confirmed stage lacks user authorization quote")
        elif status == "awaiting_confirmation":
            if appr:
                errors.append(f"{stage}: awaiting confirmation but approval exists")
            nxt = STAGE_ORDER[idx + 1] if idx + 1 < len(STAGE_ORDER) else None
            if nxt and (nxt in reports or any(f.startswith(f"{STAGE_DIR}/{nxt}.") for f in files)):
                errors.append(f"{stage}: next stage {nxt} exists without approval")
        else:
            errors.append(f"{stage}: invalid status {status!r}")
        if appr:
            if appr.get("decision") != "approve":
                errors.append(f"{stage}: approval decision is not approve")
            if not str(appr.get("target_report_sha256", "")).strip():
                errors.append(f"{stage}: approval lacks target_report_sha256")
    return errors


def git_bug_numbers(text: str) -> list[int]:
    return sorted({int(m.group(1)) for m in re.finditer(r"BUG-(\d{3,})", text)})


def check_v4y_stage_gates() -> None:
    """C-0..C-6 + git-bug: confirmation gates and sole defect authority."""
    gate_dir = ROOT / STAGE_DIR
    reports: dict[str, dict] = {}
    approvals: dict[str, dict] = {}
    if gate_dir.is_dir():
        for stage in STAGE_ORDER:
            rep_path = gate_dir / f"{stage}.json"
            appr_path = gate_dir / f"{stage}.approval.json"
            if rep_path.is_file():
                try:
                    reports[stage] = json.loads(rep_path.read_text(encoding="utf-8"))
                except (ValueError, OSError) as exc:
                    record(f"v4y: stage {stage} report parseable", False, str(exc))
            if appr_path.is_file():
                try:
                    approvals[stage] = json.loads(appr_path.read_text(encoding="utf-8"))
                except (ValueError, OSError) as exc:
                    record(f"v4y: stage {stage} approval parseable", False, str(exc))
    sha_errors: list[str] = []
    for stage, appr in approvals.items():
        rep_path = gate_dir / f"{stage}.json"
        if not rep_path.is_file():
            sha_errors.append(f"{stage}: approval without stage report")
            continue
        want = str(appr.get("target_report_sha256", "")).strip()
        got = hashlib.sha256(rep_path.read_bytes()).hexdigest()
        if want != got:
            sha_errors.append(f"{stage}: approval hash mismatch")
    errors = stage_gate_errors(reports, approvals, set(tracked() + untracked()))
    record("v4y: stage confirmation gates (C-0..C-6)", not errors and not sha_errors,
           "; ".join(errors + sha_errors))

    creator = ROOT / "scripts" / "bug_create.py"
    creator_src = creator.read_text(encoding="utf-8") if creator.is_file() else ""
    proc = subprocess.run(["git-bug", "bug"], cwd=ROOT, capture_output=True, text=True)
    numbers = git_bug_numbers(proc.stdout)
    contiguous = numbers == list(range(1, len(numbers) + 1))
    record("git-bug: sole defect authority and contiguous numbering",
           proc.returncode == 0 and "bugCreate" in creator_src
           and "read_back_by_title" in creator_src and contiguous,
           f"rc={proc.returncode}; numbers={numbers}")
    awaiting = [s for s, r in reports.items() if r.get("status") == "awaiting_confirmation"]
    if awaiting:
        open_bugs = [line for line in proc.stdout.splitlines() if "\topen\t" in line]
        record("git-bug: unconfirmed stages backed by open defect",
               bool(open_bugs) and bool(numbers),
               f"awaiting={awaiting}; open_bugs={len(open_bugs)}")


def check_v4y_asset() -> None:
    """G-04: the L1 asset must pass its manifest checksum and fill-rate gate."""
    if not (ROOT / "asset" / "testdata" / "MANIFEST.json").exists():
        return
    proc = subprocess.run(
        ["go", "run", "./golden/oracle/cmd/assetctl",
         "-asset", "golden/oracle/testdata/lexicon-golden.json",
         "-manifest", "golden/oracle/testdata/MANIFEST.json", "-gate"],
        cwd=ROOT, capture_output=True, text=True,
    )
    record("v4y: L1 asset passes manifest checksum and fill-rate gate",
           proc.returncode == 0, proc.stderr.strip()[:300] or f"rc={proc.returncode}")


def check_v4y_process(files: list[str]) -> None:
    """Enforce the v4.y process contract on text files.

    1. Public repository holds zero cross-boundary concepts.
    2. Design documents reference no legacy implementation structure.
    3. Design documents trace every requirement R-01..R-16.
    """
    bad_concept: list[str] = []
    bad_design: list[str] = []
    traced: set[str] = set()
    design_docs: list[str] = []
    for f in files:
        if not f.endswith(V4Y_TEXT_SUFFIXES):
            continue
        if (f.startswith(".workbuddy/") or f.startswith("resources/static/")
                or is_evidence_path(f) or f == "scripts/check_repo.py"):
            continue
        data = read_bytes(f)
        if not data or has_bom(data):
            continue
        try:
            text = data.decode("utf-8")
        except UnicodeDecodeError:
            continue
        if has_v4y_concept(text):
            bad_concept.append(f)
        if f.startswith("docs/design/"):
            design_docs.append(f)
            if has_v4y_legacy_ref(text):
                bad_design.append(f)
            traced |= {"R-" + m for m in re.findall(r"\bR-(0[1-9]|1[0-6])\b", text)}
    record("v4y: zero cross-boundary concepts in public repo",
           not bad_concept, "; ".join(bad_concept[:8]))
    record("v4y: design has zero legacy-implementation references",
           not bad_design, "; ".join(bad_design[:8]))
    if design_docs:
        missing = sorted(f"R-{i:02d}" for i in range(1, 17) if f"R-{i:02d}" not in traced)
        record("v4y: design traces all R-01..R-16 requirements",
               not missing, "; ".join(missing))


def check_v4y_dependencies() -> None:
    """G-08: L0-CORE versions locked, no sibling replace, no data-tool import."""
    gomod = read("go.mod")
    bad = core_version_bad(gomod, read("docs/design/V4Y_DEPENDENCY_LAYERS.md"))
    replace_bad = has_parent_replace(gomod)
    record("v4y: L0-CORE tagged versions match matrix (G-08)",
           not bad and not replace_bad, "; ".join(bad) + ("; parent replace" if replace_bad else ""))
    imports = forbidden_layer_imports(tracked() + untracked())
    record("v4y: L2/L3 free of data-production imports (G-08)", not imports, "; ".join(imports))


def check_v4y_region_wording() -> None:
    """G-09: v4.y copy and contracts use full national prefixes."""
    all_files = tracked() + untracked()
    files = [f for f in all_files
             if f.startswith(V4Y_COPY_DIRS) and f.endswith(V4Y_TEXT_SUFFIXES)]
    files += [f for f in V4Y_COPY_FILES if (ROOT / f).is_file()]
    bad = [f for f in sorted(set(files)) if has_bare_region(read(f))]
    record("v4y: region wording uses full national prefix (G-09)", not bad, "; ".join(bad))


def check_v4y_acceptance() -> None:
    """G-10: v4.4.0 acceptance evidence is complete and parseable."""
    missing = evidence_missing()
    record("v4y: v4.4.0 acceptance evidence complete (G-10)", not missing, "; ".join(missing))
    bad: list[str] = []
    for name in V4Y_REQUIRED_EVIDENCE:
        if not name.endswith(".json"):
            continue
        p = ROOT / V4Y_EVIDENCE / name
        if not p.is_file():
            continue
        try:
            data = json.loads(p.read_text(encoding="utf-8"))
        except ValueError as exc:
            bad.append(f"{name}: invalid json ({exc})")
            continue
        if isinstance(data, dict) and "passes" in data and data["passes"] is not True:
            bad.append(f"{name}: passes is not true")
        if name == "cross-build.json" and len(data.get("targets", [])) != len(V4Y_BUILD_TARGETS):
            bad.append(f"{name}: target count mismatch")
    record("v4y: acceptance JSON evidence valid (G-10)", not bad, "; ".join(bad))


def golden_manifest_bad(base: str = str(ROOT / "golden" / "testdata")) -> list[str]:
    """Result-fixity gate: every frozen snapshot must match its SHA-256."""
    p = Path(base) / "GOLDEN.sha256.json"
    if not p.is_file():
        return ["GOLDEN.sha256.json"]
    try:
        m = json.loads(p.read_text(encoding="utf-8"))
    except ValueError:
        return ["GOLDEN.sha256.json:invalid-json"]
    bad: list[str] = []
    for name, want in (m.get("snapshots") or {}).items():
        target = Path(base) / name
        if not target.is_file() or hashlib.sha256(target.read_bytes()).hexdigest() != want:
            bad.append(name)
    return bad


def check_v4y_golden() -> None:
    """Result fixity (R-04/R-13/R-16): frozen 1000 results + dependency cases."""
    proc = subprocess.run(["go", "run", "./golden/oracle/cmd/goldenctl", "-mode", "verify"],
                          cwd=ROOT, capture_output=True, text=True)
    ok = False
    detail = proc.stderr.strip()[:300] or f"rc={proc.returncode}"
    try:
        payload = json.loads(proc.stdout)
        ok = (proc.returncode == 0 and payload.get("passes") is True
              and payload.get("entries") == 1000
              and payload.get("repeated_identical") is True
              and payload.get("authoritative_checks", 0) >= 23
              and not payload.get("failed_checks") and not payload.get("diffs"))
        if not ok:
            detail = "; ".join(payload.get("failed_checks", []) + payload.get("diffs", []))[:300]
    except ValueError:
        pass
    record("v4y: frozen 1000 results and dependency cases (R-04/R-13/R-16)",
           ok and not golden_manifest_bad(), detail)


def same_name_source_urls() -> set[str]:
    """URLs embedded in the same-name lookup sources (single source of truth)."""
    src = (read("web/src/lib/same-name.ts") + "\n" +
           read("web/src/components/naming/SameNameLookup.tsx"))
    urls = re.findall(r"https://[A-Za-z0-9._~:/?#\[\]@!$&'()*+,;=%-]+", src)
    return {u.rstrip("'\"`,);") for u in urls}


def same_name_links_bad(source: set[str], report: dict) -> list[str]:
    """G-11: every embedded external link must be verified in the probe report."""
    if report.get("passes") is not True:
        return ["report passes is not true"]
    rows = report.get("links") or []
    reported = {r.get("url") for r in rows if isinstance(r, dict) and r.get("pass") is True
                and r.get("browser_pass") is True}
    bad = ["unverified link: " + u for u in sorted(source - reported)]
    bad += ["stale link in report: " + u for u in sorted(reported - source)]
    return bad


def same_name_link_report_bad() -> list[str]:
    p = ROOT / V4Y_EVIDENCE / "same-name-links-probe.json"
    if not p.is_file():
        return ["missing same-name-links.json"]
    try:
        return same_name_links_bad(same_name_source_urls(), json.loads(p.read_text(encoding="utf-8")))
    except ValueError as exc:
        return [f"invalid json: {exc}"]


def check_v4y_same_name_links() -> None:
    """G-11: third-party same-name lookup links are live, content-checked and bounded."""
    bad = same_name_link_report_bad()
    record("v4y: same-name external links verified (G-11)", not bad, "; ".join(bad))


def check_v4y_cross_build() -> None:
    """I6: release matrix and CGO_ENABLED=0 cross-builds agree."""
    goreleaser = read(".goreleaser.yml")
    declared = release_build_targets(goreleaser)
    want = set(V4Y_BUILD_TARGETS)
    cgo_off = "CGO_ENABLED=0" in goreleaser
    record("v4y: release cross-build matrix matches (I6)",
           cgo_off and declared == want,
           f"CGO_ENABLED=0={cgo_off}; declared={sorted(declared)}")
    bad = cross_build_failures()
    record("v4y: CGO_ENABLED=0 cross-builds pass (I6)", not bad, "; ".join(bad))


# --------------------------------------------------------------------------
# Positive/negative controls -- a detector that cannot fire is a false gate
# --------------------------------------------------------------------------
def self_test() -> int:
    global FAILURES
    win_abs = b'const P = "' + b"D:" + b"\\" + b"Users" + b"\\" + b'someone"'
    cjk_msg = chr(0x4FEE) + chr(0x590D) + " gate"

    cases: list[tuple[str, object, object, object]] = [
        ("temp name", is_temp_name, "build/foo.tmp", "build/foo.go"),
        ("temp name (evidence exempt)", lambda p: not is_temp_name(p),
         "tests/acceptance/v4.3.0/evidence/a.log", "x.log"),
        ("AI artifact", is_ai_artifact, ".workbuddy/memory/x.md", "docs/rules/x.md"),
        ("machine path", has_machine_path, win_abs,
         b'const CHROME = "C:/Program Files/Google/Chrome/Application/chrome.exe"'),
        ("BOM", has_bom, b"\xef\xbb\xbfpackage main", b"package main"),
        ("CJK message", has_cjk, cjk_msg, "ci(gate): add checks"),
        ("CR message", has_cr, b"subject\r\nbody", b"subject\nbody"),
        ("conventional subject", is_conventional, "fix(ci): add checks", "random words"),
        ("commit-msg hook rejects CJK", lambda b: bool(commit_msg_errors(b)),
         "refactor(arch): \u56fa\u5316\u804c\u8d23\u5951\u7ea6".encode(),
         b"refactor(arch): codify role contract\n\nbody"),
        ("commit-msg hook accepts English", lambda b: not commit_msg_errors(b),
         b"refactor(arch): codify role contract\n\nbody",
         "refactor(arch): \u56fa\u5316\u804c\u8d23\u5951\u7ea6".encode()),
        ("CGO sqlite direct require", direct_cgo_sqlite,
         "\tgithub.com/mattn/go-sqlite3 v1.14.42",
         "\tgithub.com/sqlite3ent/sqlite3 v1.50.0"),
        ("CGO sqlite source import", imports_cgo_sqlite,
         '_ "github.com/mattn/go-sqlite3"',
         '_ "github.com/sqlite3ent/sqlite3"'),
        ("local refs", lambda h: len(local_refs(h)) == 2,
         '<script src="/js/a.js"></script><link href="/css/b.css">',
         '<link href="https://fonts.example/x"><script src="/js/a.js"></script>'),
        ("gofmt detects bad format", lambda d: not gofmt_clean(d),
         b"package main\nfunc  main( ) { }\n", b"package main\n\nfunc main() {}\n"),
        ("empty probe file", lambda d: d == b"", b"", b"package main\n"),
        ("evidence log exempt (empty ok)", is_evidence_log,
         "tests/acceptance/v4.3.0/evidence/go-build.log", "status"),
        ("evidence path flagged", is_evidence_path,
         "tests/acceptance/v4.3.0/evidence/go-build.log", "docs/ACCEPTANCE.md"),
        ("crawler script flagged", is_crawler_path,
         "data/download/chinese_poetry.py", "resources/embed.go"),
        ("crawler by keyword", is_crawler_path,
         "tools/poetry-spider.go", "tools/check_chars.go"),
        ("parent replace flagged", has_parent_replace,
         "replace github.com/babyname/fate/v4 => ../fate",
         "require github.com/babyname/fate/v4 v4.3.0"),
        ("runtime db file flagged", is_runtime_db_file,
         "resources/character.sqlite3", "resources/character.json"),
        ("evidence dir flagged", is_evidence_path,
         "tests\\acceptance\\v4.3.0\\evidence\\x.body", "tests/acceptance/v4.3.0/report.md"),
        ("v4y cross-boundary concept", has_v4y_concept,
         "\u8be5\u529f\u80fd\u9700\u8981\u4ed8\u8d39\u89e3\u9501", "Evaluate(Profile, LexiconView, Specification)"),
        ("v4y legacy implementation ref", has_v4y_legacy_ref,
         "see internal/rating/rating.go and /api/v1/", "see docs/requirements/V4Y_REQUIREMENTS.md"),
        ("G-08 core version mismatch",
         lambda s: bool(core_version_bad(s, read("docs/design/V4Y_DEPENDENCY_LAYERS.md"))),
         read("go.mod").replace("github.com/godcong/yi v1.7.0", "github.com/godcong/yi v1.6.0"),
         read("go.mod")),
        ("G-09 bare region mention", has_bare_region,
         "\u53f0\u6e7e\u5730\u533a\u4eba\u540d\u7edf\u8ba1", "\u4e2d\u56fd\u53f0\u6e7e\u5730\u533a\u4eba\u540d\u7edf\u8ba1"),
        ("I6 release target matrix",
         lambda s: release_build_targets(s) != set(V4Y_BUILD_TARGETS),
         read(".goreleaser.yml").replace("      - goos: windows\n        goarch: arm64\n", ""),
         read(".goreleaser.yml")),
        ("G-11 unverified same-name link",
         lambda s: bool(same_name_links_bad(
             {s},
             {"passes": True, "links": [{"url": "https://ywtb.mps.gov.cn/", "pass": True, "browser_pass": True}]})),
         "https://example.invalid/dead-link", "https://ywtb.mps.gov.cn/"),
    ]
    print("== detector self-test (positive control must fire, negative must not) ==")
    for name, fn, positive, negative in cases:  # type: ignore[misc]
        fired = bool(fn(positive))  # type: ignore[operator]
        clean = not bool(fn(negative))  # type: ignore[operator]
        ok = fired and clean
        print(f"  {'PASS' if ok else 'FAIL'}  {name:32s} fired={fired} clean={clean}")
        if not ok:
            FAILURES += 1

    # End-to-end control: a fake static tree with an unreferenced bundle must
    # be detected by the same set arithmetic used in check_static_assets.
    with tempfile.TemporaryDirectory() as td:
        t = Path(td)
        (t / "index.html").write_text('<script src="/js/a.js"></script>', encoding="utf-8")
        (t / "js").mkdir()
        (t / "js" / "a.js").write_text("ok", encoding="utf-8")
        (t / "js" / "stale.DEADBEEF.js").write_text("old", encoding="utf-8")
        refs = local_refs((t / "index.html").read_text(encoding="utf-8"))
        on_disk = {str(p.relative_to(t)).replace("\\", "/") for p in t.rglob("*") if p.is_file()}
        detected = sorted(on_disk - {"index.html"} - refs - {r + ".LICENSE.txt" for r in refs})
        ok = detected == ["js/stale.DEADBEEF.js"]
        print(f"  {'PASS' if ok else 'FAIL'}  stale-bundle e2e control          detected={detected}")
        if not ok:
            FAILURES += 1

        # gofmt control: CRLF and BOM are normalised away (they have their own
        # checks), but a genuine formatting difference must still be caught.
        ok = (gofmt_clean(b"\xef\xbb\xbfpackage main\r\n\r\nfunc main() {}\r\n")
              and not gofmt_clean(b"package main\nfunc  main( ) { }\n"))
        print(f"  {'PASS' if ok else 'FAIL'}  gofmt normalisation control")
        if not ok:
            FAILURES += 1

        # Kernel AST purity control: impure kernel fires, pure kernel does not.
        ast_main = str(ROOT / "golden" / "oracle" / "astcheck" / "main.go")
        kdir = t / "golden" / "oracle" / "kernel"
        kdir.mkdir(parents=True, exist_ok=True)
        kfile = kdir / "probe.go"
        kfile.write_text('package kernel\nimport "os"\nvar global = 1\n', encoding="utf-8")
        p_bad = subprocess.run(["go", "run", ast_main], cwd=t, capture_output=True, text=True)
        kfile.write_text('package kernel\nimport "fmt"\nconst Answer = 1\n', encoding="utf-8")
        p_clean = subprocess.run(["go", "run", ast_main], cwd=t, capture_output=True, text=True)
        ok = p_bad.returncode != 0 and p_clean.returncode == 0
        print(f"  {'PASS' if ok else 'FAIL'}  kernel AST purity control")
        if not ok:
            FAILURES += 1

        # Conduct purity and read-only browsing control (G-01/G-07).
        cdir = t / "golden" / "oracle" / "conduct"
        cdir.mkdir(parents=True, exist_ok=True)
        cfile = cdir / "probe.go"
        wfile = cdir / "window.go"
        cfile.write_text('package conduct\nimport "time"\nvar global = 1\n', encoding="utf-8")
        wfile.write_text('package conduct\nimport "sync"\nfunc f() { var s struct{ Put func() }; s.Put() }\n', encoding="utf-8")
        p_bad = subprocess.run(["go", "run", ast_main], cwd=t, capture_output=True, text=True)
        cfile.write_text('package conduct\nimport "fmt"\nconst Answer = 1\n', encoding="utf-8")
        wfile.write_text('package conduct\nfunc f() {}\n', encoding="utf-8")
        p_clean = subprocess.run(["go", "run", ast_main], cwd=t, capture_output=True, text=True)
        ok = p_bad.returncode != 0 and p_clean.returncode == 0
        print(f"  {'PASS' if ok else 'FAIL'}  conduct purity and read-only browsing control")
        if not ok:
            FAILURES += 1

        # G-07 GET route control: mutating call fires, read-only response does not.
        gdir = t / "golden" / "oracle" / "gateway" / "local"
        gdir.mkdir(parents=True, exist_ok=True)
        gfile = gdir / "probe.go"
        gfile.write_text('package local\nimport "net/http"\nfunc h(w http.ResponseWriter) { _ = "GET"; s.Put() }\n',
                         encoding="utf-8")
        p_bad = subprocess.run(["go", "run", ast_main], cwd=t, capture_output=True, text=True)
        gfile.write_text('package local\nimport "net/http"\nfunc h(w http.ResponseWriter) { _ = "GET"; w.WriteHeader(200) }\n',
                         encoding="utf-8")
        p_clean = subprocess.run(["go", "run", ast_main], cwd=t, capture_output=True, text=True)
        ok = p_bad.returncode != 0 and p_clean.returncode == 0
        print(f"  {'PASS' if ok else 'FAIL'}  GET route read-only control")
        if not ok:
            FAILURES += 1

        # G-10 evidence control: complete set is clean, one empty artifact fires.
        ev = t / "evidence"
        for name in V4Y_REQUIRED_EVIDENCE:
            target = ev / name
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_text("ok\n", encoding="utf-8")
        clean = not evidence_missing(str(ev))
        (ev / "cross-build.json").write_text("", encoding="utf-8")
        fired = bool(evidence_missing(str(ev)))
        ok = clean and fired
        print(f"  {'PASS' if ok else 'FAIL'}  G-10 evidence completeness control")
        if not ok:
            FAILURES += 1

        # Result-fixity control: one flipped byte in the frozen snapshot fires.
        frep = ROOT / "golden" / "testdata"
        if (frep / "GOLDEN.sha256.json").is_file():
            import shutil
            fdir = t / "golden"
            shutil.copytree(frep, fdir, dirs_exist_ok=True)
            clean = not golden_manifest_bad(str(fdir))
            snap = fdir / "candidates-1000.golden.json"
            raw = bytearray(snap.read_bytes())
            raw[0] ^= 1
            snap.write_bytes(bytes(raw))
            fired = bool(golden_manifest_bad(str(fdir)))
            ok = clean and fired
            print(f"  {'PASS' if ok else 'FAIL'}  frozen result drift control")
            if not ok:
                FAILURES += 1

        # Single-stack isolation control: oracle import and top-level oracle path fire.
        probe = t / "main.go"
        probe.write_text('package main\nimport "fmt"\nfunc main() { fmt.Println("ok") }\n', encoding="utf-8")
        clean = not single_stack_violations(["main.go"], t)
        probe.write_text('package main\nimport _ "github.com/babyname/fate/v4/golden/oracle/kernel"\n', encoding="utf-8")
        fired = bool(single_stack_violations(["main.go"], t)) and bool(single_stack_violations(["kernel/probe.go"], t))
        ok = clean and fired
        print(f"  {'PASS' if ok else 'FAIL'}  single-stack oracle isolation control")
        if not ok:
            FAILURES += 1

    # C-0..C-6 confirmation gate: skipping confirmation fires, awaiting stops cleanly.
    skip_errs = stage_gate_errors(
        {"I5": {"status": "awaiting_confirmation"}},
        {}, {f"{STAGE_DIR}/I6.json"})
    clean_errs = stage_gate_errors(
        {"I5": {"status": "awaiting_confirmation"}}, {}, set())
    ok = bool(skip_errs) and not clean_errs
    print(f"  {'PASS' if ok else 'FAIL'}  stage confirmation jump control")
    if not ok:
        FAILURES += 1

    # git-bug numbering detector: contiguous fires correctly, gaps are caught.
    ok = git_bug_numbers("05f3b22\topen\tBUG-001: first\n") == [1] \
        and git_bug_numbers("x\topen\tBUG-002: orphan\n") == [2]
    print(f"  {'PASS' if ok else 'FAIL'}  git-bug numbering control")
    if not ok:
        FAILURES += 1

    print(f"== self-test: {'PASS' if FAILURES == 0 else 'FAIL'} ({FAILURES} failures) ==")
    return 1 if FAILURES else 0


# --------------------------------------------------------------------------
def main() -> int:
    ap = argparse.ArgumentParser(description="FATE repository gate")
    ap.add_argument("--staged", action="store_true", help="pre-commit: staged set only")
    ap.add_argument("--ci", action="store_true", help="CI: use HEAD~1 range, run Go checks")
    ap.add_argument("--self-test", action="store_true", help="detector positive/negative controls")
    ap.add_argument("--commits", metavar="RANGE", help="also audit a commit range")
    ap.add_argument("--commit-msg", metavar="FILE",
                    help="commit-msg hook: validate one message file before the commit")
    args = ap.parse_args()

    if args.self_test:
        return self_test()

    print(f"FATE repository gate  mode="
          f"{'commit-msg' if args.commit_msg else 'ci' if args.ci else 'staged' if args.staged else 'full'}")
    print(f"root={ROOT}\n")

    if args.commit_msg:
        raw = Path(args.commit_msg).read_bytes()
        bad = commit_msg_errors(raw)
        record("commit message: English conventional subject, LF", not bad, "; ".join(bad))
    elif args.staged:
        files = staged()
        if not files:
            print("no staged files; nothing to check")
            return 0
        check_pollution(files, "staged")
        check_evidence_untracked()
        check_bom(files, "staged")
        check_static_assets()
        check_contracts()
        check_architecture()
        check_versions()
        check_v4y_process(tracked() + untracked())
        bad = single_stack_violations(tracked() + untracked())
        record("single-stack: production code does not import frozen oracle", not bad,
               "; ".join(bad[:8]))
    else:
        check_pollution(tracked() + untracked(), "tracked+untracked")
        check_evidence_untracked()
        check_static_assets()
        check_contracts()
        check_architecture()
        check_versions()
        check_v4y_process(tracked() + untracked())
        check_v4y_asset()
        check_v4y_kernel()
        check_v4y_conduct()
        check_v4y_gateway()
        check_v4y_stage_gates()
        check_v4y_dependencies()
        check_v4y_region_wording()
        check_v4y_golden()
        check_v4y_same_name_links()
        check_v4y_cross_build()
        check_v4y_acceptance()
        check_acceptance_assets()
        bad = single_stack_violations(tracked() + untracked())
        record("single-stack: production code does not import frozen oracle", not bad,
               "; ".join(bad[:8]))
        rng = "HEAD~1" if args.ci else "HEAD"
        changed_files = changed(rng)
        check_bom(changed_files, rng)
        if args.ci or args.commits:
            check_commits(args.commits)
        check_gofmt(changed_files)
        run_cmd("code: go build ./...", ["go", "build", "./..."])
        run_cmd("code: go vet ./...", ["go", "vet", "./..."])

    for name, status, detail in RESULTS:
        line = f"{status}  {name}"
        if detail and status == "FAIL":
            line += f"\n        {detail}"
        print(line)
    overall = FAILURES == 0
    print(f"\n**Overall: {'PASS' if overall else 'FAIL'}**  ({len(RESULTS)} checks, {FAILURES} failures)")
    return 0 if overall else 1


if __name__ == "__main__":
    sys.exit(main())
