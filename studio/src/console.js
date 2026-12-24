// The output panel: colors, links and places in the code
import { el, esc } from './util.js';
const COLORS = ['#6b7a94', 'var(--bad)', 'var(--good)', 'var(--accent2)', '#5b9cf0', '#c98be8', 'var(--accent)', 'var(--text)'];
export class Output {
  constructor(box, onPlace, onLink) {
    this.box = box; this.style = {}; this.rest = ''; this.count = 0; this.raw = '';
    box.addEventListener('click', e => { const a = e.target.closest('a'); if (!a) return; e.preventDefault(); a.dataset.file ? onPlace(a.dataset.file, +a.dataset.line, +a.dataset.col || 1) : onLink(a.textContent); });
  }
  clear() { this.box.replaceChildren(); this.block = null; this.style = {}; this.rest = ''; this.count = 0; this.raw = ''; }
  note(text, cls = 'note') { const e = el('div', { class: cls }); typeof text === 'string' ? e.textContent = text : e.append(text); this.line(); this.box.append(e); this.block = null; this.scroll(); }
  // a note starts on its own line
  line() { if (this.last && this.last.isConnected && !this.last.textContent.endsWith('\n')) this.last.append('\n'); this.last = null; }
  scroll() { this.box.scrollTop = this.box.scrollHeight; }
  write(text, kind = 'out') {
    const stick = this.box.scrollHeight - this.box.scrollTop - this.box.clientHeight < 60;
    if (text.length > 300000) text = text.slice(text.indexOf('\n', text.length - 300000) + 1);
    // blocks that end with a line keep drawing fast
    while (text.length > 6000) { let i = text.indexOf('\n', 6000); if (i < 0) i = text.lastIndexOf('\n'); if (i < 0) break; this.put(text.slice(0, i + 1), kind); this.block = null; text = text.slice(i + 1); }
    const i = this.size > 6000 ? text.lastIndexOf('\n') : -1;
    if (i >= 0) { this.put(text.slice(0, i + 1), kind); this.block = null; text = text.slice(i + 1); }
    if (text) this.put(text, kind);
    while (this.count > 300000 && this.box.childNodes.length > 1) { this.count -= this.box.firstChild.textContent.length; this.box.firstChild.remove(); }
    if (stick) this.scroll();
  }
  put(text, kind) {
    text = this.rest + text; this.rest = '';
    const cut = text.match(/\x1b(\[[\d;?]*)?$/); if (cut) { this.rest = cut[0]; text = text.slice(0, -cut[0].length); }
    const part = document.createDocumentFragment();
    for (const p of text.split(/(\x1b\[[\d;?]*[A-Za-z]|\x1b\][^\x07]*\x07)/)) {
      const m = p.match(/^\x1b\[([\d;]*)([A-Za-z])$/);
      if (m) { if (m[2] === 'm') this.color(m[1]); else if (m[2] === 'J' && m[1] !== '0') { part.replaceChildren(); this.box.replaceChildren(); this.block = null; this.count = 0; } continue; }
      if (!p || p[0] === '\x1b') continue;
      const t = p.replace(/\r\n/g, '\n').replace(/[^\n]*\r(?!\n)/g, '').replace(/[\x07\x08]/g, '');
      const html = esc(t).replace(/(https?:\/\/[^\s<>"')\]]+)/g, '<a href="#">$1</a>')
        .replace(/((?:--&gt; |at ))([^\s:&]+\.mcode):(\d+)(?::(\d+))?/g, (_, a, f, l, c) => `${a}<a href="#" data-file="${f}" data-line="${l}" data-col="${c || 1}">${f}:${l}</a>`);
      const s = el('span', { class: kind, html });
      const y = this.style; if (y.c != null) s.style.color = y.c; if (y.b) s.style.fontWeight = 700; if (y.d) s.style.opacity = .6; if (y.u) s.style.textDecoration = 'underline'; if (y.bg != null) s.style.background = y.bg;
      part.append(s); this.last = s; this.count += t.length;
    }
    if (!this.block) { this.block = el('div'); this.size = 0; this.box.append(this.block); }
    this.block.append(part); this.size += text.length;
  }
  color(codes) {
    const n = (codes || '0').split(';').map(Number);
    for (let i = 0; i < n.length; i++) {
      const c = n[i];
      if (c === 0) this.style = {}; else if (c === 1) this.style.b = 1; else if (c === 2) this.style.d = 1; else if (c === 4) this.style.u = 1; else if (c === 39) delete this.style.c; else if (c === 49) delete this.style.bg;
      else if (c >= 30 && c < 38) this.style.c = COLORS[c - 30]; else if (c >= 90 && c < 98) this.style.c = COLORS[c - 90]; else if (c >= 40 && c < 48) this.style.bg = COLORS[c - 40]; else if (c >= 100 && c < 108) this.style.bg = COLORS[c - 100];
      else if ((c === 38 || c === 48) && n[i + 1] === 2) { this.style[c === 38 ? 'c' : 'bg'] = `rgb(${n[i + 2]},${n[i + 3]},${n[i + 4]})`; i += 4; }
      else if ((c === 38 || c === 48) && n[i + 1] === 5) { const k = n[i + 2]; this.style[c === 38 ? 'c' : 'bg'] = k < 16 ? COLORS[k % 8] : k > 231 ? `rgb(${Array(3).fill((k - 232) * 10 + 8)})` : `rgb(${[36, 6, 1].map(d => { const v = Math.floor((k - 16) / d) % 6; return v ? v * 40 + 55 : 0; })})`; i += 2; }
    }
  }
}
