# 界面截图

README 引用的截图实体全部保存在本目录，均来自**真实运行中的 Web 界面**（v4.4.0），不是设计稿或占位图。

| 文件 | 内容 |
|------|------|
| `home.png` | 首页：姓氏、出生日期时刻、性别、诗词模式输入与「开始命名」 |
| `results.png` | 命名结果：精选好名、更多推荐与候选名册入口 |
| `table.png` | 表格视图：候选名逐项对比、两位小数评分、五格吉凶列与查同名入口 |
| `cards.png` | 卡片视图：字义、五行、五格吉凶与查同名入口 |
| `detail.png` | 详情弹窗：五行分析（计分/参考口径全量）、生肖喜忌用字资产与四柱 |
| `detail-zhouyi.png` | 详情弹窗底部：五维评分明细、周易本卦/变卦/大象/爻辞与综合解读 |

## 重新生成

截图由可复现脚本捕获，使用 Chromium DevTools Protocol，无需额外测试框架（Node 22+ 自带 WebSocket）：

```bash
# 1. 启动服务（另开终端）
go run ./cmd/server

# 2. 捕获六张截图（需本机安装 Chrome 或 Edge）
node scripts/capture-screenshots.mjs
```

脚本会真实调用 `POST /api/v1/generate` 创建任务，再依次渲染首页、结果页、表格视图、卡片视图与详情弹窗，并对详情中的命理参考字段、生肖资产版本、两位小数评分和周易卦象做 DOM 断言。可用环境变量覆盖：`FATE_BASE`（服务地址）、`CHROME_PATH`（浏览器路径）、`CDP_PORT`（调试端口）、`FATE_SURNAME`、`FATE_BORN`、`FATE_SEX`（示例输入）。

如果界面结构变化导致脚本找不到目标控件或断言失败，脚本会直接失败并打印原因，避免静默产出空白截图。
