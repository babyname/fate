#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Create a bug in git-bug via the webui GraphQL API, then read it back.

git-bug is the sole authority for issue numbers, existence, status and
discussion. This script is the only supported creation entry point:

    python scripts/bug_create.py --title "<plain title>" --body-file <path>

The number is derived from the maximum BUG-N in existing git-bug titles plus
one; no number is accepted from the caller. A creation is not complete until
repository.bug(prefix) returns a non-empty humanId, title, status and message.

Optional --url reuses an already running webui; otherwise the script launches
a temporary loopback webui on a free port and terminates it on exit.
"""
from __future__ import annotations

import argparse
import json
import re
import socket
import subprocess
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
TITLE_RE = re.compile(r"BUG-(\d{3,})")


def free_port() -> int:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as sock:
        sock.bind(("127.0.0.1", 0))
        return sock.getsockname()[1]


def graphql(url: str, query: str, variables: dict | None = None) -> dict:
    body = json.dumps({"query": query, "variables": variables or {}}).encode("utf-8")
    req = urllib.request.Request(
        url, data=body, headers={"Content-Type": "application/json"}, method="POST"
    )
    with urllib.request.urlopen(req, timeout=10) as resp:
        payload = json.loads(resp.read().decode("utf-8"))
    if payload.get("errors"):
        raise RuntimeError(f"GraphQL error: {payload['errors']}")
    return payload.get("data") or {}


def wait_ready(url: str, timeout: float = 15.0) -> None:
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        try:
            graphql(url, "{ repository { name } }")
            return
        except (urllib.error.URLError, RuntimeError, TimeoutError, OSError):
            time.sleep(0.15)
    raise RuntimeError(f"git-bug webui did not become ready at {url}")


def all_titles(url: str) -> list[str]:
    data = graphql(url, "{ repository { allBugs(first: 1000) { nodes { title } } } }")
    nodes = (data.get("repository") or {}).get("allBugs", {}).get("nodes") or []
    return [n.get("title", "") for n in nodes]


def next_number(titles: list[str]) -> int:
    nums = [int(m.group(1)) for t in titles for m in TITLE_RE.finditer(t)]
    return max(nums, default=0) + 1


def read_back_by_title(url: str, full_title: str) -> dict:
    """Resolve a created bug by exact title, then read its details via humanId.

    git-bug v0.12 uses a short-object-id humanId; repository.bug(prefix) matches
    that id prefix, not the BUG-N token in the title.
    """
    data = graphql(url, "{ repository { allBugs(first: 1000) { nodes { humanId title status } } } }")
    nodes = (data.get("repository") or {}).get("allBugs", {}).get("nodes") or []
    match = next((n for n in nodes if n.get("title") == full_title), None)
    if not match:
        raise RuntimeError(f"read-back failed: title not found: {full_title}")
    query = """query($prefix: String!) {
      repository {
        bug(prefix: $prefix) {
          humanId
          title
          status
          comments(first: 1) { nodes { message } }
        }
      }
    }"""
    detail = (graphql(url, query, {"prefix": match["humanId"]}).get("repository") or {}).get("bug") or {}
    if detail.get("title") != full_title:
        raise RuntimeError(f"read-back title mismatch: {detail!r}")
    return detail


def create(url: str, title: str, body: str) -> dict:
    number = next_number(all_titles(url))
    prefix = f"BUG-{number:03d}"
    full_title = f"{prefix}: {title}"
    mutation = """mutation($title: String!, $message: String!) {
      bugCreate(input: {title: $title, message: $message}) {
        bug { humanId title status }
      }
    }"""
    graphql(url, mutation, {"title": full_title, "message": body})
    found = read_back_by_title(url, full_title)
    comments = (found.get("comments") or {}).get("nodes") or []
    if not comments or not str(comments[0].get("message", "")).strip():
        raise RuntimeError(f"read-back body empty for {prefix}")
    return {
        "humanId": found["humanId"],
        "title": found["title"],
        "status": found["status"],
        "body_chars": len(comments[0]["message"]),
    }


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--url", help="Existing git-bug webui GraphQL URL")
    parser.add_argument("--title", required=True, help="Title without BUG-N prefix")
    parser.add_argument("--body-file", help="UTF-8 file with full bug body (required for create)")
    parser.add_argument("--read-back", action="store_true",
                        help="Only verify an existing BUG-N title instead of creating")
    args = parser.parse_args()

    if args.read_back:
        number = int(TITLE_RE.search(args.title).group(1)) if TITLE_RE.search(args.title) else 0
        if not number:
            print("--read-back requires a BUG-N title", file=sys.stderr)
            return 2
        proc = None
        if args.url:
            url = args.url.rstrip("/")
            if not url.endswith("/graphql"):
                url += "/graphql"
        else:
            port = free_port()
            url = f"http://127.0.0.1:{port}/graphql"
            proc = subprocess.Popen(
                ["git-bug", "webui", "--no-open", "-p", str(port)],
                cwd=str(ROOT), stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
            )
        try:
            wait_ready(url)
            prefix = f"BUG-{number:03d}"
            match = next((t for t in all_titles(url) if t.startswith(prefix + ":")), None)
            if not match:
                raise RuntimeError(f"read-back failed: {prefix} not in git-bug")
            found = read_back_by_title(url, match)
            comments = (found.get("comments") or {}).get("nodes") or []
            if not comments or not str(comments[0].get("message", "")).strip():
                raise RuntimeError(f"read-back body empty for {prefix}")
            print(json.dumps({"humanId": found["humanId"], "title": found["title"],
                              "status": found["status"],
                              "body_chars": len(comments[0]["message"])}, ensure_ascii=False))
            return 0
        finally:
            if proc is not None:
                proc.terminate()
                try:
                    proc.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    proc.kill()

    if not args.body_file:
        print("--body-file is required for creation", file=sys.stderr)
        return 2
    if TITLE_RE.search(args.title):
        print("title must not include a BUG-N number", file=sys.stderr)
        return 2
    body_path = Path(args.body_file)
    if not body_path.is_file():
        print(f"body file not found: {body_path}", file=sys.stderr)
        return 2
    body = body_path.read_text(encoding="utf-8").strip()
    if not body:
        print("body file is empty", file=sys.stderr)
        return 2

    proc = None
    if args.url:
        url = args.url.rstrip("/")
        if not url.endswith("/graphql"):
            url += "/graphql"
    else:
        port = free_port()
        url = f"http://127.0.0.1:{port}/graphql"
        proc = subprocess.Popen(
            ["git-bug", "webui", "--no-open", "-p", str(port)],
            cwd=str(ROOT), stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
        )
    try:
        wait_ready(url)
        result = create(url, args.title, body)
        print(json.dumps(result, ensure_ascii=False))
        return 0
    finally:
        if proc is not None:
            proc.terminate()
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                proc.kill()


if __name__ == "__main__":
    sys.exit(main())
