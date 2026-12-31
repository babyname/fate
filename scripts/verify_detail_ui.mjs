// Real-browser DOM verification of the detail modal fixes.
// Usage: node scripts/verify_detail_ui.mjs <taskId>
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
const baseUrl = process.argv[3] || 'http://127.0.0.1:18080';
if (!taskId) { console.log('TASK_ID_REQUIRED'); process.exit(2); }

const port = await new Promise((resolve) => {
  const s = createServer();
  s.listen(0, '127.0.0.1', () => { const p = s.address().port; s.close(() => resolve(p)); });
});
const profile = mkdtempSync(join(tmpdir(), 'fate-detail-'));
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

await send('Page.enable');
await send('Runtime.enable');
await send('Emulation.setDeviceMetricsOverride', { width: 1280, height: 960, deviceScaleFactor: 1, mobile: false });
await send('Page.navigate', { url: `${baseUrl}/results/${taskId}` });

let ready = false;
for (let i = 0; i < 120; i++) {
  ready = Boolean(await evaluate(`!document.body.innerText.includes('正在生成名字') && document.querySelectorAll('tbody tr').length >= 20`));
  if (ready) break;
  await sleep(250);
}
const clicked = await evaluate(`(() => {
  const span = document.querySelector('tbody tr td span.font-serif');
  if (!span) return 'NO_ROW';
  span.click();
  return 'CLICKED';
})()`);
let dialogReady = false;
for (let i = 0; i < 40; i++) {
  dialogReady = Boolean(await evaluate(`Boolean(document.querySelector('[role="dialog"]'))`));
  if (dialogReady) break;
  await sleep(200);
}
await sleep(300);

const domRaw = await send('Runtime.evaluate', {
  expression: `(() => {
  const dialog = document.querySelector('[role="dialog"]');
  if (!dialog) return { error: 'NO_DIALOG' };
  const cards = [...dialog.querySelectorAll('.glass-card')];
  const byHeading = (h) => cards.find((c) => [...c.querySelectorAll('h3')].some((x) => x.textContent.trim() === h));
  const text = (el) => (el ? el.textContent : '');
  const bazi = text(byHeading('八字'));
  const zodiac = byHeading('生肖与星座');
  const zhouyi = text(byHeading('周易卦象'));
  const detail = text(byHeading('释义'));
  const wuXing = text(byHeading('五行分析'));
  const zodiacHeadingCount = [...dialog.querySelectorAll('h3')]
    .filter((x) => /生肖喜忌用字|生肖与星座/.test(x.textContent.trim())).length;
  return {
    heading: text(dialog.querySelector('h2, [role="heading"]')),
    poetryCardPresent: Boolean(byHeading('诗词出处')),
    poetryCardHasCitation: Boolean(byHeading('诗词出处')?.closest('div.glass-card')
      ?.querySelector('p.font-serif')?.textContent?.trim()),
    baziHasZodiac: bazi.includes('生肖:') || bazi.includes('星座:'),
    zodiacCardPresent: Boolean(zodiac),
    zodiacCardText: text(zodiac),
    zodiacHeadingCount,
    wuXingFullReference: wuXing.includes('日主强弱') && wuXing.includes('调候神')
      && wuXing.includes('仇神（参考）') && wuXing.includes('计分') && wuXing.includes('参考'),
    scorePrecision: /评分明细/.test(dialog.textContent) && /[0-9]+\.[0-9]{2}/.test(dialog.textContent),
    scoreHeadingPresent: /评分明细/.test(dialog.textContent),
    scoreTwoDecimalMatches: (dialog.textContent.match(/[0-9]+\.[0-9]{2}/g) || []).slice(0, 8),
    scoreTopText: (dialog.textContent.match(/[0-9.]+\s*综合评分/) || [''])[0],
    scoreCardText: text(byHeading('评分明细')),
    zhouyiHasBen: zhouyi.includes('本卦'),
    zhouyiHasBian: zhouyi.includes('变卦'),
    zhouyiHasYaoCi: zhouyi.includes('爻辞'),
    zhouyiHasDaXiang: zhouyi.includes('大象'),
    zhouyiHasBenDesc: zhouyi.includes('卦') || zhouyi.length > 80,
    meaningHasExpand: detail.includes('展开全文'),
    zhouyiLength: zhouyi.length,
  };
})()`,
  returnByValue: true,
});
if (domRaw.result?.exceptionDetails) {
  console.error('DOM_EXCEPTION', JSON.stringify(domRaw.result.exceptionDetails).slice(0, 500));
}
const dom = domRaw.result?.result?.value;

const checks = {
  detailModalOpened: clicked === 'CLICKED' && !(dom && dom.error),
  noEmptyPoetryCard: dom.poetryCardPresent === false || dom.poetryCardHasCitation === true,
  zodiacSeparatedFromBazi: dom.baziHasZodiac === false && dom.zodiacCardPresent === true,
  zhouyiComplete: dom.zhouyiHasBen && dom.zhouyiHasBian && dom.zhouyiHasYaoCi && dom.zhouyiHasDaXiang,
  meaningCollapsible: dom.meaningHasExpand === true,
  wuXingFullReference: dom.wuXingFullReference === true,
  zodiacSingleSection: dom.zodiacHeadingCount === 1,
  zodiacAssetVersionShown: (dom.zodiacCardText || '').includes('zodiac-taboo-1'),
  constellationAnalysisPresent: (dom.zodiacCardText || '').includes('星座:')
    && /星座: (?!—)/.test(dom.zodiacCardText || '')
    && (dom.zodiacCardText || '').includes('日期范围')
    && (dom.zodiacCardText || '').includes('四象元素')
    && (dom.zodiacCardText || '').includes('不参与评分'),
  scoreTwoDecimals: dom.scorePrecision === true,
};
const result = { passes: Object.values(checks).every(Boolean) && Boolean(dom && !dom.error), checks, dom, clicked };

const shot = await send('Page.captureScreenshot', { format: 'png', captureBeyondViewport: false });
if (shot.result?.data) {
  writeFileSync(join(process.cwd(), 'tests/acceptance/v4.4.0/evidence/detail-fixed.png'),
    Buffer.from(shot.result.data, 'base64'));
}
await evaluate(`(() => {
  const dialog = document.querySelector('[role="dialog"]');
  if (dialog) dialog.scrollTop = dialog.scrollHeight;
  return true;
})()`);
await sleep(300);
const shotBottom = await send('Page.captureScreenshot', { format: 'png', captureBeyondViewport: false });
if (shotBottom.result?.data) {
  writeFileSync(join(process.cwd(), 'tests/acceptance/v4.4.0/evidence/detail-zhouyi.png'),
    Buffer.from(shotBottom.result.data, 'base64'));
}
console.log(JSON.stringify(result));
ws.close();
spawnSync('taskkill', ['/PID', String(proc.pid), '/T', '/F'], { stdio: 'ignore' });
process.exit(result.passes ? 0 : 1);
