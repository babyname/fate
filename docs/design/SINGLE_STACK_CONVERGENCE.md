# 单栈收敛设计契约

> 决策：用户于 2026-12-30 拍板方案 B（在文档/脚本归档基础上收敛双栈代码为单栈）。
> 适用范围：`v4.4.0` 公开 CE 仓；`AGENTS.md` §2 算法契约与结果固定契约不变。

## 1. 唯一生产栈

生产代码仅保留一条实现链路，目录与职责如下：

| 层 | 目录 | 职责 |
|---|---|---|
| 启动层 | 三个可执行入口：Web 服务、控制台、字库构建 | 本地运行与数据初始化 |
| 接入层 | HTTP 处理器与 Go SDK 门面 | 7 个 `/v1` 端点与程序库调用 |
| 编排层 | 命名服务与会话 | 有界生成、渐进推送、请求缓存 |
| 评估层 | 分析、评分、五格、五行、筛选、排盘 | 可解释评分与消歧 |
| 只读资产层 | `asset/` | 版本化只读资产（`asset/zodiac`、`asset/poetry`）与清单校验 |
| 支撑层 | 配置、数据库、字库与静态资源 | 纯 Go SQLite 与嵌入式资源 |

`asset/` 因同时承载生产详情所需的生肖忌字资产与诗词出处资产，保留为唯一共享只读资产层，不构成第二套引擎。

## 2. 冻结基线校验器（只读参考实现）

`golden/testdata/GOLDEN.sha256.json` 冻结的 1000 条候选由 `conduct.Run` 在 40 字固定字库上生成，属 `AGENTS.md` §2 结果固定契约，**禁止重冻结、禁止变更输出字节**。为使顶层目录仅呈现一条生产栈，将该参考实现整体收拢到 `golden/oracle/`：

```
golden/
├── testdata/                    # 冻结基线（原位不动）
└── oracle/                      # 只读校验器，不参与生产构建
    ├── astcheck/                # 原 scripts/astcheck
    ├── kernel/ conduct/ gateway/
    ├── cmd/                     # assetctl / conductctl / entrycheck / local / namebook / goldenctl
    └── testdata/                # 原 asset/testdata（40 字校验字库）
```

隔离规则（落成门禁断言）：

1. 生产栈包不得导入 `github.com/babyname/fate/v4/golden/oracle/...`。
2. 顶层不得存在 `kernel/`、`conduct/`、`gateway/`、`cmd/{assetctl,conductctl,entrycheck,local,namebook,goldenctl}`、`scripts/astcheck`。
3. `golden/testdata/` 内容与 `GOLDEN.sha256.json` 逐字节保持冻结；`go run ./golden/oracle/cmd/goldenctl -mode verify` 仍为结果固定门禁入口。

## 3. 文档与脚本归档（方案 A 并入）

- `docs/` 下历史设计档案迁入 `docs/archive/`；当前契约文档保留原位。
- `scripts/` 按门禁、验收、资产生成、一次性维护分组；不删除可复现验收入口。
- 无调用空目录与忽略的遗留目录已清理。

## 4. 验收不变量

- `python scripts/check_repo.py`（全量 / `--staged` / `--ci` / `--self-test`）全绿，且新增单栈隔离断言的必中/必不中反例。
- `go run ./golden/oracle/cmd/goldenctl -mode verify` 1000 条候选逐字节一致。
- `scripts/accept_v4y.py`、`scripts/verify-release.sh`、`scripts/verify-examples.sh` 与真实 Web HTTP 验收全绿。
