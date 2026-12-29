/**
 * Real-browser probe for every same-name lookup URL.
 *
 * HTTP 200 from curl is not sufficient: some official portals reject Chrome's
 * TLS/ALPN or close the browser connection at the network layer. This probe
 * opens each URL in headless Chrome and checks the rendered title/text and
 * absence of a Chrome error page.
 *
 *   node scripts/probe_same_name_browser.mjs [out.json]
 */
import { spawn, spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:net';
import { tmpdir } from 'node:os';
import path from 'node:path';

const ROOT = process.cwd();
const CHROME = process.env.CHROME_PATH || [
  'C:/Program Files/Google/Chrome/Application/chrome.exe',
  'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe',
  'C:/Program Files/Microsoft/Edge/Application/msedge.exe',
].find((p) => existsSync(p));
if (!CHROME) throw new Error('Chrome/Edge not found; set CHROME_PATH');

const OUT = process.argv[2] || 'tests/acceptance/v4.4.0/evidence/same-name-browser-probe.json';
const PORT = Number(process.env.CDP_PORT || await new Promise((resolve) => {
  const s = createServer();
  s.listen(0, '127.0.0.1', () => {
    const p = s.address().port;
    s.close(() => resolve(p));
  });
}));
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

async function waitFor(check, label, timeoutMs = 20000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    try { if (await check()) return; } catch { /* not ready */ }
    await sleep(200);
  }
  throw new Error(`timeout waiting for ${label}`);
}

const src = readFileSync(path.join(ROOT, 'web/src/lib/same-name.ts'), 'utf-8')
  + '\n' + readFileSync(path.join(ROOT, 'web/src/components/naming/SameNameLookup.tsx'), 'utf-8');
const urls = [...new Set(src.match(/https:\/\/[A-Za-z0-9._~:/?#[\]@!$&'()*+,;=%-]+/g) || [])]
  .map((u) => u.replace(/['"`),;]+$/, ''));

const EXPECTED = {
  'ywtb.mps.gov.cn': '查询同名人数',
  'wsgaj.chutianyun.gov.cn': '重名查询',
  'ythpt.jsga.gov.cn': '同名查询',
  'msjw.gat.shandong.gov.cn': '重名查询',
  'www.ris.gov.tw': '姓名統計',
};

const profile = mkdtempSync(path.join(tmpdir(), 'fate-links-'));
const chrome = spawn(CHROME, [
  '--headless=new', '--disable-gpu', '--no-first-run', '--no-default-browser-check',
  '--no-proxy-server', `--remote-debugging-port=${PORT}`, '--remote-allow-origins=*',
  `--user-data-dir=${profile}`, 'about:blank',
], { stdio: 'ignore' });

try {
  await waitFor(async () => (await fetch(`http://127.0.0.1:${PORT}/json/version`)).ok, 'CDP');
  const targets = await (await fetch(`http://127.0.0.1:${PORT}/json/list`)).json();
  const page = targets.find((t) => t.type === 'page' && t.webSocketDebuggerUrl);
  if (!page) throw new Error('no page target available');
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
    return r.result?.value;
  };
  await send('Page.enable');
  await send('Runtime.enable');

  const links = [];
  for (const url of urls) {
    await send('Page.navigate', { url });
    await sleep(3500);
    const state = await evaluate(`({
      url: location.href,
      title: document.title,
      text: (document.body && document.body.innerText || '').slice(0, 400).replace(/\\s+/g, ' '),
      ready: document.readyState,
      errorPage: !!document.querySelector('.error-code, #error-page, [data-error-code]')
    })`);
    const host = new URL(url).host;
    const want = EXPECTED[host] || '';
    const hit = !want || state.title.includes(want) || state.text.includes(want);
    const pass = state.ready === 'complete' && !state.errorPage && Boolean(state.title) && hit;
    links.push({ url, host, ...state, expected: want, pass });
    console.log(`${pass ? 'PASS' : 'FAIL'} ${host} ${state.title} ${state.url}`);
  }
  const report = { passes: links.length > 0 && links.every((r) => r.pass), links };
  const outPath = path.resolve(ROOT, OUT);
  mkdirSync(path.dirname(outPath), { recursive: true });
  writeFileSync(outPath, JSON.stringify(report, null, 2) + '\n', 'utf-8');
  ws.close();
  if (!report.passes) process.exitCode = 1;
} finally {
  spawnSync('taskkill', ['/PID', String(chrome.pid), '/T', '/F'], { stdio: 'ignore' });
}
