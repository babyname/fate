package local

import (
	"encoding/json"
	"html"
)

// localPage renders the loopback-only interface. Same-name lookup assistance
// copies only the full name and opens a configured official entry in the local
// browser; manual notes stay in browser storage. No personal input is uploaded.
func localPage(lookupBaseURL string) string {
	encoded, _ := json.Marshal(lookupBaseURL)
	base := html.EscapeString(string(encoded))
	return `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8">
<title>候选名册</title><style>
body{font-family:system-ui,sans-serif;max-width:860px;margin:32px auto;padding:0 16px;color:#1a1a1a}
input,button{padding:6px 10px;margin:4px}table{border-collapse:collapse;width:100%}
th,td{border-bottom:1px solid #ddd;text-align:left;padding:6px}
</style></head><body>
<h1>候选名册（本机）</h1>
<form id="form"><label>姓氏 <input id="surname" value="林" required></label>
<label>现代笔画 <input id="strokes" type="number" value="8" min="1" max="64"></label>
<label>生肖地支 <input id="zodiac" value="寅"></label>
<button type="submit">生成</button></form>
<div id="status"></div><table id="rows"><thead><tr><th>姓名</th><th>分值</th><th>辅助</th></tr></thead><tbody></tbody></table>
<script>
const lookupBase = ` + base + `;
const notesKey = 'namebook.local.notes';
document.getElementById('form').addEventListener('submit', async (e) => {
  e.preventDefault();
  const surname = document.getElementById('surname').value;
  const n = Number(document.getElementById('strokes').value);
  const body = {surname, surname_strokes:{modern:n,traditional:n,classical:n},
    zodiac_branch:document.getElementById('zodiac').value};
  const res = await fetch('/namebooks', {method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});
  const created = await res.json();
  if (!res.ok) { document.getElementById('status').textContent = created.error || '生成失败'; return; }
  const page = await (await fetch('/namebooks/' + created.id + '/entries?page=1&size=100')).json();
  document.getElementById('status').textContent = '评估 ' + page.total + ' 条';
  const tbody = document.querySelector('#rows tbody');
  tbody.innerHTML = '';
  for (const item of page.items) {
    const full = item.surname + item.glyph1 + item.glyph2;
    const tr = document.createElement('tr');
    tr.innerHTML = '<td>' + full + '</td><td>' + item.score.toFixed(2) + '</td><td></td>';
    const cell = tr.lastElementChild;
    const copy = document.createElement('button');
    copy.textContent = '复制全名';
    copy.onclick = () => navigator.clipboard.writeText(full);
    cell.appendChild(copy);
    if (lookupBase) {
      const jump = document.createElement('button');
      jump.textContent = '打开查询入口';
      jump.onclick = () => window.open(lookupBase + encodeURIComponent(full), '_blank', 'noopener');
      cell.appendChild(jump);
    }
    const note = document.createElement('button');
    note.textContent = '本机记录';
    note.onclick = () => {
      const all = JSON.parse(localStorage.getItem(notesKey) || '[]');
      if (!all.includes(full)) { all.push(full); localStorage.setItem(notesKey, JSON.stringify(all)); }
    };
    cell.appendChild(note);
    tbody.appendChild(tr);
  }
});
</script></body></html>`
}
