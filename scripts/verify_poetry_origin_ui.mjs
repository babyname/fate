// Real-browser DOM verification of the poetry-origin card in the detail modal.
// Usage: node scripts/verify_poetry_origin_ui.mjs <taskId> [screenshotPath]
import { spawn, spawnSync } from 'node:child_process';
import { mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { createServer } from 'node:net';

process.on('uncaughtException', (err) => {
  console.log(JSON.stringify({ passes: false, error: String(err) }));
  process.exit(1);
});

const CHROME = 'C:/Program Files/Google/Chrome/Application/chrome.exe';
const taskId = process.argv[2];
const shotPath = process.argv[3];
const baseUrl = process.env.FATE_BASE || 'http://127.0.0.1:18080';
if (!taskId) { console.log('TASK_ID_REQUIRED'); process.exit(2); }

const port = await new Promise((resolve) => {
  const s = createServer();
  s.listen(0, '127.0.0.1', () => { const p = s.address().port; s.close(() => resolve(p)); });
});
const profile = mkdtempSync(join(tmpdir(), 'fate-poetry-'));
const proc = spawn(CHROME, [
  '--headless=new', '--disable-gpu', '--no-sandbox', '--no-proxy-server',
  `--remote-debugging-port=${port}`, `--user-data-dir=${profile}`,
  '--no-first-run', '--window-size=1280,960', 'about:blank',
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
if (!wsUrl) { console.log('CDP_UNAVAILABLE'); spawnSync('taskkill', ['/PID', String(proc.pid), '/T', '/F'], { stdio: 'ignore' }); process.exit(1); }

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
  if (r.result?.exceptionDetails) {
    throw new Error('EVAL: ' + JSON.stringify(r.result.exceptionDetails).slice(0, 400));
  }
  return r.result?.result?.value;
};

try {
  await send('Page.enable');
  await send('Runtime.enable');
  await send('Emulation.setDeviceMetricsOverride', { width: 1280, height: 960, deviceScaleFactor: 1, mobile: false });
  await send('Page.navigate', { url: `${baseUrl}/results/${taskId}` });

  let ready = false;
  for (let i = 0; i < 120; i++) {
    ready = Boolean(await evaluate(`document.querySelectorAll('tbody tr').length >= 20`));
    if (ready) break;
    await sleep(250);
  }
  if (!ready) throw new Error('results table did not render');

  // Try the first rows until one has a poetry citation in the detail modal.
  let found = null;
  for (let row = 0; row < 6 && !found; row++) {
    const opened = await evaluate(`(() => {
      const span = document.querySelectorAll('tbody tr td span.font-serif')[${row}];
      if (!span) return null;
      const clickable = span.closest('button, [role="button"]') || span;
      clickable.click();
      return span.textContent.trim();
    })()`);
    if (!opened) continue;
    await sleep(400);
    const check = await evaluate(`(() => {
      const heads = [...document.querySelectorAll('h3')];
      const card = heads.find(h => h.textContent.includes('诗词出处'))?.closest('div.glass-card');
      if (!card) return null;
      return {
        title: card.textContent.includes('《'),
        citation: /[\\u4e00-\\u9fff]·[\\u4e00-\\u9fff]+《/.test(card.textContent),
        sentence: card.querySelectorAll('p.font-serif').length > 0,
        cardText: card.textContent.trim().slice(0, 300),
      };
    })()`);
    if (check && check.title && check.citation && check.sentence) {
      found = { row, name: opened, ...check };
      await evaluate(`(() => {
        const h = [...document.querySelectorAll('h3')].find(x => x.textContent.includes('诗词出处'));
        if (h) h.closest('div.glass-card')?.scrollIntoView({ block: 'center' });
        return true;
      })()`);
      await sleep(250);
      break;
    }
    await evaluate(`(() => {
      const close = document.querySelector('[role="dialog"] button[aria-label="关闭"]')
        || [...document.querySelectorAll('[role="dialog"] button')].find(b => b.textContent.includes('关闭'));
      if (close) close.click();
      return true;
    })()`);
    await sleep(200);
  }

  if (shotPath && found) {
    const shot = await send('Page.captureScreenshot', { format: 'png' });
    writeFileSync(shotPath, Buffer.from(shot.result.data, 'base64'));
  }
  console.log(JSON.stringify({ passes: Boolean(found), found }));
  process.exitCode = found ? 0 : 1;
} finally {
  try { ws.close(); } catch {}
  spawnSync('taskkill', ['/PID', String(proc.pid), '/T', '/F'], { stdio: 'ignore' });
}
