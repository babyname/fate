/**
 * Real-browser acceptance for the three reported fixes:
 *  1. streaming first batch + progressive insertion
 *  2. 候选名册 / 探索更多 disjointness
 *  3. same-name official entry links
 *
 * Usage: node scripts/verify_three_fixes_ui.mjs <taskId> <out.json> [screenshotDir]
 */
import { spawn, spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:net';
import { tmpdir } from 'node:os';
import path from 'node:path';

const BASE = process.env.FATE_BASE || 'http://127.0.0.1:18080';
const TASK = process.argv[2];
const OUT = process.argv[3] || 'tests/acceptance/v4.4.0/evidence/three-fixes-ui.json';
const SHOTS = process.argv[4] || 'tests/acceptance/v4.4.0/evidence';
if (!TASK) throw new Error('taskId is required');

const CHROME = process.env.CHROME_PATH || [
  'C:/Program Files/Google/Chrome/Application/chrome.exe',
  'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe',
  'C:/Program Files/Microsoft/Edge/Application/msedge.exe',
].find((p) => existsSync(p));
if (!CHROME) throw new Error('Chrome/Edge not found');

const PORT = Number(process.env.CDP_PORT || await new Promise((resolve) => {
  const s = createServer();
  s.listen(0, '127.0.0.1', () => {
    const p = s.address().port;
    s.close(() => resolve(p));
  });
}));
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

async function waitFor(check, label, timeoutMs = 60000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    try { if (await check()) return true; } catch { /* not ready */ }
    await sleep(200);
  }
  throw new Error(`timeout waiting for ${label}`);
}

const profile = mkdtempSync(path.join(tmpdir(), 'fate-three-'));
const chrome = spawn(CHROME, [
  '--headless=new', '--disable-gpu', '--no-first-run', '--no-default-browser-check',
  '--no-proxy-server', `--remote-debugging-port=${PORT}`, '--remote-allow-origins=*',
  `--user-data-dir=${profile}`, '--window-size=1440,900', '--hide-scrollbars',
  '--force-device-scale-factor=1', 'about:blank',
], { stdio: 'ignore' });

try {
  await waitFor(async () => (await fetch(`http://127.0.0.1:${PORT}/json/version`)).ok, 'CDP');
  const targets = await (await fetch(`http://127.0.0.1:${PORT}/json/list`)).json();
  const page = targets.find((t) => t.type === 'page' && t.webSocketDebuggerUrl);
  const ws = new WebSocket(page.webSocketDebuggerUrl);
  await new Promise((resolve, reject) => {
    ws.addEventListener('open', resolve, { once: true });
    ws.addEventListener('error', reject, { once: true });
  });
  let nextId = 0;
  const pending = new Map();
  ws.addEventListener('message', (event) => {
    const msg = JSON.parse(event.data);
    if (!msg.id || !pending.has(msg.id)) return;
    const { resolve, reject } = pending.get(msg.id);
    pending.delete(msg.id);
    if (msg.error) reject(new Error(JSON.stringify(msg.error)));
    else resolve(msg.result);
  });
  const send = (method, params = {}) => new Promise((resolve, reject) => {
    const id = ++nextId;
    pending.set(id, { resolve, reject });
    ws.send(JSON.stringify({ id, method, params }));
  });
  const evaluate = async (expression) => {
    const r = await send('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true });
    if (r.exceptionDetails) throw new Error(JSON.stringify(r.exceptionDetails));
    return r.result?.value;
  };
  const screenshot = async (file) => {
    const { data } = await send('Page.captureScreenshot', { format: 'png', captureBeyondViewport: false });
    mkdirSync(path.resolve(SHOTS), { recursive: true });
    writeFileSync(path.resolve(SHOTS, file), Buffer.from(data, 'base64'));
  };
  await send('Page.enable');
  await send('Runtime.enable');
  await send('Emulation.setDeviceMetricsOverride', {
    width: 1440, height: 900, deviceScaleFactor: 1, mobile: false,
  });

  await send('Page.navigate', { url: `${BASE}/results/${TASK}` });
  const progressSeen = await waitFor(() => evaluate(
    "document.body.innerText.includes('正在生成名字') && document.body.innerText.includes('已展示') && document.querySelectorAll('button.glass-card-hover').length > 0"
  ), 'streaming progress banner with first batch', 15000);
  const previewCards = await evaluate(
    "document.querySelectorAll('button.glass-card-hover').length"
  );

  await waitFor(() => evaluate(
    "!document.body.innerText.includes('正在生成名字') && document.querySelectorAll('table tbody tr').length >= 20"
  ), 'completed results table', 60000);

  const mainNames = await evaluate(`(() => {
    const featured = [...document.querySelectorAll('button.glass-card-hover h3')].map(x => x.textContent.trim());
    const table = [...document.querySelectorAll('table tbody tr td span.font-serif')].map(x => x.textContent.trim());
    return { featured, table, all: [...featured, ...table] };
  })()`);

  await evaluate(`(() => {
    const tab = [...document.querySelectorAll('[role="tab"]')].find(x => x.textContent.includes('探索更多'));
    if (!tab) throw new Error('explore tab not found');
    tab.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0 }));
    tab.click();
    return true;
  })()`);
  try {
    await waitFor(() => evaluate(
      "document.body.innerText.includes('来自排名 1001 之后的候选池') && document.querySelectorAll('button.glass-card-hover').length >= 6"
    ), 'explore section', 15000);
  } catch (err) {
    const diag = await evaluate("({ text: document.body.innerText.slice(0, 1200), cards: document.querySelectorAll('button.glass-card-hover').length, tabs: [...document.querySelectorAll('[role=tab]')].map(t => t.textContent.trim()) })");
    throw new Error(`${err.message} DIAG=${JSON.stringify(diag)}`);
  }
  await screenshot('three-fixes-explore.png');

  const exploreBefore = await evaluate(
    "[...document.querySelectorAll('button.glass-card-hover span.font-serif')].map(x => x.textContent.trim())"
  );
  await evaluate(`(() => {
    const btn = [...document.querySelectorAll('button')].find(x => x.textContent.includes('继续探索'));
    if (!btn) throw new Error('load more button not found');
    btn.click();
    return true;
  })()`);
  await waitFor(() => evaluate(
    "document.querySelectorAll('button.glass-card-hover').length > 6"
  ), 'explore load more', 15000);
  const exploreAfter = await evaluate(
    "[...document.querySelectorAll('button.glass-card-hover span.font-serif')].map(x => x.textContent.trim())"
  );

  await evaluate(`(() => {
    const tab = [...document.querySelectorAll('[role="tab"]')].find(x => x.textContent.includes('命名结果'));
    if (!tab) throw new Error('main tab not found');
    tab.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0 }));
    tab.click();
    return true;
  })()`);
  await waitFor(() => evaluate("document.querySelectorAll('table tbody tr').length >= 20"),
    'main tab restored', 10000);
  await evaluate(`(() => {
    const btn = [...document.querySelectorAll('button')].find(x => x.textContent.includes('查同名'));
    if (!btn) throw new Error('same-name button not found');
    btn.click();
    return true;
  })()`);
  await waitFor(() => evaluate(
    "document.querySelector('[role=\"dialog\"]')?.textContent.includes('官方入口')"
  ), 'same-name dialog', 10000);
  const sameNameLinks = await evaluate(
    "[...document.querySelectorAll('[role=\"dialog\"] a[href^=\"https://\"]')].map(a => ({ text: a.textContent.trim(), href: a.href }))"
  );
  await screenshot('three-fixes-same-name.png');

  const unique = (arr) => [...new Set(arr)];
  const mainSet = new Set(mainNames.all);
  const report = {
    passes: progressSeen && previewCards > 0
      && mainNames.table.length >= 20
      && unique(mainNames.all).length === mainNames.all.length
      && exploreBefore.length >= 6
      && unique(exploreAfter).length === exploreAfter.length
      && exploreAfter.every((n) => !mainSet.has(n))
      && sameNameLinks.length >= 5
      && sameNameLinks.some((a) => a.href.includes('ywtb.mps.gov.cn/newhome/portal/bmcx')),
    progressSeen,
    previewCards,
    mainFeaturedCount: mainNames.featured.length,
    mainTableCount: mainNames.table.length,
    mainDuplicateCount: mainNames.all.length - unique(mainNames.all).length,
    exploreBeforeCount: exploreBefore.length,
    exploreAfterCount: exploreAfter.length,
    exploreOverlapWithMain: exploreAfter.filter((n) => mainSet.has(n)),
    sameNameLinks,
  };
  const outPath = path.resolve(OUT);
  mkdirSync(path.dirname(outPath), { recursive: true });
  writeFileSync(outPath, JSON.stringify(report, null, 2) + '\n', 'utf-8');
  console.log(JSON.stringify(report, null, 2));
  ws.close();
  if (!report.passes) process.exitCode = 1;
} finally {
  spawnSync('taskkill', ['/PID', String(chrome.pid), '/T', '/F'], { stdio: 'ignore' });
}
