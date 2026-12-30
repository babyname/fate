#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Generate v4.y stage gate reports from recorded acceptance evidence."""
import json
import subprocess
from pathlib import Path

OUT = Path("tests/acceptance/v4.4.0/evidence/stage-gates")
OUT.mkdir(parents=True, exist_ok=True)
HEAD = subprocess.check_output(["git", "rev-parse", "--short", "HEAD"], text=True).strip()
AUTH_INIT = "开发使用分支->开发->合并main的流程...如果没有问题,进入下一步"
ROWS = [
    ("I0", "需求冻结", "R-01..R-16 每条有可判定验收口径", AUTH_INIT, "60afacf",
     ["docs/requirements/V4Y_REQUIREMENTS.md"]),
    ("I1", "契约与基线", "追踪矩阵覆盖全部需求,门禁反例自证", AUTH_INIT, "60afacf",
     ["docs/design/V4Y_DESIGN.md", "docs/design/V4Y_DEPENDENCY_LAYERS.md"]),
    ("I2", "L1 只读资产层", "G-04 通过", "可以，进入 I3 核 kernel/", "f0a1506",
     ["tests/acceptance/v4.4.0/evidence/asset-test.log",
      "tests/acceptance/v4.4.0/evidence/assetctl-gate.json"]),
    ("I3", "L2 纯评估核", "G-01/G-02/G-03/G-05/G-06 通过", "可以，进入 I4", "82f5889",
     ["tests/acceptance/v4.4.0/evidence/kernel-test.log"]),
    ("I4", "L3 有界编排", "G-07 通过,真实端到端验收", "可以，进入 I5", "81c1d20",
     ["tests/acceptance/v4.4.0/evidence/conduct-test.log",
      "tests/acceptance/v4.4.0/evidence/conduct-e2e.json"]),
    ("I5", "L4 三入口适配", "三入口同输入结果一致", "确认了，放行 I6", "5dfb75b",
     ["tests/acceptance/v4.4.0/evidence/gateway-test.log",
      "tests/acceptance/v4.4.0/evidence/gateway-e2e.json"]),
    ("I6", "门禁与发布", "全部 G-01..G-10 + 交叉构建,门禁全绿、证据落盘、版本一致", "", HEAD,
     ["tests/acceptance/v4.4.0/evidence/cross-build.json",
      "tests/acceptance/v4.4.0/evidence/gate-full.log",
      "tests/acceptance/v4.4.0/evidence/gate-self-test.log",
      "tests/acceptance/v4.4.0/evidence/gate-ci.log",
      "tests/acceptance/v4.4.0/evidence/acceptance.json"]),
]
for stage, title, criteria, quote, commit, evidence in ROWS:
    rep = {"stage": stage, "title": title, "criteria": criteria,
           "commit": commit, "evidence": evidence,
           "status": "confirmed" if quote else "awaiting_confirmation"}
    if quote:
        rep["user_authorization"] = quote
    else:
        rep["blocking_defect"] = "BUG-001" if stage == "I5" else "BUG-002"
    (OUT / f"{stage}.json").write_text(
        json.dumps(rep, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
print("WROTE", len(ROWS))
