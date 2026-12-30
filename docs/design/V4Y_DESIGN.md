# v4.y 从零设计契约

> 目标版本：`v4.y`（v4.4.0 系列）
> 唯一输入：`docs/requirements/V4Y_REQUIREMENTS.md`（R-01…R-17）
> 零参考声明：本文件的内容仅由上列需求推导。目录、包、类型、字段、端点、流程与门禁均为本次新建，不沿用任何既有实现的结构与命名。

---

## 1. 需求 → 设计追踪矩阵

| 需求 | 设计落点 | 关键机制 |
|---|---|---|
| R-01 命名生成 | `kernel.Evaluate`、`conduct.Run` | 规格驱动的候选构造与结果封装 |
| R-02 可解释评分 | `kernel.ScoreLedger` | 分项明细与总分同源，禁止二次重算 |
| R-03 多维文化评估 | `golden/oracle/kernel/aspects/*` | 五个独立切面，权重集中于唯一声明 |
| R-04 确定性 | `kernel` 纯函数边界 + golden 基线 | 无时钟、无随机、无全局可变状态；稳定次序键 |
| R-05 有界性与可观测性 | `conduct.Window` | 预算硬上限、显式截断标记、空集原因 |
| R-06 单一口径 | `kernel` 四处唯一定义（笔画/判定/权重/默认规格） | 全链路共用同一值对象 |
| R-07 本地运行与隐私 | `kernel` + `conduct` 禁网络导入 | 断网可用，无用户数据外发 |
| R-08 版本化字库与质量门槛 | `asset/` + `asset/manifest` | 版本、校验和、字段填充率下限、发布阻断 |
| R-09 字义与出处可追溯 | `asset.LexiconView` + `kernel.Citation` | 展示属性直接引用资产记录，出处须可解析 |
| R-10 三种使用入口 | `golden/oracle/gateway/cli`、`golden/oracle/gateway/local`、`golden/oracle/gateway/sdk` | 共用 `conduct.Run`，仅做 DTO 映射 |
| R-11 候选浏览与对比 | `conduct.Window` 游标与分页 | GET 幂等、取尽返回空数组、无副作用 |
| R-12 外部同名查询辅助 | `golden/oracle/gateway/local` 前端辅助 | 仅复制与跳转，记录留本机 |
| R-13 自动化验收 | `tests/acceptance/<version>/evidence/` | 真实退出码/状态码/响应体/日志落盘 |
| R-14 可执行门禁 | `scripts/check_repo.py` G-01…G-10 | 每条配 `--self-test` 必中/必不中反例 |
| R-15 合规表述 | 文案词表门禁 | 地区规范全称校验 |
| R-16 自研依赖包协同维护 | `docs/design/V4Y_DEPENDENCY_LAYERS.md` | L0 基座层、版本矩阵、发布顺序、无本地路径耦合 |
| R-17 生肖喜忌资产、评分可区分度与参考口径全量展示 | `asset/zodiac/`、`golden/oracle/kernel/aspects/zodiac.go`、Web 评分与候选表、详情展示 | 版本化生肖忌/喜字资产、用字级细粒度评分、稳定二级排序、计分/参考口径显式标注 |

---

## 2. 本质与核心不变量

引擎的唯一职责是从「个人条件 + 只读字库 + 显式规格」推导出「可解释、可比较、有界的候选名册」：

```
Evaluate(Profile, LexiconView, Specification) → immutable Book
```

由此推出四条不可妥协的性质（对应 R-04/R-05/R-06/R-07）：

1. **纯核无副作用**：`Evaluate` 不读写磁盘、不发起网络、不读系统时钟、不使用包级可变变量。
2. **预算先于计算**：任何输入下评估量有硬上限，触达上限必须可观测，不静默放宽。
3. **口径单点定义**：笔画、吉凶档位、权重、默认规格各只有一处定义，所有入口共用。
4. **解释与分数同源**：`ScoreLedger` 同时产出数值与理由，展示层只读，不重算。

---

## 3. 分层与依赖方向（全新划分）

```
┌─ L4 接入适配层 golden/oracle/gateway/ ─────────────────────────────────────┐
│  cli/      命令行：参数解析、表格/文本输出                    │
│  local/    本地 HTTP + 内嵌 Web：DTO 映射、路由、幂等读取     │
│  sdk/      程序库门面：构造引擎、暴露 RunRequest/Book         │
└───────────────────────┬──────────────────────────────────────┘
                        │ 仅依赖 L3
┌─ L3 编排层 golden/oracle/conduct/ ──┴──────────────────────────────────────┐
│  Run        条件解析与校验，组装 Profile                      │
│  Window     有界评估调度、分页与游标探索、预算与截断观测      │
│  Ledger     结果暂存（上限 + 过期），只供浏览，不参与评分     │
└───────────┬─────────────────────────────────┬────────────────┘
            │ 仅依赖 L2 与 L1                  │ 仅依赖 L1
┌─ L2 评估核 golden/oracle/kernel/ ─┴───────────────┐  ┌────┴───────────────┐
│  spec/        Specification 值对象  │  │ asset/  (L1)       │
│  measure/     笔画与档位唯一定义     │  │  LexiconView 只读   │
│  aspects/     五行/数理/音韵/字义/生肖│  │  MANIFEST 清单     │
│  ledger/      ScoreLedger 与 Citation│  │  版本化资产文件     │
│  evaluate.go  Evaluate 纯函数        │  └────────────────────┘
└───────────┬─────────────────────────┘
            │ 仅依赖 L0 提供的纯计算能力
┌─ L0 外部基座 deps/ ─┴────────────────────────────────────────┐
│  自研第三方包（历法、易理）与通用第三方库                     │
│  详见 docs/design/V4Y_DEPENDENCY_LAYERS.md                   │
└──────────────────────────────────────────────────────────────┘
```

**单向依赖规则**：`L4 → L3 → {L2, L1} → L0`。禁止反向依赖、跨层直连与 L2/L3 中的存储框架或网络框架导入。

> 单栈收敛后，以下 L2–L4 目录作为冻结结果基线的只读校验器封存于 `golden/oracle/`；生产代码仅保留唯一实现链路，`asset/` 为共享只读资产层。详见 `docs/design/SINGLE_STACK_CONVERGENCE.md`。

目录契约（全部为本次新建命名，与既有目录不重合；实际位置在 `golden/oracle/` 下）：

```
golden/oracle/kernel/
├── spec/         Specification、With* 不可变构造器、DefaultSpecification()
├── measure/      StrokeScale、VerdictTier 唯一枚举
├── aspects/      element / numerology / phonetics / semantics / zodiac
├── ledger/       ScoreLedger、Citation、Entry、Book
└── evaluate.go   Evaluate(...)
asset/
├── lexicon/      <asset-version>.json（只读、不可变）
├── MANIFEST.json 版本、记录数、sha256、字段填充率下限
└── view.go       LexiconView 按属性建只读内存索引
golden/oracle/conduct/
├── run.go        RunRequest → Profile → Book
├── window.go     预算、游标、分页、截断观测
└── ledger.go     有上限、有期限的结果暂存
golden/oracle/gateway/
├── cli/          CLI 适配
├── local/        本地 HTTP 与内嵌界面
└── sdk/          程序库门面
tests/acceptance/<version>/evidence/
```

---

## 4. 单一真相源契约（R-06）

| 真相 | 唯一载体 | 禁止行为 |
|---|---|---|
| 维度权重 | `golden/oracle/kernel/spec/weights.go`，归一化约束 `sum == 1` | 其它位置出现权重字面量 |
| 吉凶档位与分值 | `golden/oracle/kernel/measure/verdict.go` 精确枚举 | 子串匹配或近似判定 |
| 笔画口径 | `golden/oracle/kernel/measure/stroke.go` 贯穿构造、评估、展示 | 入口层直接取用资产原始字段 |
| 默认规格 | `golden/oracle/kernel/spec.DefaultSpecification()` | 入口层自行拼装默认值 |
| 规格不可变 | `With*` 返回新值对象 | 导出 `Set*` 变更方法 |
| 资产契约 | `asset/MANIFEST.json` | 运行期修改资产或绕过清单校验 |

---

## 5. 数据与资产契约（R-08 / R-09）

资产文件格式（本次新定义，字段命名与既有文件不同）：

```json
{
  "glyph": "例",
  "strokes": { "modern": 8, "traditional": 8, "classical": 8 },
  "element": "木",
  "readings": ["lì"],
  "sense": "……",
  "admissible": true,
  "tier": "common",
  "variants": [],
  "attribution": []
}
```

- `asset/MANIFEST.json` 记录：`asset_version`、`record_count`、`sha256`、每个字段的**填充率下限**。
- 加载或发布时校验实际填充率；任一关键字段低于下限即失败，并输出字段名与实测值。
- `Citation` 只允许引用 `LexiconView` 中实际存在的条目；无条目时不生成出处展示。
- 资产为只读版本化文件，随版本整体替换，不做增量就地修改。

**生肖喜忌字资产（R-17）**：独立版本化只读资产 `asset/zodiac/`，不改动字库 `character` 表，因此 `DB_VERSION` 保持不变；资产自身版本由 `MANIFEST.json` 独立声明。每条生肖记录包含 `branch`、`zodiac`、`taboo_glyphs`、`favored_glyphs`、`coverage`（`favored_covered: bool`）、`source`；`OpenZodiac` 校验 sha256、记录数与来源非空。未覆盖喜字的生肖显式标记 `favored_covered=false`，评分只使用已核验数据，不虚构喜字。资产通过 `RunRequest.ZodiacTaboo` → `kernel.Profile.ZodiacTaboo` 显式注入 `kernel.Evaluate`，保持纯核无 IO。

---

## 6. 评估与编排流程（R-01…R-05 / R-11）

```
1. Resolve:  RunRequest 校验 → 不可变 Profile；非法输入显式报错
2. Scope:    按 Specification 计算合法笔画组合，确定候选空间
3. Budget:   conduct.Window 建立评估预算上限与确定性优先级
4. Evaluate: kernel.Evaluate 逐项产出 Entry{Score, ScoreLedger, Citation}
             触达预算上限 → 确定性截断，记录 evaluated_count 与 truncated
5. Rank:     全局稳定排序（score desc, glyph1 asc, glyph2 asc）
6. Present:  Book 不可变；分页与游标读取只从 Book 切片，不改状态
```

- **显式档位策略**：`Relaxation = None | Balanced | Wide`，默认 `None`；无候选返回空集合与原因，响应中返回实际档位，不静默放宽。
- **浏览语义**：分页使用页码，探索使用游标；两者对同一 `Book` 均幂等；取尽返回空数组与结束标记，不返回 `null`。
- **读取无副作用**：所有 GET 只读；浏览不写任务状态。
- **评分可区分度（R-17）**：Web 评估链路保留两位小数精度，分项细化到用字级因素（喜忌命中、生肖喜忌字、字义/常用度、笔画均衡、声调曲线与诗词标记）；候选表使用与输入顺序无关的二级排序键（总分 → 五格 → 文化 → 音韵 → 字序）。
- **命理参考口径（R-17）**：详情全量展示 `ri_zhu_qiang_ruo`、`tiao_hou_shen`、`yong_shen`、`chou_shen`、`geju_name`、`analysis`，并标注「平衡法参与计分」与「格局法/仇神仅作参考」。

---

## 7. 接入契约（R-10 / R-07 / R-12）

### 程序库门面

```go
engine := fate.NewEngine(asset.Open("asset/lexicon/v1.json"), kernelspec.DefaultSpecification())
book, err := engine.Run(ctx, fate.RunRequest{Surname: "...", BornAt: "...", Sex: "..."})
```

### 本地 HTTP（仅binding本机）

| Method | Path | 语义 |
|---|---|---|
| `POST` | `/namebooks` | 创建一次生成，返回 `{id, status:"queued"}` |
| `GET` | `/namebooks/{id}` | 状态、评估量、是否截断、错误 |
| `GET` | `/namebooks/{id}/entries` | 只读分页 `?page=&size=` |
| `GET` | `/namebooks/{id}/window` | 只读游标 `?cursor=&limit=` |
| `GET` | `/lexicon/{glyph}` | 单字资产记录 |
| `GET` | `/health` | 程序版本、资产版本、状态 |

- 未知字段返回 400；`avoid_glyphs` / `require_glyphs` 为 JSON 数组。
- 结果暂存有 TTL、并发上限与取消入口。
- 同名查询辅助仅复制全名与跳转官方入口；默认全国入口，省份入口折叠展开，不采集或存储查询结果。

---

## 8. 可执行门禁矩阵（R-13 / R-14）

全部断言落在 `scripts/check_repo.py`，每条配 `--self-test` 必中/必不中反例：

| 编号 | 断言 | 实现 | 需求 |
|---|---|---|---|
| G-01 | `golden/oracle/kernel/` 与 `golden/oracle/conduct/` 禁存储/网络/系统时钟导入 | Go AST `ast.ImportSpec` 白名单 | R-04/R-07 |
| G-02 | `golden/oracle/kernel/` 禁包级可变变量 | Go AST `var` 检查（`const` 允许） | R-04 |
| G-03 | 权重、档位、笔画、默认规格单点定义 | 字面量与禁用匹配模式扫描 + AST | R-03/R-06 |
| G-04 | 资产清单与填充率下限 | `asset validate --gate` | R-08/R-09 |
| G-05 | 预算上限与截断可观测 | golden 用例 + 预算常量断言 | R-05 |
| G-06 | 确定性 | 同输入序列化字节级一致 | R-04 |
| G-07 | GET 无副作用 | 路由方法与写入调用 AST 检查 | R-11 |
| G-08 | 依赖方向与自研包版本锁定 | `go.mod` 兄弟目录 `replace` 禁入 + 版本矩阵校验 | R-16 |
| G-09 | 地区表述规范 | 文案词表扫描 | R-15 |
| G-10 | 验收证据齐备 | `tests/acceptance/<version>/evidence/` 文件与退出码校验 | R-13 |

---

## 9. 实现顺序（需求 → 设计 → 实现）

| 阶段 | 交付 | 完成判据 |
|---|---|---|
| I0 需求冻结 | 本需求包评审通过 | 每条需求有可判定验收口径 |
| I1 契约与基线 | 本设计契约 + golden 基线 | 追踪矩阵覆盖全部需求，门禁反例自证 |
| I2 L1 资产 | `asset/` 与清单校验工具 | G-04 通过 |
| I3 L2 评估核 | `golden/oracle/kernel/` 纯函数与维度切面 | G-01/G-02/G-03/G-05/G-06 通过 |
| I4 L3 编排 | `golden/oracle/conduct/` 预算、游标、暂存 | G-07 通过，真实端到端验收 |
| I5 L4 适配 | `golden/oracle/gateway/` 三入口 | 三入口同输入结果一致 |
| I6 门禁与发布 | 全部 G-01…G-10 + 交叉构建 | 门禁全绿、证据落盘、版本一致 |

### 9.1 阶段确认门禁（C-0…C-6）

每个阶段完成判据通过后，必须执行确认门禁，不得自动连续推进：

| 门禁 | 落点 | 判据 |
|---|---|---|
| C-0…C-6 | `tests/acceptance/v4.4.0/evidence/stage-gates/<stage>.json` | 阶段报告含真实门禁结果、证据路径、状态 `awaiting_confirmation` 与报告 SHA-256 |
| 用户确认 | 同目录 `<stage>.approval.json` | 仅用户明确确认后写入；`decision: approve` 且 `target_report_sha256` 与阶段报告一致 |
| 跳跃阻断 | `scripts/check_repo.py::check_v4y_stage_gates` | 存在 I(n+1) 报告或实现制品而 I(n) 无批准记录即 FAIL；未确认阶段须有 git-bug 未关闭缺陷 |

**禁止跳跃**：未完成 I0/I1 不得进入实现；未通过对应门禁不得宣称阶段完成；未获用户确认不得进入下一阶段。缺陷唯一载体为 git-bug，建号与回读按 `scripts/bug_create.py` 执行。

### 9.2 结果固定与依赖正确性验证（R-04 / R-13 / R-16）

「结果固定」指同一输入与资产版本下，生成结果逐字节不变；任何代码、资产或自研依赖包变更导致结果变化，均视为待评估漂移，不得静默接受。

| 项 | 冻结口径 |
|---|---|
| 固定输入 | 姓氏「林」、生日 `1995-08-15T10:30:00+08:00`（由依赖包显式派生年柱地支与四柱，不读系统时钟）、偏好五行 `水,木` |
| 只读资产 | `golden/testdata/lexicon-1000.json`，40 字，清单版本 `lexicon-golden-1000-1`，经 G-04 校验 |
| 评估规格 | 笔画 `[1,64]`、`TopK=1000`、`MaxEvaluations=1560`，产出 1000 条完整候选与分项账本 |
| 结果快照 | `golden/testdata/candidates-1000.golden.json` |
| 依赖正确性 | `golden/testdata/dependencies.golden.json`：春节公历日期（2020–2027）、四柱、立春生肖分界、节气、64 卦序与权威卦名、八卦五行、定种子起卦 |
| 指纹清单 | `golden/testdata/GOLDEN.sha256.json`：快照 SHA-256、输入指纹、依赖锁定版本 |

判据由 `golden/oracle/cmd/goldenctl -mode verify` 与 `scripts/check_repo.py::check_v4y_golden` 执行：23 项权威值断言、同输入双次运行逐字节一致、快照与清单 SHA-256 逐字节一致、依赖版本未漂移；任一失败输出结构化差异报告 `golden-verify.json` 且退出码非 0。

**差异评估与基线更新**：禁止自动覆盖（无 `UPDATE_GOLDEN` 环境变量入口）。首次冻结使用 `-mode freeze`；已冻结基线需变更时，必须先评估差异原因，再以 `-mode approve -reason <评估结论> -approval <审批 JSON>` 提交含 `decision`、`reviewer`、`reason`、`target_sha256` 的审批文件，否则工具拒绝更新。验收脚本内置「篡改一字节必失败」与「无审批禁止更新」两个必中反例。
