// Real user-flow acceptance for the three repeatedly reported issues.
// Uses real mouse input (Radix Tabs requires pointer/mouse events, not .click()).
// Usage: node scripts/verify_user_three_issues_ui.mjs [evidenceDir]
import { spawn, spawnSync } from 'node:child_process';
import { mkdtempSync, writeFileSync, mkdirSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { createServer } from 'node:net';

const CHROME = 'C:/Program Files/Google/Chrome/Application/chrome.exe';
const BASE = process.env.FATE_BASE || 'http://127.0.0.1:18080';
const OUT = process.argv[2] || 'tests/acceptance/v4.4.0/evidence';
mkdirSync(OUT, { recursive: true });
const kill = (proc) => {
  if (proc?.pid != null) {
    spawnSync('taskkill', ['/PID', String(proc.pid), '/T', '/F'], { stdio: 'ignore' });
  }
};

const port = await new Promise((resolve) => {
  const s = createServer();
  s.listen(0, '127.0.0.1', () => { const p = s.address().port; s.close(() => resolve(p)); });
});
const profile = mkdtempSync(join(tmpdir(), 'fate-user-flow-'));
const proc = spawn(CHROME, [
  '--headless=new', '--disable-gpu', '--no-sandbox', '--no-proxy-server',
  `--remote-debugging-port=${port}`, `--user-data-dir=${profile}`,
  '--no-first-run', '--window-size=1440,900', 'about:blank',
], { stdio: 'ignore' });
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
let wsUrl = '';
for (let i = 0; i < 60; i++) {
  try {
    const targets = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();
    const page = targets.find((t) => t.type === 'page' && t.webSocketDebuggerUrl);
    if (page) { wsUrl = page.webSocketDebuggerUrl; break; }
  } catch {}
  await sleep(200);
}
if (!wsUrl) { kill(proc); console.log(JSON.stringify({ passes: false, error: 'CDP_UNAVAILABLE' })); process.exit(1); }

const ws = new WebSocket(wsUrl);
await new Promise((res, rej) => { ws.onopen = res; ws.onerror = rej; });
let seq = 0;
const pending = new Map();
ws.onmessage = (ev) => {
  const m = JSON.parse(ev.data);
  if (m.id && pending.has(m.id)) { pending.get(m.id)(m); pending.delete(m.id); }
};
const send = (method, params = {}) => new Promise((res) => {
  const id = ++seq;
  pending.set(id, res);
  ws.send(JSON.stringify({ id, method, params }));
});
const evaluate = async (expression) => {
  const r = await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true });
  if (r.result?.exceptionDetails) throw new Error('EVAL: ' + JSON.stringify(r.result.exceptionDetails).slice(0, 400));
  return r.result?.result?.value;
};
const shot = async (name) => {
  const s = await send('Page.captureScreenshot', { format: 'png' });
  writeFileSync(join(OUT, name), Buffer.from(s.result.data, 'base64'));
};
const clickAt = async (selectorText) => {
  const rect = await evaluate(`(() => {
    const el = [...document.querySelectorAll('button')].find(x => x.textContent.includes(${JSON.stringify(selectorText)}));
    if (!el) return null;
    const r = el.getBoundingClientRect();
    return { x: r.x + r.width/2, y: r.y + r.height/2 };
  })()`);
  if (!rect) return false;
  for (const type of ['mouseMoved', 'mousePressed', 'mouseReleased']) {
    await send('Input.dispatchMouseEvent', { type, x: rect.x, y: rect.y, button: 'left', clickCount: 1 });
  }
  return true;
};

try {
  await send('Page.enable');
  await send('Runtime.enable');
  await send('Emulation.setDeviceMetricsOverride', { width: 1440, height: 900, deviceScaleFactor: 1, mobile: false });

  // Same-name modal on home page: default direct entry + honest MPS label.
  await send('Page.navigate', { url: BASE + '/' });
  await sleep(1200);
  await clickAt('查同名');
  await sleep(500);
  const sameName = await evaluate(`(() => ({
    text: document.querySelector('[role="dialog"]')?.textContent || '',
    links: [...document.querySelectorAll('[role="dialog"] a')].map(a => ({ text: a.textContent.trim(), href: a.href })),
    selectedScope: [...document.querySelectorAll('[role="dialog"] button[aria-pressed="true"]')]
      .map(b => b.textContent.trim())[0] || '',
  }))()`);
  await shot('user-flow-same-name.png');
  await clickAt('Close');

  // Home -> generate: real form submission and progressive insertion timeline.
  await evaluate(`(() => {
    const surname = [...document.querySelectorAll('input')].find(i => i.placeholder && i.placeholder.includes('姓氏'));
    Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'value').set.call(surname, '李');
    surname.dispatchEvent(new Event('input', { bubbles: true }));
    return true;
  })()`);
  await clickAt('选择出生日期与时刻');
  await sleep(200);
  await clickAt('此刻');
  await sleep(300);
  const t0 = Date.now();
  await clickAt('开始命名');

  const timeline = [];
  let doneMs = 0;
  for (let i = 0; i < 140; i++) {
    const snap = await evaluate(`(() => ({
      rows: document.querySelectorAll('tbody tr').length,
      streaming: document.body.innerText.includes('正在生成名字'),
      text: document.body.innerText.slice(0, 300),
    }))()`);
    const ms = Date.now() - t0;
    timeline.push({ ms, rows: snap.rows, streaming: snap.streaming });
    if (snap.streaming && snap.rows >= 20 && !timeline.some((t) => t.shot)) {
      timeline[timeline.length - 1].shot = true;
      await shot('user-flow-generating.png');
    }
    if (!snap.streaming && snap.rows >= 20) { doneMs = ms; break; }
    await sleep(200);
  }
  const firstRows = timeline.find((t) => t.rows >= 20);
  const growthSteps = timeline.reduce((n, t, i) => n + (i > 0 && t.rows > timeline[i - 1].rows ? 1 : 0), 0);
  const maxPreviewRows = Math.max(0, ...timeline.filter((t) => t.streaming).map((t) => t.rows));
  const doneRows = timeline.at(-1)?.rows ?? 0;
  await shot('user-flow-results.png');

  // Single catalogue: real mouse click on poetry filter, then page navigation.
  const featuredNames = await evaluate("[...document.querySelectorAll('button.glass-card-hover h3')].map(s=>s.textContent.trim())");
  const catalogueHeader = await evaluate("document.body.innerText.match(/候选名册[^\\n]*/)?.[0] || ''");
  const duplicateTabs = await evaluate("document.querySelectorAll('[role=\"tab\"]').length");
  await clickAt('全部候选');
  await sleep(600);
  const poetry = await evaluate(`(() => ({
    hint: document.body.innerText.match(/候选名册[^\\n]*/)?.[0] || '',
    names: [...document.querySelectorAll('tbody tr td span.font-serif')].map(s=>s.textContent.trim()),
  }))()`);
  await shot('user-flow-unified-catalogue.png');
  const overlap = poetry.names.filter((n) => featuredNames.includes(n));

  const checks = {
    firstPreviewFastAndSubstantial: Boolean(firstRows && firstRows.ms <= 2000 && firstRows.rows >= 20),
    progressiveInsertionContinuous: growthSteps >= 3,
    noShrinkOnCompletion: doneRows >= maxPreviewRows && doneRows >= 100,
    singleCatalogueWithPoetryFilter: duplicateTabs === 0 && catalogueHeader.includes('共 9993 个')
      && poetry.hint.includes('（诗词优先）') && poetry.names.length > 0 && overlap.length === 0,
    sameNameNationwideDefaultCollapsed: sameName.selectedScope.includes('全国（公安部')
      && sameName.links[0]?.href.includes('ywtb.mps.gov.cn/newhome/portal/bmcx')
      && sameName.links[0]?.text.includes('打开平台首页')
      && sameName.text.includes('展开其他省份入口')
      && !sameName.text.includes('记录查询结果')
      && !sameName.text.includes('查询姓名'),
  };
  const metrics = {
    firstPreviewMs: firstRows?.ms ?? null,
    firstPreviewRows: firstRows?.rows ?? 0,
    doneMs, growthSteps, maxPreviewRows, doneRows,
    catalogueHeader, duplicateTabs, poetryHint: poetry.hint,
    poetryRows: poetry.names.length, overlapCount: overlap.length,
    sameNameSelectedScope: sameName.selectedScope, sameNameFirstHref: sameName.links[0]?.href,
    sameNameLinkCount: sameName.links.length,
  };
  const passes = Object.values(checks).every(Boolean);
  console.log(JSON.stringify({ passes, checks, metrics }));
  process.exitCode = passes ? 0 : 1;
} finally {
  try { ws.close(); } catch {}
  kill(proc);
}
