// Mcode for Visual Studio Code
'use strict';
const vscode = require('vscode'), path = require('path'), fs = require('fs'), os = require('os');
const { spawn } = require('child_process');

function findMcode() {
  const set = vscode.workspace.getConfiguration('mcode').get('path');
  if (set) return set;
  const win = process.platform === 'win32', exe = win ? 'mcode.exe' : 'mcode', dirs = [];
  if (win && process.env.LOCALAPPDATA) dirs.push(path.join(process.env.LOCALAPPDATA, 'Programs', 'Mcode', 'bin'));
  dirs.push(...(process.env.PATH || '').split(path.delimiter));
  for (const d of dirs) if (d) { const f = path.join(d, exe); try { if (fs.statSync(f).isFile()) return f; } catch { } }
  return null;
}
function missing() {
  vscode.window.showErrorMessage('Mcode is not installed, or it was not found. Install it, or set the path of mcode.exe.', 'Open settings').then(a => { if (a) vscode.commands.executeCommand('workbench.action.openSettings', 'mcode.path'); });
}

// The compiler runs in the background and answers one JSON line per request.
class Service {
  constructor() { this.id = 0; this.wait = new Map(); this.fails = 0; }
  start() {
    const exe = findMcode(); if (!exe || this.fails > 3) return false;
    const p = this.proc = spawn(exe, ['serve'], { windowsHide: true, stdio: ['pipe', 'pipe', 'ignore'] }); let buf = '';
    const end = () => { if (this.proc !== p) return; this.proc = null; this.fails++; for (const w of this.wait.values()) w(null); this.wait.clear(); };
    p.on('error', end); p.on('exit', end); p.stdin.on('error', () => { });
    p.stdout.setEncoding('utf8');
    p.stdout.on('data', d => {
      buf += d; let i;
      while ((i = buf.indexOf('\n')) >= 0) { const line = buf.slice(0, i); buf = buf.slice(i + 1); try { const r = JSON.parse(line), w = this.wait.get(r.id); if (w) { this.wait.delete(r.id); this.fails = 0; w(r.ok ?? null); } } catch { } }
    });
    return true;
  }
  ask(what, body) {
    if (!this.proc && !this.start()) return Promise.resolve(null);
    const id = ++this.id;
    return new Promise(done => { this.wait.set(id, done); this.proc.stdin.write(JSON.stringify({ id, do: what, ...body }) + '\n'); });
  }
  stop() { const p = this.proc; this.proc = null; if (p) p.kill(); }
}

function activate(context) {
  const service = new Service(), problems = vscode.languages.createDiagnosticCollection('mcode'), infos = new Map(), timers = new Map(), select = { language: 'mcode' };
  context.subscriptions.push(problems, { dispose: () => service.stop() });
  const ours = d => d.languageId === 'mcode';
  // the compiler counts letters, VS Code counts UTF-16 units
  const pos = (doc, line, col) => { line = Math.min(Math.max(line, 1), doc.lineCount) - 1; let i = 0, n = 1; for (const c of doc.lineAt(line).text) { if (n++ >= col) break; i += c.length; } return new vscode.Position(line, i); };
  const col = (doc, p) => [...doc.lineAt(p.line).text.slice(0, p.character)].length + 1;
  const overlay = doc => Object.fromEntries(vscode.workspace.textDocuments.filter(d => d !== doc && ours(d) && d.isDirty && !d.isUntitled).map(d => [d.fileName, d.getText()]));
  const about = doc => ({ path: doc.isUntitled ? path.join(os.tmpdir(), 'untitled.mcode') : doc.fileName, text: doc.getText(), files: overlay(doc) });

  async function check(doc) {
    if (!ours(doc) || doc.isClosed) return;
    const version = doc.version, a = about(doc), r = await service.ask('check', a);
    if (!r || doc.isClosed || doc.version !== version) return;
    infos.set(doc.uri.toString(), { version, list: r.infos });
    problems.set(doc.uri, r.diags.filter(d => !d.file || path.normalize(d.file) === path.normalize(a.path)).map(d => {
      const from = pos(doc, d.line || 1, d.col || 1); const to = d.end > d.col ? pos(doc, d.line, d.end) : (doc.getWordRangeAtPosition(from) || { end: from.translate(0, 1) }).end;
      const x = new vscode.Diagnostic(new vscode.Range(from, to), d.msg + (d.hint ? '\n' + d.hint : ''), d.warn ? vscode.DiagnosticSeverity.Warning : vscode.DiagnosticSeverity.Error); x.source = 'mcode'; return x;
    }));
  }
  const soon = (doc, ms) => { if (!ours(doc)) return; const k = doc.uri.toString(); clearTimeout(timers.get(k)); timers.set(k, setTimeout(() => { timers.delete(k); check(doc); }, ms)); };
  const typing = () => vscode.workspace.getConfiguration('mcode').get('checkWhileTyping');
  const infoAt = async (doc, p) => { let i = infos.get(doc.uri.toString()); if (!i || i.version !== doc.version) { await check(doc); i = infos.get(doc.uri.toString()); } const c = col(doc, p); return i && i.list.find(x => x.l === p.line + 1 && c >= x.c && c <= x.e); };
  const K = vscode.CompletionItemKind, kinds = { function: K.Function, field: K.Field, variable: K.Variable, type: K.Class, module: K.Module, keyword: K.Keyword, variant: K.EnumMember };
  const code = s => new vscode.MarkdownString().appendCodeblock(s, 'mcode');

  context.subscriptions.push(
    vscode.workspace.onDidOpenTextDocument(d => soon(d, 50)), vscode.workspace.onDidSaveTextDocument(d => { for (const x of vscode.workspace.textDocuments) soon(x, 50); }),
    vscode.workspace.onDidChangeTextDocument(e => { if (typing()) soon(e.document, 300); }),
    vscode.workspace.onDidCloseTextDocument(d => { problems.delete(d.uri); infos.delete(d.uri.toString()); }),
    vscode.languages.registerCompletionItemProvider(select, {
      async provideCompletionItems(doc, p) {
        const before = doc.lineAt(p.line).text.slice(0, p.character);
        if (/^\s*#/.test(before) || /\d\.\w*$/.test(before) || (before.replace(/\\./g, '').match(/"/g) || []).length % 2 === 1 && !/\{[^}]*$/.test(before)) return [];
        if (/^\s*use\s+\w*$/.test(before)) return (await service.ask('docs', {}) || []).map(l => { const x = new vscode.CompletionItem(l.name, K.Module); x.documentation = l.doc; return x; });
        return (await service.ask('complete', { ...about(doc), L: p.line + 1, C: col(doc, p) }) || []).map(i => {
          const x = new vscode.CompletionItem(i.name, kinds[i.kind] ?? K.Text); if (i.type) x.detail = i.type; if (i.doc) x.documentation = i.doc;
          if (i.kind === 'function' && !doc.lineAt(p.line).text.slice(p.character).startsWith('(')) { const none = /^[^(]*(\(\)|$)/.test(i.type), dot = /\.[\p{L}\p{N}_]*$/u.test(before); if (!none) { x.insertText = new vscode.SnippetString(i.name.replace(/[$}\\]/g, '\\$&') + '($0)'); x.command = { command: 'editor.action.triggerParameterHints', title: '' }; } else if (!dot) x.insertText = i.name + '()'; }
          x.sortText = (i.kind === 'keyword' ? '2' : i.name.startsWith('_') ? '3' : '1') + i.name; return x;
        });
      }
    }, '.'),
    vscode.languages.registerHoverProvider(select, { async provideHover(doc, p) { const i = await infoAt(doc, p); if (i && i.t) return new vscode.Hover([code(i.t), ...(i.d ? [i.d] : [])], new vscode.Range(pos(doc, i.l, i.c), pos(doc, i.l, i.e))); } }),
    vscode.languages.registerDefinitionProvider(select, { async provideDefinition(doc, p) { const i = await infoAt(doc, p); if (i && i.df && !i.df.startsWith('std:')) return new vscode.Location(vscode.Uri.file(i.df), new vscode.Position(Math.max(0, i.dl - 1), 0)); } }),
    vscode.languages.registerDocumentSymbolProvider(select, { provideDocumentSymbols(doc) {
      const out = [], S = vscode.SymbolKind, stack = [];
      for (let n = 0; n < doc.lineCount; n++) {
        const line = doc.lineAt(n), m = line.text.match(/^(\s*)(?:static\s+|extern\s+)?(func|type|choice|interface|test)\s+(?:"([^"]*)"|([\p{L}_][\p{L}\p{N}_]*))/u); if (!m) continue;
        let end = n; for (let k = n + 1; k < doc.lineCount; k++) { const x = doc.lineAt(k); if (x.isEmptyOrWhitespace) continue; if (x.firstNonWhitespaceCharacterIndex <= m[1].length) break; end = k; }
        const s = new vscode.DocumentSymbol(m[3] || m[4], '', { func: S.Function, type: S.Class, choice: S.Enum, interface: S.Interface, test: S.Event }[m[2]], new vscode.Range(line.range.start, doc.lineAt(end).range.end), line.range);
        while (stack.length && stack[stack.length - 1].depth >= m[1].length) stack.pop(); (stack.length ? stack[stack.length - 1].s.children : out).push(s); stack.push({ depth: m[1].length, s });
      }
      return out;
    } }),
  );
  for (const d of vscode.workspace.textDocuments) soon(d, 50);

  // running: a task in the terminal, so programs can ask questions
  async function go(what) {
    const e = vscode.window.activeTextEditor; if (!e || !ours(e.document)) return;
    const exe = findMcode(); if (!exe) return missing();
    if (e.document.isUntitled || e.document.isDirty) { if (!await e.document.save()) return; }
    await vscode.workspace.saveAll(false);
    const doc = vscode.window.activeTextEditor.document, file = doc.fileName, dir = path.dirname(file);
    const task = new vscode.Task({ type: 'process', what }, vscode.workspace.getWorkspaceFolder(doc.uri) || vscode.TaskScope.Global, what + ' ' + path.basename(file), 'Mcode', new vscode.ProcessExecution(exe, [what, file], { cwd: dir }), []);
    task.presentationOptions = { reveal: vscode.TaskRevealKind.Always, panel: vscode.TaskPanelKind.Dedicated, clear: true, focus: what === 'run', showReuseMessage: false };
    for (const t of vscode.tasks.taskExecutions) if (t.task.source === 'Mcode' && t.task.name === task.name) t.terminate();
    await vscode.tasks.executeTask(task);
  }
  async function create() {
    const exe = findMcode(); if (!exe) return missing();
    const kind = await vscode.window.showQuickPick([['console', 'Text in, text out'], ['gui', 'Windows, buttons, lists'], ['game', 'Pictures, keys and sound'], ['web', 'Database, server and page'], ['api', 'JSON web service'], ['desktop', 'Window drawn with HTML']].map(([label, description]) => ({ label, description })), { placeHolder: 'What do you want to make?' }); if (!kind) return;
    const name = await vscode.window.showInputBox({ prompt: 'Name of the project', value: 'my_app', validateInput: v => /^[\p{L}\p{N}_ -]+$/u.test(v) ? null : 'Letters, digits, - and _ only' }); if (!name) return;
    const at = await vscode.window.showOpenDialog({ canSelectFolders: true, canSelectFiles: false, openLabel: 'Create here' }); if (!at) return;
    const p = spawn(exe, ['new', kind.label, name], { cwd: at[0].fsPath, windowsHide: true }); let err = ''; p.stderr.on('data', d => err += d);
    p.on('close', c => c ? vscode.window.showErrorMessage('Mcode: ' + err) : vscode.commands.executeCommand('vscode.openFolder', vscode.Uri.file(path.join(at[0].fsPath, name))));
  }
  context.subscriptions.push(vscode.commands.registerCommand('mcode.run', () => go('run')), vscode.commands.registerCommand('mcode.test', () => go('test')), vscode.commands.registerCommand('mcode.build', () => go('build')), vscode.commands.registerCommand('mcode.new', create));
}
module.exports = { activate, deactivate() { } };
