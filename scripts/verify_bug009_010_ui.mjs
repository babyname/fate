// Real-browser acceptance for BUG-009 (date/time picker) and BUG-010 (same-name dialog).
// Usage: node scripts/verify_bug009_010_ui.mjs [evidenceDir]
import { spawn, spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:net';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const CHROME = 'C:/Program Files/Google/Chrome/Application/chrome.exe';
const BASE = process.env.FATE_BASE || 'http://127.0.0.1:18080';
const OUT = process.argv[2] || 'tests/acceptance/v4.4.0/evidence';
mkdirSync(OUT, { recursive: true });
const kill = (proc) => {
  if (proc?.pid != null) spawnSync('taskkill', ['/PID', String(proc.pid), '/T', '/F'], { stdio: 'ignore' });
};
const port = await new Promise((resolve) => {
  const s = createServer();
  s.listen(0, '127.0.0.1', () => { const p = s.address().port; s.close(() => resolve(p)); });
});
const profile = mkdtempSync(join(tmpdir(), 'fate-bug009-'));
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
  const id = ++seq; pending.set(id, res);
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
const dispatchClick = async (rect) => {
  if (!rect) return false;
  for (const type of ['mouseMoved', 'mousePressed', 'mouseReleased']) {
    await send('Input.dispatchMouseEvent', { type, x: rect.x, y: rect.y, button: 'left', clickCount: 1 });
  }
  return true;
};
const clickAt = async (selectorText, root = 'button') => dispatchClick(await evaluate(`(() => {
  const el = [...document.querySelectorAll(${JSON.stringify(root)})].find(x => x.textContent.includes(${JSON.stringify(selectorText)}));
  if (!el) return null;
  const r = el.getBoundingClientRect();
  return { x: r.x + r.width / 2, y: r.y + r.height / 2 };
})()`));
const clickSelector = async (selector) => dispatchClick(await evaluate(`(() => {
  const el = document.querySelector(${JSON.stringify(selector)});
  if (!el) return null;
  const r = el.getBoundingClientRect();
  return { x: r.x + r.width / 2, y: r.y + r.height / 2 };
})()`));
const pad = (n) => String(n).padStart(2, '0');

try {
  await send('Page.enable');
  await send('Runtime.enable');
  await send('Emulation.setDeviceMetricsOverride', { width: 1440, height: 900, deviceScaleFactor: 1, mobile: false });
  await send('Page.navigate', { url: BASE + '/' });
  await sleep(1200);

  const layout = await evaluate(`(() => {
    const trigger = document.querySelector('[data-testid="born-picker-trigger"]');
    const surname = [...document.querySelectorAll('input')].find(i => i.placeholder && i.placeholder.includes('姓氏'));
    const label = trigger?.querySelector('span');
    const icon = trigger?.querySelector('svg');
    return {
      nativeCount: document.querySelectorAll('input[type="datetime-local"]').length,
      triggerWidth: trigger?.getBoundingClientRect().width || 0,
      surnameWidth: surname?.getBoundingClientRect().width || 0,
      textIconGap: label && icon ? icon.getBoundingClientRect().left - label.getBoundingClientRect().right : -1,
      iconRightGap: trigger && icon ? trigger.getBoundingClientRect().right - icon.getBoundingClientRect().right : -1,
    };
  })()`);

  await clickSelector('[data-testid="born-picker-trigger"]');
  await sleep(300);
  const panel = await evaluate(`(() => {
    const p = document.querySelector('[data-testid="born-picker-panel"]');
    if (!p) return null;
    const style = getComputedStyle(p);
    return {
      text: p.textContent.replace(/\\s+/g, ' '),
      buttons: [...p.querySelectorAll('button')].map(b => b.textContent.trim()).filter(Boolean),
      background: style.backgroundColor,
      hasGlass: p.classList.contains('glass-card'),
      rect: p.getBoundingClientRect().toJSON(),
    };
  })()`);
  await shot('bug009-picker.png');

  await clickAt('此刻');
  await sleep(250);
  const nowText = await evaluate("document.querySelector('[data-testid=\"born-picker-trigger\"]')?.textContent.trim() || ''");
  const now = new Date();
  const nowExpected = `${now.getFullYear()}/${pad(now.getMonth() + 1)}/${pad(now.getDate())} ${pad(now.getHours())}:${pad(now.getMinutes())}`;
  const nowClosed = await evaluate("!document.querySelector('[data-testid=\"born-picker-panel\"]')");

  await clickSelector('[data-testid="born-picker-trigger"]');
  await sleep(200);
  const targetDay = 15;
  await clickSelector(`[data-testid="born-picker-panel"] button[aria-label="${now.getFullYear()}年${now.getMonth() + 1}月${targetDay}日"]`);
  await evaluate(`(() => {
    const select = (label, value) => {
      const el = [...document.querySelectorAll('[data-testid="born-picker-panel"] select')]
        .find(s => s.getAttribute('aria-label') === label);
      Object.getOwnPropertyDescriptor(window.HTMLSelectElement.prototype, 'value').set.call(el, String(value));
      el.dispatchEvent(new Event('change', { bubbles: true }));
    };
    select('时', 10);
    select('分', 30);
    return true;
  })()`);
  await clickAt('确定');
  await sleep(250);
  const manualText = await evaluate("document.querySelector('[data-testid=\"born-picker-trigger\"]')?.textContent.trim() || ''");
  const manualExpected = `${now.getFullYear()}/${pad(now.getMonth() + 1)}/${pad(targetDay)} 10:30`;

  await clickAt('查同名');
  await sleep(500);
  const sameName = await evaluate(`(() => {
    const d = document.querySelector('[role="dialog"]');
    if (!d) return null;
    const entries = [...d.querySelectorAll('button[aria-pressed]')].map(b => ({
      text: b.textContent.replace(/\\s+/g, ' ').trim(),
      active: b.getAttribute('aria-pressed') === 'true',
    }));
    return {
      text: d.textContent.replace(/\\s+/g, ' '),
      entries,
      selects: d.querySelectorAll('select').length,
      saveButtons: [...d.querySelectorAll('button')].filter(b => b.textContent.trim() === '保存').length,
      hasRecordForm: d.textContent.includes('记录查询结果'),
      links: [...d.querySelectorAll('a[href^="https://"]')].map(a => ({ text: a.textContent.trim(), href: a.href })),
      overflow: d.scrollWidth - d.clientWidth,
      height: d.getBoundingClientRect().height,
    };
  })()`);
  await shot('bug010-same-name.png');

  const checks = {
    noNativeDateTimeInput: layout.nativeCount === 0,
    pickerCompactNoBlankGap: layout.triggerWidth <= 260
      && layout.textIconGap >= 8 && layout.textIconGap <= 24
      && layout.iconRightGap >= 8 && layout.iconRightGap <= 20,
    pickerDarkWithConfirmAndNow: Boolean(panel)
      && panel.hasGlass
      && panel.buttons.includes('此刻') && panel.buttons.includes('确定') && panel.buttons.includes('清除')
      && !panel.text.includes('今天'),
    nowShortcutSelectsCurrentTime: nowText === nowExpected && nowClosed,
    manualDateAndTimeConfirm: manualText === manualExpected,
    sameNameNationwideDefaultCollapsed: Boolean(sameName)
      && sameName.entries.length === 1
      && sameName.entries[0].active
      && sameName.entries[0].text.includes('全国（公安部 · 需登录）')
      && sameName.selects === 0
      && sameName.text.includes('展开其他省份入口')
      && !sameName.text.includes('查询姓名')
      && sameName.overflow <= 2,
    sameNameOfficialFlowAccurate: Boolean(sameName)
      && sameName.links.length === 2
      && sameName.links[0]?.href === 'https://ywtb.mps.gov.cn/newhome/portal/bmcx?Pattern=normalPattern'
      && sameName.links[0]?.text.includes('打开平台首页')
      && sameName.text.includes('登录 / 注册') && sameName.text.includes('便民应用'),
    sameNameNoSave: Boolean(sameName)
      && sameName.saveButtons === 0
      && sameName.hasRecordForm === false
      && !sameName.text.includes('结果可手动记录'),
  };
  const metrics = { layout, panelButtons: panel?.buttons || [], nowExpected, nowText, manualExpected, manualText,
    sameNameEntries: sameName?.entries.length ?? 0, sameNameSelects: sameName?.selects ?? 0,
    sameNameOverflow: sameName?.overflow ?? null };
  console.log(JSON.stringify({ passes: Object.values(checks).every(Boolean), checks, metrics }, null, 2));
  process.exitCode = Object.values(checks).every(Boolean) ? 0 : 1;
} finally {
  try { ws.close(); } catch {}
  kill(proc);
}
