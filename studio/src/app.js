// Mcode Studio
import { EditorState, Compartment, Prec, RangeSetBuilder } from '@codemirror/state';
import { EditorView, Decoration, Direction, ViewPlugin, keymap, lineNumbers, highlightActiveLine, highlightActiveLineGutter, drawSelection, dropCursor, rectangularSelection, crosshairCursor, hoverTooltip, highlightSpecialChars, scrollPastEnd } from '@codemirror/view';
import { history, historyKeymap, defaultKeymap, indentWithTab, toggleComment } from '@codemirror/commands';
import { searchKeymap, highlightSelectionMatches, openSearchPanel } from '@codemirror/search';
import { autocompletion, completionKeymap, closeBrackets, closeBracketsKeymap, snippetCompletion, startCompletion } from '@codemirror/autocomplete';
import { setDiagnostics, lintGutter, lintKeymap } from '@codemirror/lint';
import { syntaxHighlighting, HighlightStyle, bracketMatching, foldGutter, foldKeymap, indentOnInput, foldService } from '@codemirror/language';
import { highlightTree, tags as c } from '@lezer/highlight';
import { json } from '@codemirror/lang-json';
import { html } from '@codemirror/lang-html';
import { css } from '@codemirror/lang-css';
import { javascript } from '@codemirror/lang-javascript';
import { markdown as mdLang } from '@codemirror/lang-markdown';
import { mcode, mcodeLanguage } from './mcode-lang.js';
import { t, setLang, isFa, num } from './i18n.js';
import { $, el, icon, api, esc, markdown, fuzzy, time, size, menu, dialog } from './util.js';
import { Output } from './console.js';

const app = { tabs: [], tab: null, folder: '', side: 'files', panel: 'output', settings: { theme: 'dark', lang: 'en', font: 14, recent: [], autosave: false, sideWidth: 264, panelHeight: 230 }, diags: [], infos: [], libs: [], open: new Set(), run: null };
const isMac = /Mac/.test(navigator.platform);
const base = p => p.split(/[\\/]/).pop();
const dirOf = p => p.replace(/[\\/][^\\/]*$/, '') || '/';
const rel = p => app.folder && p.startsWith(app.folder) ? p.slice(app.folder.length).replace(/^[\\/]/, '') : p;
const say = (msg, bad) => { const n = el('div', { class: 'toast' + (bad ? ' bad' : ''), role: 'status' }, msg); $('.toasts').append(n); setTimeout(() => n.remove(), bad ? 7000 : 3500); };
const guard = f => async (...a) => { try { return await f(...a); } catch (e) { say(e.message === 'offline' ? t('gone') : e.message, true); } };

// ------------------------------------------------------------ settings
let saveTimer;
function keep() {
  const s = app.settings; s.folder = app.folder; s.tabs = app.tabs.filter(x => x.path && x.kind !== 'draft').map(x => x.path); s.active = app.tab?.path || '';
  clearTimeout(saveTimer); saveTimer = setTimeout(() => api('settings', { Settings: s }).catch(() => {}), 400);
}
function applySettings() {
  const s = app.settings, r = document.documentElement;
  r.dataset.theme = s.theme; setLang(s.lang); r.style.setProperty('--code-size', s.font + 'px'); r.style.setProperty('--side', s.sideWidth + 'px'); r.style.setProperty('--panel', s.panelHeight + 'px');
}

// ------------------------------------------------------------ editor
const hl = HighlightStyle.define([
  { tag: [c.controlKeyword, c.definitionKeyword, c.keyword, c.operatorKeyword, c.moduleKeyword], color: 'var(--c-key)' }, { tag: c.standard(c.keyword), color: 'var(--c-say)', fontWeight: '600' },
  { tag: [c.string, c.special(c.string)], color: 'var(--c-str)' }, { tag: c.special(c.brace), color: 'var(--c-key)' }, { tag: [c.number, c.atom, c.bool, c.null], color: 'var(--c-num)' }, { tag: c.comment, color: 'var(--c-com)', fontStyle: 'italic' }, { tag: c.docComment, color: 'var(--c-doc)' },
  { tag: [c.typeName, c.className], color: 'var(--c-type)' }, { tag: c.definition(c.function(c.variableName)), color: 'var(--c-fn)', fontWeight: '600' }, { tag: [c.function(c.variableName), c.function(c.propertyName)], color: 'var(--c-fn)' },
  { tag: c.self, color: 'var(--c-self)' }, { tag: c.namespace, color: 'var(--c-type)' }, { tag: [c.operator, c.punctuation, c.bracket], color: 'var(--c-op)' }, { tag: c.meta, color: 'var(--c-num)' }, { tag: c.propertyName, color: 'var(--c-prop)' }, { tag: c.heading, fontWeight: '700', color: 'var(--c-key)' }, { tag: c.link, color: 'var(--accent)' }, { tag: c.tagName, color: 'var(--c-key)' }, { tag: c.attributeName, color: 'var(--c-prop)' },
]);
// columns count letters, the editor counts UTF-16 units
const toPos = (doc, line, col) => { line = Math.max(1, Math.min(line, doc.lines)); const l = doc.line(line); let i = 0, n = 1; for (const ch of l.text) { if (n >= col) break; i += ch.length; n++; } return l.from + i; };
const toCol = (doc, pos) => { const l = doc.lineAt(pos); return { line: l.number, col: [...l.text.slice(0, pos - l.from)].length + 1 }; };
const snippets = [
  ['func', 'func ${name}(${value}: ${text}) -> ${text}\n    return ${value}', 'a function'], ['if', 'if ${condition}\n    ${}', 'choose'], ['ifelse', 'if ${condition}\n    ${}\nelse\n    ${}', 'choose between two'], ['for', 'for ${item} in ${list}\n    ${}', 'repeat for every item'], ['while', 'while ${condition}\n    ${}', 'repeat while true'], ['repeat', 'repeat ${10}\n    ${}', 'repeat some times'],
  ['type', 'type ${Name}\n    ${field}: ${text}\n    func ${describe}() -> text = "{my.${field}}"', 'an own type'], ['match', 'match ${value}\n    ${1} -> ${}\n    else -> ${}', 'many cases'], ['try', 'try\n    ${}\ncatch e\n    say "problem: {e.message}"', 'handle problems'], ['test', 'test "${name}"\n    assert ${1 + 1 == 2}', 'a test'], ['choice', 'choice ${Name}\n    ${First}\n    ${Second}(${value}: ${int})', 'one of several'],
].map(([label, s, detail]) => snippetCompletion(s, { label, detail, type: 'snippet', boost: -5 }));
const overlay = () => Object.fromEntries(app.tabs.filter(x => x.state && x.path && isDirty(x) && x.path.endsWith('.mcode')).map(x => [x.path, textOf(x)]));
async function complete(cx) {
  const w = cx.matchBefore(/[\p{L}_][\p{L}\p{N}_]*$/u), dot = cx.matchBefore(/\.[\p{L}\p{N}_]*$/u);
  if (!dot && !w && !cx.explicit) return null;
  const line = cx.state.doc.lineAt(cx.pos), before = line.text.slice(0, cx.pos - line.from);
  if (/^\s*#/.test(before) || (/^[^"']*#/.test(before))) return null;
  const from = dot ? dot.from + 1 : w ? w.from : cx.pos;
  const use = /^\s*use\s+\w*$/.test(before);
  const inText = (before.replace(/\\./g, '').match(/"/g) || []).length % 2 === 1 && !/\{[^}]*$/.test(before);
  if (inText || /\d\.\w*$/.test(before)) return null;
  const { line: L, col: C } = toCol(cx.state.doc, cx.pos);
  let items;
  if (use) items = app.libs.map(l => ({ name: l.name, kind: 'module', doc: l.doc, type: '' }));
  else try { items = await api('complete', { Path: app.tab.path, Text: cx.state.doc.toString(), L, C, Files: overlay() }); } catch { return null; }
  if (cx.aborted) return null;
  if (w && !dot) items = items.filter(i => !(i.kind === 'keyword' && i.name === w.text));
  const options = items.map(i => ({ label: i.name, type: i.kind, detail: i.kind === 'field' || i.kind === 'variable' ? i.type.replace(/^[^:]*:/, '') : '', boost: i.name.length > 1 && i.kind !== 'keyword' ? 1 : 0,
    info: i.type || i.doc ? () => { const d = el('div', { class: 'cinfo', dir: 'ltr' }); if (i.type) d.append(el('code', { html: paint(i.type) })); if (i.doc) d.append(el('p', {}, i.doc)); return d; } : null,
    apply: i.kind === 'function' && !/^\s*[(]/.test(cx.state.sliceDoc(cx.pos, cx.pos + 1)) ? (v, comp, a, b) => { const none = /\(\)/.test(i.type) || !/\(/.test(i.type); v.dispatch({ changes: { from: a, to: b, insert: i.name + (none && dot ? '' : '()') }, selection: { anchor: a + i.name.length + (none ? (dot ? 0 : 2) : 1) } }); } : undefined }));
  return { from, options: dot || use ? options : [...options, ...snippets], validFor: /^[\p{L}\p{N}_]*$/u };
}
function infoAt(doc, pos) { const { line, col } = toCol(doc, pos); return app.infos.find(i => i.l === line && col >= i.c && col < i.e) || app.infos.find(i => i.l === line && col === i.e); }
const hover = hoverTooltip((v, pos) => {
  if (app.tab?.lang !== 'mcode') return null;
  const i = infoAt(v.state.doc, pos); if (!i || !i.t) return null;
  return { pos: toPos(v.state.doc, i.l, i.c), end: toPos(v.state.doc, i.l, i.e), above: true, create: () => { const dom = el('div', { class: 'cinfo hover', dir: 'ltr' }, el('code', { html: paint(i.t) })); if (i.d) dom.append(el('p', {}, i.d)); return { dom }; } };
}, { hoverTime: 350 });
// Persian and other right-to-left text inside code reads in its own direction
const RTL = /[\u0590-\u08ff\ufb1d-\ufefc]/, strong = /[A-Za-z\u0590-\u08ff\ufb1d-\ufefc]/;
function isolates(line) {
  if (!RTL.test(line)) return [];
  const found = [], add = (a, b) => { const s = line.slice(a, b).replace(/\{[^{}]*\}/g, ''), m = s.match(strong); if (m && RTL.test(m[0]) && b > a) found.push([a, b]); };
  const lead = line.match(/^\s*/)[0].length; if (RTL.test(line[lead])) { add(lead, line.trimEnd().length); return found; }
  for (let i = 0; i < line.length; i++) {
    const ch = line[i];
    if (ch === '#') { let a = i + 1; while (/[#\s]/.test(line[a] || '')) a++; add(a, line.trimEnd().length); break; }
    if (ch === '"' || ch === "'") { let j = i + 1, d = 0; for (; j < line.length; j++) { const k = line[j]; if (k === '\\') j++; else if (ch === '"' && k === '{') d++; else if (k === '}' && d) d--; else if (k === ch && !d) break; } add(i + 1, Math.min(j, line.length)); i = j; }
  }
  return found;
}
// code between braces inside such a text stays left-to-right
const inner = (line, a, b) => [...line.slice(a, b).matchAll(/\{[^{}]*\}/g)].map(m => [a + m.index, a + m.index + m[0].length]);
const rtlMark = Decoration.mark({ class: 'rtl', attributes: { dir: 'rtl' }, bidiIsolate: Direction.RTL }), ltrMark = Decoration.mark({ class: 'ltr', attributes: { dir: 'ltr' }, bidiIsolate: Direction.LTR });
const rtlText = ViewPlugin.fromClass(class {
  constructor(v) { this.build(v); }
  update(u) { if (u.docChanged || u.viewportChanged) this.build(u.view); }
  build(v) { const b = new RangeSetBuilder(); for (const { from, to } of v.visibleRanges) for (let p = from; p <= to;) { const l = v.state.doc.lineAt(p); for (const [a, z] of isolates(l.text)) { b.add(l.from + a, l.from + z, rtlMark); for (const [c, d] of inner(l.text, a, z)) b.add(l.from + c, l.from + d, ltrMark); } p = l.to + 1; } this.set = b.finish(); }
}, { provide: p => { const get = v => v.plugin(p)?.set ?? Decoration.none; return [EditorView.outerDecorations.of(get), Prec.lowest(EditorView.bidiIsolatedRanges.of(get))]; } });
// shows code with colours; right-to-left parts get their own direction
export function paint(code, language) { return code.split('\n').some(l => isolates(l).length) ? code.split('\n').map(l => { let out = '', at = 0; for (const [a, b] of isolates(l)) { out += colour(l, at, a, language) + '<bdo class="rtl" dir="rtl">'; let k = a; for (const [c, d] of inner(l, a, b)) { out += colour(l, k, c, language) + '<bdo class="rtl" dir="ltr">' + colour(l, c, d, language) + '</bdo>'; k = d; } out += colour(l, k, b, language) + '</bdo>'; at = b; } return out + colour(l, at, l.length, language); }).join('\n') : colour(code, 0, code.length, language); }
function colour(code, from, end, language = mcodeLanguage) {
  const tree = language.parser.parse(code); let out = '', at = from;
  highlightTree(tree, hl, (a, b, cls) => { a = Math.max(a, from); b = Math.min(b, end); if (a >= b) return; out += esc(code.slice(at, a)) + `<span class="${cls}">` + esc(code.slice(a, b)) + '</span>'; at = b; });
  return out + esc(code.slice(at, end));
}
// blocks can be folded by their indentation
const folds = foldService.of((state, from) => {
  const l = state.doc.lineAt(from), w = s => s.match(/^\s*/)[0].length; if (!l.text.trim()) return null;
  let end = null; for (let n = l.number + 1; n <= state.doc.lines; n++) { const x = state.doc.line(n); if (!x.text.trim()) continue; if (w(x.text) <= w(l.text)) break; end = x.to; }
  return end ? { from: l.to, to: end } : null;
});
const readOnly = new Compartment();
const languageOf = p => { const e = p.split('.').pop().toLowerCase(); return { mcode: ['mcode', mcode], json: ['json', json], html: ['html', html], svg: ['html', html], xml: ['html', html], css: ['css', css], js: ['js', javascript], md: ['md', mdLang] }[e] || ['text', null]; };
function makeState(tab, text) {
  const [name, support] = languageOf(tab.path); tab.lang = name;
  return EditorState.create({ doc: text, extensions: [
    lineNumbers(), highlightActiveLineGutter(), highlightSpecialChars(), history(), foldGutter({ openText: '⌄', closedText: '›' }), drawSelection(), dropCursor(), EditorState.allowMultipleSelections.of(true), indentOnInput(), bracketMatching(), closeBrackets(), rectangularSelection(), crosshairCursor(), highlightActiveLine(), highlightSelectionMatches(), scrollPastEnd(),
    syntaxHighlighting(hl), support ? support() : [], EditorState.tabSize.of(4), readOnly.of(EditorState.readOnly.of(!!tab.readOnly)),
    name === 'mcode' ? [rtlText, autocompletion({ override: [complete], icons: true }), hover, lintGutter(), folds] : [autocompletion()],
    EditorView.contentAttributes.of({ 'aria-label': base(tab.path), dir: 'ltr' }),
    keymap.of([{ key: 'F12', run: () => (definition(), true) }, { key: 'Mod-/', run: toggleComment }, { key: 'Ctrl-Space', run: startCompletion }, ...closeBracketsKeymap, ...defaultKeymap, ...searchKeymap, ...historyKeymap, ...foldKeymap, ...completionKeymap, ...lintKeymap, indentWithTab]),
    EditorView.domEventHandlers({ mousedown(e, v) { if (e.ctrlKey || e.metaKey) { const p = v.posAtCoords({ x: e.clientX, y: e.clientY }); if (p != null && definition(p)) { e.preventDefault(); return true; } } } }),
    EditorView.updateListener.of(u => { if (u.docChanged) changed(); if (u.selectionSet || u.docChanged) drawStatus(); }),
  ] });
}
let view;
const isDirty = x => x.state && !x.readOnly && !(x === app.tab ? view.state.doc : x.state.doc).eq(x.saved);
const textOf = x => (x === app.tab && view ? view.state : x.state).doc.toString();
let checkTimer, draftTimer, autoTimer;
function changed() {
  drawTabs(); clearTimeout(checkTimer); checkTimer = setTimeout(check, 300);
  clearTimeout(draftTimer); draftTimer = setTimeout(drafts, 500);
  if (app.settings.autosave) { clearTimeout(autoTimer); autoTimer = setTimeout(() => app.tab && isDirty(app.tab) && save(app.tab), 1200); }
}
// unsaved text survives a crash or an accidental close
function drafts() { const d = {}; for (const x of app.tabs) if (isDirty(x)) d[x.path] = textOf(x); try { localStorage.setItem('drafts', JSON.stringify(d)); } catch {} }
let checking = false, again = false;
async function check() {
  const tab = app.tab; if (!tab || tab.lang !== 'mcode' || tab.readOnly) { if (!tab?.readOnly) { app.diags = []; app.infos = []; drawProblems(); } return; }
  if (checking) { again = true; return; }
  checking = true;
  const doc = view.state.doc;
  try {
    const r = await api('check', { Path: tab.path, Text: doc.toString(), Files: overlay() });
    if (tab === app.tab && doc.eq(view.state.doc)) {
      app.diags = r.diags; app.infos = r.infos;
      view.dispatch(setDiagnostics(view.state, r.diags.filter(d => d.file === tab.path || !d.file).map(d => {
        const from = Math.min(toPos(doc, d.line || 1, d.col || 1), doc.length); let to = d.end > d.col ? toPos(doc, d.line, d.end) : from; if (to <= from) to = Math.min(doc.lineAt(from).to, from + 1);
        return { from, to: Math.max(from, to), severity: d.warn ? 'warning' : 'error', message: d.msg, renderMessage: () => el('div', { class: 'dmsg', dir: 'ltr' }, el('b', {}, d.msg), d.hint && el('div', {}, d.hint)) };
      }).sort((a, b) => a.from - b.from)));
      drawProblems();
    }
  } catch (e) { if (e.message === 'offline') offline(true); }
  checking = false; if (again) { again = false; check(); }
}
function definition(pos = view.state.selection.main.head) {
  const i = infoAt(view.state.doc, pos); if (!i || !i.df) return false;
  if (i.df.startsWith('std:')) { const n = i.df.slice(4); n === 'core' ? openGuide() : openDocs(n); return true; }
  openFile(i.df, i.dl, 1); return true;
}

// ------------------------------------------------------------ tabs
function show(tab) {
  if (app.tab?.state && view) { app.tab.state = view.state; app.tab.top = view.scrollDOM.scrollTop; }
  app.tab = tab;
  const main = $('.stage'); app.diags = []; app.infos = [];
  if (tab?.state) {
    if (!view) view = new EditorView({ parent: el('div', { class: 'editor' }) });
    main.replaceChildren(view.dom.parentElement || view.dom); view.setState(tab.state); requestAnimationFrame(() => { view.scrollDOM.scrollTop = tab.top || 0; }); view.focus(); check();
  } else main.replaceChildren(tab ? tab.dom : welcome());
  drawTabs(); drawStatus(); drawProblems(); markTree(); keep();
  document.title = (tab ? tab.title + ' - ' : '') + 'Mcode Studio';
}
function drawTabs() {
  $('.tabs').replaceChildren(...app.tabs.map(x => el('div', { class: 'tab' + (x === app.tab ? ' on' : '') + (isDirty(x) ? ' dirty' : ''), role: 'tab', tabIndex: 0, title: x.path || x.title, 'aria-selected': x === app.tab, onmousedown: e => { if (e.button === 1) { e.preventDefault(); closeTab(x); } else if (e.button === 0 && !e.target.closest('button') && x !== app.tab) show(x); }, onkeydown: e => { if (e.key === 'Enter') show(x); } },
    el('span', { class: 'dot ' + (x.lang || x.kind) }), el('bdi', {}, x.title), el('button', { class: 'close', 'aria-label': t('close'), onclick: () => closeTab(x), html: icon('x') }))));
  $('.tab.on')?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
}
async function closeTab(x) {
  if (isDirty(x)) { const a = await dialog(t('unsaved', x.title), '', [[t('cancel'), null], [t('dontSave'), 'no'], [t('save'), 'yes', true]]); if (!a) return; if (a === 'yes' && !await save(x)) return; }
  const i = app.tabs.indexOf(x); if (i < 0) return; app.tabs.splice(i, 1); if (x === app.tab) { app.tab = null; show(app.tabs[Math.min(i, app.tabs.length - 1)] || null); } else { drawTabs(); keep(); } drafts();
}
const pictures = /\.(png|jpe?g|gif|bmp|webp|ico)$/i;
const openFile = guard(async (path, line, col) => {
  let x = app.tabs.find(k => k.path === path);
  if (!x) {
    if (pictures.test(path)) { x = { kind: 'image', path, title: base(path), dom: el('div', { class: 'picture' }, el('img', { src: '/api/raw?path=' + encodeURIComponent(path), alt: base(path) })) }; }
    else if (/\.(pdf|exe|docx?|xlsx?|zip|db)$/i.test(path)) { if (/\.exe$/i.test(path)) say(base(path)); await api('open', { Path: path.replace(/\.exe$/i, m => m) }); return; }
    else {
      const r = await api('read', { Path: path }); x = app.tabs.find(k => k.path === path); if (!x) { x = { kind: 'file', path, title: base(path) }; x.state = makeState(x, r.text); x.saved = x.state.doc;
        const d = pendingDrafts[path]; if (d != null && d !== r.text) { x.state = x.state.update({ changes: { from: 0, to: x.state.doc.length, insert: d } }).state; say(t('restored')); } delete pendingDrafts[path]; }
    }
    if (!app.tabs.includes(x)) app.tabs.push(x);
  }
  show(x);
  if (line && x.state) { const p = toPos(view.state.doc, line, col || 1); view.dispatch({ selection: { anchor: p }, effects: EditorView.scrollIntoView(p, { y: 'center' }) }); view.focus(); }
});
let pendingDrafts = {}; try { pendingDrafts = JSON.parse(localStorage.getItem('drafts') || '{}'); } catch {}
const save = guard(async (x = app.tab) => {
  if (!x?.state || x.readOnly) return true;
  const doc = x === app.tab ? view.state.doc : x.state.doc; await api('write', { Path: x.path, Text: doc.toString() }); x.saved = doc; drawTabs(); drafts(); return true;
});
const saveAll = async () => { for (const x of app.tabs) if (isDirty(x) && !await save(x)) return false; return true; };
function page(kind, title, dom) { let x = app.tabs.find(k => k.kind === kind); if (!x) { x = { kind }; app.tabs.push(x); } x.title = title; x.dom = dom; show(x); return x; }

// ------------------------------------------------------------ side panels
const sides = ['files', 'search', 'libs', 'examples'];
function drawSide() {
  for (const b of document.querySelectorAll('.rail [data-side]')) b.classList.toggle('on', b.dataset.side === app.side);
  const s = $('.side'); s.hidden = !app.side; $('.shell').classList.toggle('noside', !app.side); if (!app.side) return;
  ({ files: drawFiles, search: drawSearch, libs: drawLibs, examples: drawExamples })[app.side](s);
}
const head = (title, ...b) => el('header', {}, el('h2', {}, title), el('div', { class: 'tools' }, b));
const tool = (i, label, f) => el('button', { class: 'tool', title: label, 'aria-label': label, onclick: f, html: icon(i) });
async function drawFiles(s) {
  if (!app.folder) { s.replaceChildren(head(t('files')), el('div', { class: 'empty' }, el('p', {}, t('noFolder')), el('button', { class: 'main', onclick: newProject }, t('newProject')), el('button', { onclick: pickFolder }, t('openFolder')))); return; }
  const tree = el('div', { class: 'tree', role: 'tree', oncontextmenu: e => { if (e.target === tree) { e.preventDefault(); treeMenu(e, { path: app.folder, dir: true, root: true }); } } });
  s.replaceChildren(head(base(app.folder) || app.folder, tool('plus', t('newFile'), () => create(target(), false)), tool('folderplus', t('newFolder'), () => create(target(), true)), tool('refresh', 'Refresh', () => drawSide())), tree);
  await branch(tree, app.folder, 0); markTree();
}
const target = () => app.tab?.path?.startsWith(app.folder) ? dirOf(app.tab.path) : app.folder;
async function branch(box, path, depth) {
  let r; try { r = await api('list', { Path: path }); } catch (e) { box.append(el('div', { class: 'empty' }, e.message)); return; }
  const rows = [];
  for (const i of r.items) {
    const kids = el('div', { class: 'kids', role: 'group' });
    const row = el('button', { class: 'row', role: 'treeitem', style: `--d:${depth}`, title: i.path, onclick: async () => { if (!i.dir) return openFile(i.path); const on = app.open.has(i.path); on ? app.open.delete(i.path) : app.open.add(i.path); row.classList.toggle('open', !on); kids.replaceChildren(); if (!on) await branch(kids, i.path, depth + 1); markTree(); }, oncontextmenu: e => { e.preventDefault(); treeMenu(e, i); }, onkeydown: e => { if (e.key === 'F2') rename(i); if (e.key === 'Delete') remove(i); if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { const a = [...document.querySelectorAll('.tree .row')]; a[a.indexOf(row) + (e.key === 'ArrowDown' ? 1 : -1)]?.focus(); e.preventDefault(); } } },
      el('span', { class: 'fi ' + (i.dir ? 'dir' : /\.mcode$/.test(i.name) ? 'mc' : ''), html: icon(i.dir ? 'right' : /\.mcode$/.test(i.name) ? 'star' : 'file') }), el('bdi', {}, i.name));
    row.dataset.path = i.path; rows.push(row, kids);
    if (i.dir && app.open.has(i.path)) { row.classList.add('open'); await branch(kids, i.path, depth + 1); }
  }
  box.replaceChildren(...rows);
}
function markTree() { for (const r of document.querySelectorAll('.tree .row')) r.classList.toggle('on', r.dataset.path === app.tab?.path); }
function treeMenu(e, i) {
  const d = i.dir ? i.path : dirOf(i.path);
  menu(e.clientX, e.clientY, [{ label: t('newFile'), run: () => create(d, false) }, { label: t('newFolder'), run: () => create(d, true) }, ...(i.root ? [] : ['-', { label: t('rename'), key: 'F2', run: () => rename(i) }, { label: t('remove'), key: 'Del', danger: true, run: () => remove(i) }]), '-', { label: t('openOutside'), run: guard(() => api('open', { Path: i.path })) }]);
}
const askName = (title, value) => { const f = el('input', { value, spellcheck: false, dir: 'auto', 'aria-label': t('name') }); return dialog(title, f, [[t('cancel'), null], [t('create'), () => f.value.trim() || undefined, true]]); };
const create = guard(async (dir, folder) => {
  if (!dir) { return newProject(); }
  let n = await askName(folder ? t('newFolder') : t('newFile'), folder ? '' : 'new.mcode'); if (!n) return;
  if (!folder && !n.includes('.')) n += '.mcode';
  const p = await api('create', { Path: dir, Name: n, Dir: folder }); if (dir !== app.folder) app.open.add(dir); if (app.side !== 'files') app.side = 'files'; await drawSide(); if (!folder) openFile(p);
});
const rename = guard(async i => {
  const f = el('input', { value: i.name, spellcheck: false, dir: 'auto', 'aria-label': t('name') }); const n = await dialog(t('rename'), f, [[t('cancel'), null], [t('rename'), () => f.value.trim() || undefined, true]]); if (!n || n === i.name) return;
  const to = await api('rename', { Path: i.path, Name: n });
  for (const x of app.tabs) if (x.path === i.path || i.dir && x.path?.startsWith(i.path)) { x.path = to + x.path.slice(i.path.length); x.title = base(x.path); } drawTabs(); drawSide(); keep();
});
const remove = guard(async i => {
  if (!await dialog(t('askDelete', i.name), '', [[t('cancel'), null], [t('remove'), true, true]])) return;
  await api('delete', { Path: i.path }); app.tabs = app.tabs.filter(x => { const gone = x.path === i.path || i.dir && x.path?.startsWith(i.path + '/') || i.dir && x.path?.startsWith(i.path + '\\'); if (gone && x === app.tab) { app.tab = null; } return !gone; }); if (!app.tab) show(app.tabs[0] || null); drawTabs(); drawSide();
});
function drawSearch(s) {
  const list = el('div', { class: 'hits' }); let timer;
  const f = el('input', { class: 'field', placeholder: t('searchHint'), 'aria-label': t('searchHint'), spellcheck: false, dir: 'auto', value: app.query || '', oninput: () => { clearTimeout(timer); timer = setTimeout(go, 200); } });
  const go = guard(async () => {
    app.query = f.value; if (!app.folder || !f.value.trim()) { list.replaceChildren(); return; }
    const r = await api('search', { Path: app.folder, Query: f.value }); if (f.value !== app.query) return; list.replaceChildren(); let file;
    if (!r.length) list.append(el('p', { class: 'empty' }, t('noHits')));
    for (const h of r) { if (h.rel !== file) list.append(el('div', { class: 'hfile', dir: 'ltr' }, file = h.rel)); const at = h.text.toLowerCase().indexOf(f.value.toLowerCase()), a = Math.max(0, at - 24); list.append(el('button', { class: 'hit', dir: 'ltr', onclick: () => openFile(h.path, h.line, h.col) }, el('i', {}, h.line), (a ? '…' : '') + h.text.slice(a, at).trimStart(), el('mark', {}, h.text.slice(at, at + f.value.length)), h.text.slice(at + f.value.length))); }
  });
  s.replaceChildren(head(t('search')), f, list); f.focus(); go();
}
function drawLibs(s) {
  const list = el('div', { class: 'cards' }); const f = el('input', { class: 'field', placeholder: t('libHint'), 'aria-label': t('libHint'), spellcheck: false, oninput: () => fill() });
  const fill = () => list.replaceChildren(...app.libs.filter(l => fuzzy(f.value, l.name + ' ' + l.doc) > (f.value ? 500 : 0)).map(l => el('button', { class: 'card' + (app.tab?.lib === l.name ? ' on' : ''), 'data-lib': l.name, dir: 'ltr', onclick: () => openDocs(l.name) }, el('b', {}, l.name), el('span', {}, l.doc))));
  s.replaceChildren(head(t('libs') + ' ' + num(app.libs.length)), f, list); fill();
}
const drawExamples = guard(async s => {
  const r = await api('examples'); if (app.side !== 'examples') return;
  s.replaceChildren(head(t('examples')), el('div', { class: 'cards' }, r.map(x => el('button', { class: 'card', dir: 'ltr', onclick: () => openExample(x.name) }, el('b', {}, x.name.replace(/^\d+_/, '').replace(/_/g, ' ')), el('span', { dir: 'auto' }, x.doc)))));
});
const openExample = guard(async name => { const r = await api('example', { Name: name }); if (!app.folder) await setFolder(r.folder); openFile(r.file); });

// ------------------------------------------------------------ documentation
const openDocs = guard(async name => {
  const r = await api('docs', { Name: name }); const list = el('div', { class: 'items' });
  const f = el('input', { class: 'field', placeholder: t('fnHint'), 'aria-label': t('fnHint'), spellcheck: false, oninput: () => fill() });
  const fill = () => {
    list.replaceChildren(); let owner = '';
    for (const i of r.items) {
      if (f.value && !(i.name + ' ' + i.doc + ' ' + i.owner).toLowerCase().includes(f.value.toLowerCase())) continue;
      if (i.owner !== owner && i.kind !== 'type') { owner = i.owner; if (owner) list.append(el('h3', {}, owner)); }
      if (i.kind === 'type' || i.kind === 'choice' || i.kind === 'interface') owner = i.owner;
      list.append(el('div', { class: 'item ' + i.kind }, el('code', { html: paint(i.sig) }), i.doc && el('p', { dir: 'auto' }, i.doc)));
    }
  };
  const can = app.tabs.some(x => x.lang === 'mcode' && !x.readOnly);
  const x = page('docs', name, el('div', { class: 'doc' }, el('article', { dir: 'ltr' }, el('div', { class: 'dochead' }, el('h1', {}, name), can && el('button', { class: 'main', dir: isFa() ? 'rtl' : 'ltr', onclick: () => addUse(name) }, t('addUse', name))), el('p', { class: 'lead' }, r.doc), f, list)));
  x.lib = name; fill(); for (const b of document.querySelectorAll('.side .card[data-lib]')) b.classList.toggle('on', b.dataset.lib === name);
});
function addUse(name) {
  const x = lastCode() ; if (!x) return; show(x); const s = view.state.doc.toString(); if (new RegExp(`^use ${name}\\b`, 'm').test(s)) { view.focus(); return; }
  const lines = s.split('\n'); let n = 0; for (let i = 0; i < lines.length; i++) { if (/^use /.test(lines[i])) n = i + 1; else if (!n && !/^\s*(#|$)/.test(lines[i])) { n = i; break; } }
  const at = n < view.state.doc.lines ? view.state.doc.line(n + 1).from : view.state.doc.length; view.dispatch({ changes: { from: at, insert: `use ${name}\n` } }); view.focus();
}
const lastCode = () => app.tab?.lang === 'mcode' && !app.tab.readOnly ? app.tab : [...app.tabs].reverse().find(x => x.lang === 'mcode' && !x.readOnly);
const openGuide = guard(async () => {
  const g = await api('guide', { Lang: app.settings.lang }); const codes = [];
  const body = el('article', { dir: isFa() ? 'rtl' : 'ltr', html: markdown(g, (code, lang) => { codes.push(code); return `<div class="sample" dir="ltr"><pre><code>${lang === 'mcode' ? paint(code) : esc(code)}</code></pre>${lang === 'mcode' ? `<button data-code="${codes.length - 1}">${icon('run')}${t('tryIt')}</button>` : ''}</div>`; }) });
  const toc = el('nav', { class: 'toc', dir: isFa() ? 'rtl' : 'ltr' }, [...body.querySelectorAll('h2')].map(h => el('a', { href: '#', onclick: e => { e.preventDefault(); h.scrollIntoView({ behavior: 'smooth' }); } }, h.textContent)));
  body.addEventListener('click', e => { const b = e.target.closest('[data-code]'); if (b) tryCode(codes[b.dataset.code]); });
  page('guide', t('learn'), el('div', { class: 'doc guide' }, toc, body));
});
const tryCode = guard(async code => {
  const p = app.state.projects + app.state.sep + 'Playground' + app.state.sep + 'try.mcode'; await api('write', { Path: p, Text: code + '\n' });
  const x = app.tabs.find(k => k.path === p); if (x) { show(x); view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: code + '\n' } }); x.saved = view.state.doc; drawTabs(); } else await openFile(p);
  run('run');
});

// ------------------------------------------------------------ folders and projects
const setFolder = guard(async p => { app.folder = p; app.open.clear(); app.settings.recent = [p, ...app.settings.recent.filter(x => x !== p)].slice(0, 8); app.side = 'files'; app.fileList = null; await drawSide(); keep(); });
async function browse(start) {
  const list = el('div', { class: 'folders' }), at = el('input', { class: 'field', dir: 'ltr', spellcheck: false, 'aria-label': t('where'), onkeydown: e => { if (e.key === 'Enter') { e.preventDefault(); e.stopPropagation(); go(at.value); } } }); let here = '';
  const go = async p => { try { const r = await api('list', { Path: p, Dir: true }); here = r.path; at.value = r.path; list.replaceChildren(...(r.path ? [el('button', { class: 'row', onclick: () => go(r.parent) }, el('span', { html: icon('up') }), '..')] : []), ...r.items.map(i => el('button', { class: 'row', onclick: () => go(i.path) }, el('span', { class: 'fi dir', html: icon('files') }), el('bdi', {}, i.name)))); } catch (e) { say(e.message, true); } };
  await go(start || ''); return dialog(t('openFolder'), el('div', { class: 'browser' }, at, list), [[t('cancel'), null], [t('chooseThis'), () => here || undefined, true]], 'wide');
}
const pickFolder = guard(async () => { const p = await browse(app.folder ? dirOf(app.folder) : ''); if (p) await setFolder(p); });
const newProject = guard(async (_, kind = 'console') => {
  if (typeof kind !== 'string') kind = 'console';
  const f = el('input', { value: 'my_app', spellcheck: false, dir: 'auto', 'aria-label': t('name') }); let k = kind, where = app.state.projects;
  const w = el('button', { class: 'field pick', type: 'button', dir: 'ltr', onclick: async () => { const p = await browse(where); if (p) { where = p; w.textContent = p; } } }, where);
  const kinds = el('div', { class: 'kinds' }, app.state.kinds.map(x => el('label', {}, el('input', { type: 'radio', name: 'kind', checked: x === k, onchange: () => { k = x; } }), el('b', {}, t('kind_' + x)), el('span', {}, t('kdoc_' + x)))));
  const n = await dialog(t('newProject'), el('div', { class: 'form' }, kinds, el('label', { class: 'line' }, t('name'), f), el('div', { class: 'line' }, el('span', {}, t('where')), w)), [[t('cancel'), null], [t('create'), () => f.value.trim() || undefined, true]], 'wide');
  if (!n) return; const r = await api('project', { Kind: k, Name: n, Path: where }); await setFolder(r.folder); openFile(r.file);
});
function welcome() {
  const order = ['console', 'gui', 'game', 'web', 'api', 'desktop'].filter(k => app.state.kinds.includes(k));
  return el('div', { class: 'welcome' }, el('div', { class: 'hero' }, el('img', { src: 'logo.svg', alt: '', width: 84, height: 84 }), el('div', {}, el('h1', {}, 'Mcode'), el('p', {}, t('tagline')))),
    el('div', { class: 'cols' }, el('section', {}, el('h2', {}, t('newProject')), el('div', { class: 'kindcards' }, order.map(k => el('button', { onclick: () => newProject(null, k) }, el('b', {}, t('kind_' + k)), el('span', {}, t('kdoc_' + k)))))),
      el('section', { class: 'start' }, el('h2', {}, t('start')), el('button', { class: 'link', onclick: openGuide }, el('span', { html: icon('learn') }), t('learn')), el('button', { class: 'link', onclick: () => { app.side = 'examples'; drawSide(); } }, el('span', { html: icon('examples') }), t('examples')), el('button', { class: 'link', onclick: pickFolder }, el('span', { html: icon('files') }), t('openFolder')),
        app.settings.recent.length ? [el('h2', {}, t('recent')), app.settings.recent.slice(0, 5).map(p => el('button', { class: 'link', title: p, onclick: () => setFolder(p) }, el('bdi', {}, base(p) || p), el('small', { dir: 'ltr' }, dirOf(p))))] : null)),
    el('p', { class: 'ver', dir: 'ltr' }, 'Mcode ' + app.state.version));
}

// ------------------------------------------------------------ running
let out;
const run = guard(async mode => {
  const x = lastCode(); if (!x) { say(t('nothingToRun')); return; }
  if (!await saveAll()) return;
  openPanel('output'); out.clear(); setRun({ mode, id: 0, state: mode === 'build' ? 'building' : 'compiling', title: x.title, path: x.path }); app.run.id = await api('run', { Path: x.path, Mode: mode });
});
const stop = guard(() => api('stop'));
function setRun(r) {
  app.run = r; const b = !!r; document.body.classList.toggle('busy', b); $('.stopb').hidden = !b; $('.input').hidden = !(b && r.state === 'running' && r.mode !== 'window');
  $('.state').replaceChildren(...(b ? [t(r.state) + ' · ', el('bdi', {}, r.title)] : [])); $('.empty-out').hidden = b || out.box.childNodes.length > 0;
}
function event(e) {
  if (app.run && app.run.id === 0 && e.id) app.run.id = e.id; if (e.id && app.run?.id !== e.id) return;
  if (e.type === 'out') out.write(e.text, e.kind);
  if (e.type === 'started') { setRun({ ...app.run, state: 'running' }); if (document.activeElement === document.body || $('.panel').contains(document.activeElement)) $('.input input').focus(); }
  if (e.type === 'built') { out.note(el('span', {}, t('built', '\u2068' + base(e.path) + '\u2069', size(e.size)) + '  ', el('a', { href: '#', onclick: ev => { ev.preventDefault(); ev.stopPropagation(); api('open', { Path: dirOf(e.path) }); } }, t('showFile'))), 'note good'); if (app.side === 'files') drawSide(); app.built = true; }
  if (e.type === 'exit') { if (e.stopped) out.note(t('stopped')); else if (!(e.mode === 'build' && e.code === 0)) out.note(e.code ? t('failed', num(e.code), time(e.ms)) : t('finished', time(e.ms)), 'note ' + (e.code ? 'bad' : 'good')); setRun(null); if (app.side === 'files') refreshSoon(); }
}
let rs; const refreshSoon = () => { clearTimeout(rs); rs = setTimeout(() => app.side === 'files' && app.folder && drawSide(), 300); };
let live = true;
function offline(on) { if (live === !on) return; live = !on; $('.offline').hidden = !on; }
function connect() { const s = new EventSource('/api/events'); s.onmessage = m => event(JSON.parse(m.data)); s.onopen = () => offline(false); s.onerror = () => { setTimeout(() => { if (s.readyState !== 1) offline(true); }, 2500); if (s.readyState === 2) setTimeout(connect, 2000); }; }

// ------------------------------------------------------------ bottom panel and status
function openPanel(name) { app.panel = name; const p = $('.panel'); p.hidden = !name; for (const b of p.querySelectorAll('[data-panel]')) b.classList.toggle('on', b.dataset.panel === name); $('.output').hidden = name !== 'output'; $('.problems').hidden = name !== 'problems'; }
function drawProblems() {
  const p = $('.problems'), e = app.diags.filter(d => !d.warn).length, w = app.diags.length - e;
  p.replaceChildren(...(app.diags.length ? app.diags.map(d => el('button', { class: 'problem' + (d.warn ? ' warn' : ''), dir: 'ltr', onclick: () => d.file ? openFile(d.file, d.line, d.col) : null }, el('b', {}, d.msg), d.hint && el('span', {}, d.hint), el('i', {}, `${base(d.file || '')}:${d.line}`))) : [el('p', { class: 'empty' }, t('noProblems'))]));
  $('[data-panel=problems] i').textContent = app.diags.length ? num(app.diags.length) : ''; const s = $('.health'); s.className = 'health ' + (e ? 'bad' : w ? 'warn' : 'good'); s.textContent = app.tab?.lang !== 'mcode' || app.tab.readOnly ? '' : e ? t('errors', num(e)) : w ? t('warnings', num(w)) : t('ok');
}
function drawStatus() { const x = app.tab; $('.pos').textContent = x?.state && view ? (() => { const { line, col } = toCol(view.state.doc, view.state.selection.main.head); return `${t('line')} ${num(line)}، ${t('column')} ${num(col)}`.replace('،', isFa() ? '،' : ','); })() : ''; $('.crumb').textContent = x?.path ? rel(x.path) : ''; }

// ------------------------------------------------------------ commands
const commands = () => [
  ['run', t('run'), 'F5', () => run('run')], ['stop', t('stop'), 'Shift+F5', stop], ['test', t('test'), 'F6', () => run('test')], ['build', t('build'), 'F7', () => run('build')], ['runWindow', t('runWindow'), 'Ctrl+F5', () => run('window')],
  ['save', t('save'), 'Ctrl+S', () => save()], ['saveAll', t('saveAll'), 'Ctrl+Shift+S', saveAll], ['newProject', t('newProject'), '', () => newProject()], ['newFile', t('newFile'), 'Ctrl+N', () => create(target(), false)], ['openFolder', t('openFolder'), 'Ctrl+O', pickFolder], ['close', t('close'), 'Ctrl+W', () => app.tab && closeTab(app.tab)],
  ['goto', t('goto'), 'Ctrl+P', () => palette(true)], ['find', t('find'), 'Ctrl+F', () => view && openSearchPanel(view)], ['search', t('searchHint'), 'Ctrl+Shift+F', () => { app.side = 'search'; drawSide(); }], ['definition', t('definition'), 'F12', () => view && definition()], ['comment', t('comment'), 'Ctrl+/', () => view && toggleComment(view)],
  ['learn', t('learn'), 'F1', openGuide], ['libs', t('libs'), '', () => { app.side = 'libs'; drawSide(); }], ['examples', t('examples'), '', () => { app.side = 'examples'; drawSide(); }], ['welcome', t('welcome'), '', () => page('welcome', t('welcome'), welcome())], ['settings', t('settings'), 'Ctrl+,', settings],
  ['theme', t('theme') + ': ' + t(app.settings.theme === 'dark' ? 'light' : 'dark'), '', () => { app.settings.theme = app.settings.theme === 'dark' ? 'light' : 'dark'; applySettings(); keep(); }], ['lang', isFa() ? 'English' : 'فارسی', '', () => switchLang(isFa() ? 'en' : 'fa')],
];
const byName = Object.fromEntries(['run', 'stop', 'test', 'build', 'runWindow', 'save', 'saveAll', 'newProject', 'newFile', 'openFolder', 'close', 'goto', 'find', 'search', 'definition', 'comment', 'learn', 'libs', 'examples', 'welcome', 'settings', 'theme', 'lang'].map(n => [n, () => commands().find(x => x[0] === n)[3]()]));
const keys = { 'F5': 'run', 'Shift+F5': 'stop', 'F6': 'test', 'F7': 'build', 'Ctrl+F5': 'runWindow', 'Ctrl+S': 'save', 'Ctrl+Shift+S': 'saveAll', 'Ctrl+N': 'newFile', 'Ctrl+O': 'openFolder', 'Ctrl+W': 'close', 'Alt+W': 'close', 'Ctrl+P': 'goto', 'Ctrl+Shift+F': 'search', 'F1': 'learn', 'Ctrl+,': 'settings' };
addEventListener('keydown', e => {
  const code = /^Key/.test(e.code) ? e.code.slice(3) : e.code === 'Comma' ? ',' : e.key; const k = (e.ctrlKey || e.metaKey ? 'Ctrl+' : '') + (e.altKey ? 'Alt+' : '') + (e.shiftKey ? 'Shift+' : '') + code;
  if (k === 'Ctrl+Shift+P') { e.preventDefault(); palette(false); return; }
  if (document.querySelector('dialog[open]')) { if (/^F\d|^Ctrl\+[SNOWP]$/.test(k)) e.preventDefault(); return; }
  if (keys[k]) { e.preventDefault(); e.stopPropagation(); byName[keys[k]](); } else if (k === 'Ctrl+R') e.preventDefault();
}, true);
async function palette(files) {
  if (files && app.folder && !app.fileList) try { app.fileList = await api('files', { Path: app.folder }); } catch { app.fileList = []; }
  setTimeout(() => { app.fileList = null; }, 5000);
  const list = el('div', { class: 'plist' }); let at = 0, rows = [];
  const f = el('input', { class: 'field', placeholder: files ? t('quickOpen') : t('commands'), 'aria-label': t('commands'), spellcheck: false, dir: 'auto' });
  const all = files ? (app.fileList || []).map(p => ({ a: base(p), b: dirOf(p) === p ? '' : p, run: () => openFile(app.folder + app.state.sep + p) })) : commands().map(([, a, b, run]) => ({ a, b, run }));
  const fill = () => { at = 0; rows = all.map(x => [fuzzy(f.value, x.a + (files ? ' ' + x.b : '')), x]).filter(x => x[0] > 0).sort((a, b) => b[0] - a[0]).slice(0, 60).map(x => x[1]); draw(); };
  const draw = () => { list.replaceChildren(...rows.map((x, i) => el('button', { class: i === at ? 'on' : '', tabIndex: -1, onclick: () => { d.finish(null); x.run(); } }, el('bdi', {}, x.a), el('small', { dir: 'ltr' }, x.b)))); list.children[at]?.scrollIntoView({ block: 'nearest' }); };
  f.oninput = fill; f.onkeydown = e => { if (e.key === 'ArrowDown') { at = Math.min(at + 1, rows.length - 1); draw(); e.preventDefault(); } if (e.key === 'ArrowUp') { at = Math.max(at - 1, 0); draw(); e.preventDefault(); } if (e.key === 'Enter') { e.preventDefault(); e.stopPropagation(); const x = rows[at]; d.finish(null); x?.run(); } };
  const done = dialog('', el('div', {}, f, list), [], 'palette'); const d = $('dialog.palette'); d.addEventListener('mousedown', e => { if (e.target === d) d.finish(null); }); fill(); await done;
}
function switchLang(l) { app.settings.lang = l; applySettings(); keep(); frame(); for (const x of app.tabs) if (x.kind === 'guide') { openGuide(); return; } show(app.tab); }
function settings() {
  const s = app.settings, set = (k, v) => { s[k] = v; applySettings(); keep(); };
  const pick = (k, vs) => el('div', { class: 'pickrow' }, vs.map(([v, label]) => el('button', { class: s[k] === v ? 'on' : '', type: 'button', onclick: e => { for (const b of e.currentTarget.parentElement.children) b.classList.toggle('on', b === e.currentTarget); if (k === 'lang') { switchLang(v); $('dialog[open]').finish(null); settings(); } else set(k, v); } }, label)));
  dialog(t('settings'), el('div', { class: 'form' }, el('div', { class: 'line' }, el('span', {}, t('language')), pick('lang', [['fa', 'فارسی'], ['en', 'English']])), el('div', { class: 'line' }, el('span', {}, t('theme')), pick('theme', [['dark', t('dark')], ['light', t('light')]])), el('label', { class: 'line' }, t('fontSize'), el('input', { type: 'range', min: 11, max: 24, value: s.font, oninput: e => { set('font', +e.target.value); view?.requestMeasure(); } })), el('label', { class: 'line' }, t('autosave'), el('input', { type: 'checkbox', checked: s.autosave, onchange: e => set('autosave', e.target.checked) }))), [[t('close'), null, true]]);
}

// ------------------------------------------------------------ frame
function drag(handle, key, get) { handle.addEventListener('pointerdown', e => { e.preventDefault(); handle.setPointerCapture(e.pointerId); const move = m => { app.settings[key] = get(m); applySettings(); }; const up = () => { handle.removeEventListener('pointermove', move); keep(); }; handle.addEventListener('pointermove', move); handle.addEventListener('pointerup', up, { once: true }); }); }
function frame() {
  const keepOut = out ? [...out.box.childNodes] : [], v = view?.dom.parentElement; v?.remove();
  const railb = (s, i) => el('button', { 'data-side': s, title: t(s), 'aria-label': t(s), onclick: () => { app.side = app.side === s ? null : s; drawSide(); }, html: icon(i) });
  const btn = e => { const r = e.currentTarget.getBoundingClientRect(); return [isFa() ? r.right - 200 : r.left, r.bottom + 4]; };
  const item = n => { const x = commands().find(k => k[0] === n); return { label: x[1], key: x[2], run: x[3] }; };
  document.querySelectorAll('.shell, .toasts').forEach(x => x.remove());
  document.body.prepend(el('div', { class: 'shell' },
    el('div', { class: 'top' }, el('button', { class: 'brand', title: t('welcome'), onclick: () => byName.welcome() }, el('img', { src: 'logo.svg', alt: '', width: 24, height: 24 }), el('b', {}, 'Mcode')),
      el('button', { class: 'text', onclick: e => menu(...btn(e), [item('newProject'), item('newFile'), item('openFolder'), '-', item('save'), item('saveAll'), item('close'), '-', item('settings')]) }, t('fileMenu')), el('button', { class: 'text', onclick: () => palette(false) }, t('palette')),
      el('span', { class: 'crumb', dir: 'ltr' }), el('span', { class: 'gap' }),
      el('button', { class: 'stopb', hidden: true, title: 'Shift+F5', onclick: stop }, el('span', { html: icon('stop') }), t('stop')),
      el('div', { class: 'runs' }, el('button', { class: 'runb', title: 'F5', onclick: () => run('run') }, el('span', { html: icon('run') }), t('run')), el('button', { class: 'more', 'aria-label': t('palette'), onclick: e => menu(...btn(e), [item('run'), item('test'), item('build'), item('runWindow')]), html: icon('down') })),
      el('button', { class: 'buildb', title: 'F7', onclick: () => run('build') }, el('span', { html: icon('build') }), t('build'))),
    el('div', { class: 'offline', role: 'alert', hidden: live }, t('gone')),
    el('nav', { class: 'rail', 'aria-label': 'Main' }, railb('files', 'files'), railb('search', 'search'), railb('libs', 'libs'), railb('examples', 'examples'), el('button', { title: t('learn'), 'aria-label': t('learn'), onclick: openGuide, html: icon('learn') }), el('span', { class: 'gap' }), el('button', { title: t('settings'), 'aria-label': t('settings'), onclick: settings, html: icon('settings') })),
    el('aside', { class: 'side' }), el('div', { class: 'vbar' }),
    el('main', { class: 'main' }, el('div', { class: 'tabs', role: 'tablist' }), el('div', { class: 'stage' }),
      el('div', { class: 'panel' }, el('div', { class: 'hbar' }), el('div', { class: 'phead' }, el('button', { 'data-panel': 'output', onclick: () => openPanel('output') }, t('output')), el('button', { 'data-panel': 'problems', onclick: () => openPanel('problems') }, t('problems'), ' ', el('i')), el('span', { class: 'state', dir: 'auto' }), el('span', { class: 'gap' }), el('button', { class: 'tool', title: t('clear'), 'aria-label': t('clear'), onclick: () => { out.clear(); setRun(app.run); }, html: icon('trash') }), el('button', { class: 'tool', title: t('hidePanel'), 'aria-label': t('hidePanel'), onclick: () => openPanel(null), html: icon('down') })),
        el('div', { class: 'output' }, el('p', { class: 'empty empty-out' }, t('outputEmpty')), el('pre', { class: 'text', dir: 'ltr', tabIndex: 0, 'aria-label': t('output') }), el('form', { class: 'input', hidden: true, onsubmit: e => { e.preventDefault(); const f = $('input', e.target); out.write(f.value + '\n', 'typed'); api('input', { Text: f.value + '\n' }).catch(() => {}); f.value = ''; } }, el('span', {}, '›'), el('input', { placeholder: t('inputHint'), 'aria-label': t('inputHint'), spellcheck: false, autocomplete: 'off', dir: 'auto' }))),
        el('div', { class: 'problems', hidden: true }))),
    el('footer', { class: 'status' }, el('button', { class: 'health', onclick: () => openPanel(app.panel === 'problems' ? null : 'problems') }), el('span', { class: 'gap' }), el('span', { class: 'pos' }), el('span', { dir: 'ltr' }, 'Mcode ' + app.state.version))),
    el('div', { class: 'toasts' }));
  out = new Output($('.output .text'), (f, l, col) => { const x = app.tabs.find(k => k.title === f); const p = x ? x.path : app.run?.path ? dirOf(app.run.path) + app.state.sep + f : lastCode() ? dirOf(lastCode().path) + app.state.sep + f : null; if (p) openFile(p, l, col); }, u => guard(() => api('open', { Path: u }))());
  out.box.append(...keepOut); if (v) $('.stage').append(v);
  drag($('.vbar'), 'sideWidth', e => Math.max(170, Math.min(560, isFa() ? innerWidth - e.clientX - 48 : e.clientX - 48))); drag($('.hbar'), 'panelHeight', e => Math.max(90, Math.min(innerHeight - 200, innerHeight - e.clientY - 26)));
  openPanel(app.panel); setRun(app.run); drawSide(); drawTabs();
}
addEventListener('beforeunload', e => { drafts(); if (app.tabs.some(isDirty)) e.preventDefault(); });
(async () => {
  try { app.state = await api('state'); } catch (e) { document.body.textContent = e.message; return; }
  Object.assign(app.settings, app.state.settings || { lang: /^fa/.test(navigator.language) ? 'fa' : 'en', theme: matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark' });
  applySettings(); app.libs = await api('docs'); app.folder = app.state.folder || app.settings.folder || '';
  if (app.folder) try { await api('list', { Path: app.folder }); } catch { app.folder = ''; }
  frame(); connect();
  const tabs = app.state.folder ? [] : app.settings.tabs || [], active = app.settings.active;
  for (const p of tabs) await openFile(p); if (app.state.file) await openFile(app.state.file);
  if (app.state.folder && !app.state.file) { const m = app.state.folder + app.state.sep + 'main.mcode'; try { await api('read', { Path: m }); await openFile(m); } catch {} }
  const x = app.tabs.find(k => k.path === active) || app.tab; show(x || null);
})();
window.mcodeStudio = { app, get view() { return view; } };
