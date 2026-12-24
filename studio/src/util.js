// Small helpers: elements, icons, server calls, markdown, console colors
import { isFa, num } from './i18n.js';
export const $ = (s, r = document) => r.querySelector(s);
export function el(tag, props = {}, ...kids) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(props)) {
    if (v == null || v === false) continue;
    if (k.startsWith('on')) e.addEventListener(k.slice(2), v); else if (k === 'class') e.className = v; else if (k === 'html') e.innerHTML = v; else if (k in e && k !== 'list') e[k] = v; else e.setAttribute(k, v);
  }
  for (const c of kids.flat()) if (c != null && c !== false) e.append(c);
  return e;
}
const P = {
  files: '<path d="M4 5.5A1.5 1.5 0 0 1 5.500 4H10l2 2.500h6.500A1.500 1.500 0 0 1 20 8v10.500a1.500 1.500 0 0 1-1.500 1.500h-13A1.500 1.500 0 0 1 4 18.500z"/>',
  search: '<circle cx="11" cy="11" r="6.500"/><path d="m16 16 4.500 4.500"/>', libs: '<path d="M5 4v16M9.500 4v16M14 5l4.500 14.500"/><path d="M3 20h18"/>',
  learn: '<path d="M12 6.500C10 5 7 4.500 4 5v13c3-.500 6 0 8 1.500 2-1.500 5-2 8-1.500V5c-3-.500-6 0-8 1.500zM12 6.500V19"/>', examples: '<rect x="4" y="4" width="7" height="7" rx="1"/><rect x="13" y="4" width="7" height="7" rx="1"/><rect x="4" y="13" width="7" height="7" rx="1"/><path d="M16.500 13v7M13 16.500h7"/>',
  settings: '<path d="M4 7h9M17 7h3M4 17h3M11 17h9"/><circle cx="15" cy="7" r="2"/><circle cx="9" cy="17" r="2"/>',
  run: '<path d="M7 4.500v15l12-7.500z" fill="currentColor" stroke-linejoin="round"/>', stop: '<rect x="6" y="6" width="12" height="12" rx="1.500" fill="currentColor"/>', down: '<path d="m7 10 5 5 5-5"/>', right: '<path d="m10 7 5 5-5 5"/>',
  x: '<path d="m7 7 10 10M17 7 7 17"/>', plus: '<path d="M12 5v14M5 12h14"/>', folderplus: '<path d="M4 5.500A1.500 1.500 0 0 1 5.500 4H10l2 2.500h6.500A1.500 1.500 0 0 1 20 8v10.500a1.500 1.500 0 0 1-1.500 1.500h-13A1.500 1.500 0 0 1 4 18.500zM12 10.500v5M9.500 13h5"/>', file: '<path d="M7 3.500h6.500L18 8v12.500H7zM13.500 3.500V8H18"/>', refresh: '<path d="M19 12a7 7 0 1 1-2-5M19 4v4h-4"/>', trash: '<path d="M5 7h14M9 7V4.500h6V7M7 7l1 13h8l1-13"/>', up: '<path d="m7 14 5-5 5 5"/>', check: '<path d="m5 12.500 4.500 4.500L19 7.500"/>',
  star: '<path d="M12 2.500 14.800 5.200h3.900v3.900L21.500 12l-2.800 2.800v3.900h-3.900L12 21.500l-2.800-2.800H5.300v-3.900L2.500 12l2.800-2.900V5.200h3.900z" fill="currentColor" stroke="none"/>', build: '<path d="M4 8.500 12 4l8 4.500v7L12 20l-8-4.500zM4 8.500l8 4.500 8-4.500M12 13v7"/>', test: '<path d="M9 4h6M10 4v6l-5 8.500A1.300 1.300 0 0 0 6.100 20.500h11.800a1.300 1.300 0 0 0 1.100-2L14 10V4M8 15h8"/>',
};
export const icon = n => `<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" aria-hidden="true">${P[n]}</svg>`;
export async function api(name, body = {}) {
  let r;
  try { r = await fetch('/api/' + name, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }); }
  catch { throw new Error('offline'); }
  if (!r.ok) throw new Error(await r.text());
  const j = await r.json();
  if (j.error) throw new Error(j.error);
  return j.ok;
}
export const esc = s => s.replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
export function markdown(src, code) {
  const inline = s => esc(s).replace(/`([^`]+)`/g, '<code dir="ltr">$1</code>').replace(/\*\*([^*]+)\*\*/g, '<b>$1</b>').replace(/\[([^\]]+)\]\((#[^)\s]+|https?:[^)\s]+)\)/g, '<a href="$2">$1</a>');
  const out = []; const lines = src.split('\n'); let i = 0;
  while (i < lines.length) {
    const l = lines[i]; let m;
    if ((m = l.match(/^```(\S*)/))) { const b = []; i++; while (i < lines.length && !lines[i].startsWith('```')) b.push(lines[i++]); i++; out.push(code(b.join('\n'), m[1])); continue; }
    if ((m = l.match(/^(#{1,4}) (.*)/))) { const id = m[2].trim().replace(/\s+/g, '-'); out.push(`<h${m[1].length} id="${esc(id)}">${inline(m[2])}</h${m[1].length}>`); i++; continue; }
    if (l.startsWith('|')) { const rows = []; while (i < lines.length && lines[i].startsWith('|')) rows.push(lines[i++].split(/(?<!\\)\|/).slice(1, -1).map(c => inline(c.trim().replace(/\\\|/g, '|')))); out.push('<table><thead><tr>' + rows[0].map(c => `<th>${c}</th>`).join('') + '</tr></thead><tbody>' + rows.slice(2).map(r => '<tr>' + r.map(c => `<td>${c}</td>`).join('') + '</tr>').join('') + '</tbody></table>'); continue; }
    if (/^[-*] /.test(l)) { const b = []; while (i < lines.length && /^[-*] /.test(lines[i])) b.push('<li>' + inline(lines[i++].slice(2)) + '</li>'); out.push('<ul>' + b.join('') + '</ul>'); continue; }
    if (/^\d+\. /.test(l)) { const b = []; while (i < lines.length && /^\d+\. /.test(lines[i])) b.push('<li>' + inline(lines[i++].replace(/^\d+\. /, '')) + '</li>'); out.push('<ol>' + b.join('') + '</ol>'); continue; }
    if (!l.trim()) { i++; continue; }
    const b = []; while (i < lines.length && lines[i].trim() && !/^(#|```|\||[-*] |\d+\. )/.test(lines[i])) b.push(lines[i++]);
    out.push('<p>' + inline(b.join(' ')) + '</p>');
  }
  return out.join('\n');
}
export const fuzzy = (q, s) => { q = q.toLowerCase(); const l = s.toLowerCase(); if (!q) return 1; const at = l.indexOf(q); if (at >= 0) return 1000 - at - s.length / 100; let i = 0, score = 0; for (const c of q) { const j = l.indexOf(c, i); if (j < 0) return 0; score += j === i ? 5 : 1; i = j + 1; } return score; };
export const time = ms => ms < 1000 ? num(ms) + (isFa() ? ' میلی‌ثانیه' : ' ms') : num((ms / 1000).toFixed(ms < 10000 ? 2 : 1)) + (isFa() ? ' ثانیه' : ' s');
export const size = n => n < 1048576 ? `${Math.ceil(n / 1024)} KB` : `${(n / 1048576).toFixed(1)} MB`;
export function menu(x, y, items) {
  $('.menu')?.remove();
  const close = () => { m.remove(); removeEventListener('pointerdown', out, true); removeEventListener('keydown', key, true); };
  const out = e => { if (!m.contains(e.target)) close(); };
  const key = e => { const b = [...m.querySelectorAll('button')], i = b.indexOf(document.activeElement); if (e.key === 'Escape') { close(); e.stopPropagation(); } else if (e.key === 'ArrowDown') { b[(i + 1) % b.length].focus(); e.preventDefault(); } else if (e.key === 'ArrowUp') { b[(i - 1 + b.length) % b.length].focus(); e.preventDefault(); } };
  const m = el('div', { class: 'menu', role: 'menu' }, items.map(i => i === '-' ? el('hr') : el('button', { role: 'menuitem', class: i.danger ? 'danger' : '', onclick: () => { close(); i.run(); } }, el('span', {}, i.label), i.key && el('kbd', {}, i.key))));
  document.body.append(m);
  const r = m.getBoundingClientRect();
  m.style.left = Math.max(4, Math.min(x, innerWidth - r.width - 4)) + 'px'; m.style.top = Math.max(4, Math.min(y, innerHeight - r.height - 4)) + 'px';
  addEventListener('pointerdown', out, true); addEventListener('keydown', key, true);
}
export function dialog(title, body, buttons, cls = '') {
  return new Promise(done => {
    const before = document.activeElement;
    const finish = v => { d.close(); d.remove(); before?.focus?.(); done(v); };
    const d = el('dialog', { class: 'dialog ' + cls, oncancel: e => { e.preventDefault(); finish(null); } }, el('h2', {}, title), body,
      el('div', { class: 'buttons' }, buttons.map(([label, value, main]) => el('button', { class: main ? 'main' : '', onclick: () => { const v = typeof value === 'function' ? value() : value; if (v !== undefined) finish(v); } }, label))));
    d.addEventListener('keydown', e => { if (e.key === 'Enter' && e.target.tagName === 'INPUT') { e.preventDefault(); $('.buttons .main', d)?.click(); } });
    d.finish = finish; document.body.append(d); d.showModal(); $('input', d)?.focus(); $('input', d)?.select();
  });
}
