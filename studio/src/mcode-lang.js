// Highlighting and indentation of Mcode for CodeMirror
import { StreamLanguage, LanguageSupport, indentService, indentUnit } from '@codemirror/language';
import { tags as c } from '@lezer/highlight';

const words = s => new Set(s.split(' '));
const control = words('if else for while repeat do match try catch finally return break continue fail use by in then pass elif');
const decl = words('func type choice interface extend extern static let var test is as');
const logic = words('and or not');
const atoms = words('true false none');
const self = words('my me');
const special = words('say ask assert');
const types = words('int float text bool bytes any error ptr func int32 uint32');

function string(stream, st) {
  const s = st.str;
  while (!stream.eol()) {
    if (s.triple ? stream.match(s.q.repeat(3)) : stream.match(s.q)) { st.str = s.up; return 'string'; }
    if (s.q === '"' && stream.peek() === '{' && stream.string[stream.pos + 1] !== '"') {
      if (stream.string[stream.pos + 1] === '{') { stream.next(); stream.next(); continue; }
      const rest = stream.string.slice(stream.pos + 1);
      // css and json inside a text are not code
      if (/^\s*$|^\s*[\w-]+\s*:\s|^\s/.test(rest)) { stream.next(); continue; }
      if (stream.pos > stream.start) return 'string';
      stream.next(); st.code.push({ str: s, depth: 0 }); st.str = null; return 'brace';
    }
    if (stream.next() === '\\') stream.next();
  }
  if (!s.triple) st.str = s.up;
  return 'string';
}
const parser = {
  name: 'mcode',
  startState: () => ({ str: null, code: [], after: '' }),
  copyState: s => ({ str: s.str, code: s.code.map(x => ({ ...x })), after: s.after }),
  token(stream, st) {
    if (st.str) return string(stream, st);
    if (stream.sol() && st.code.length && !st.code[st.code.length - 1].str.triple) st.code = [];
    if (stream.eatSpace()) return null;
    const ch = stream.peek(), after = st.after;
    st.after = '';
    if (ch === '#') { const doc = stream.match('##', false); stream.skipToEnd(); return doc ? 'docComment' : 'comment'; }
    if (ch === '"' || ch === "'") {
      const triple = !!stream.match(ch.repeat(3)); if (!triple) stream.next();
      st.str = { q: ch, triple, up: null }; return string(stream, st);
    }
    const inner = st.code[st.code.length - 1];
    if (inner) {
      if (ch === '{') { inner.depth++; stream.next(); return 'bracket'; }
      if (ch === '}') { stream.next(); if (inner.depth-- === 0) { st.code.pop(); st.str = inner.str; return 'brace'; } return 'bracket'; }
      if (ch === ':' && inner.depth === 0) { stream.next(); stream.eatWhile(/[^}]/); return 'meta'; }
    }
    if (stream.match(/^0x[\da-f_]+|^0b[01_]+|^\d[\d_]*(\.\d[\d_]*)?(e[+-]?\d+)?/i)) return 'number';
    const w = stream.match(/^[\p{L}_][\p{L}\p{N}_]*/u);
    if (w) {
      const x = w[0];
      if (after === '.') return stream.peek() === '(' ? 'method' : 'property';
      if (after === 'func') return 'def';
      if (after === 'type') return 'typeName';
      if (after === 'use') return 'module';
      if (x === 'func' && stream.match(/^\s*\(/, false)) return 'typeName';
      if (decl.has(x)) { st.after = x === 'func' ? 'func' : ['type', 'choice', 'interface'].includes(x) ? 'type' : ''; return 'definitionKeyword'; }
      if (control.has(x)) { st.after = x === 'use' ? 'use' : ''; return 'controlKeyword'; }
      if (logic.has(x)) return 'operatorKeyword'; if (atoms.has(x)) return 'atom'; if (self.has(x)) return 'self';
      if (special.has(x)) return 'special'; if (types.has(x)) return 'typeName';
      if (/^\p{Lu}/u.test(x)) return 'typeName';
      if (stream.peek() === '(') return 'call';
      return 'variableName';
    }
    stream.next();
    if (ch === '.') { if (stream.eat('.')) { stream.eat('<'); return 'operator'; } st.after = '.'; return 'punctuation'; }
    if (ch === '?' && stream.eat('.')) { st.after = '.'; return 'operator'; }
    if ('()[]{}'.includes(ch)) return 'bracket';
    if (',:'.includes(ch)) return 'punctuation';
    stream.eatWhile(/[+\-*/=<>!|&^%~]/); return 'operator';
  },
  languageData: { commentTokens: { line: '#' }, indentOnInput: /^\s*(else|catch|finally)$/, closeBrackets: { brackets: ['(', '[', '{', '"', "'"] } },
  tokenTable: {
    docComment: c.docComment, brace: c.special(c.brace), method: c.function(c.propertyName), property: c.propertyName, def: c.definition(c.function(c.variableName)),
    module: c.namespace, self: c.self, special: c.standard(c.keyword), call: c.function(c.variableName), atom: c.atom, meta: c.meta, controlKeyword: c.controlKeyword, definitionKeyword: c.definitionKeyword, operatorKeyword: c.operatorKeyword,
  },
};
export const mcodeLanguage = StreamLanguage.define(parser);

const opens = l => {
  l = l.replace(/#.*$/, '').trimEnd();
  if (/\bdo(\s+[\w, ]+)?$|->$|=$|\bmatch\b[^=]*$/.test(l)) return true;
  if (!/^\s*(static\s+)?(if|else|for|while|repeat|func|type|choice|interface|extend|test|try|catch|finally)\b/.test(l)) return false;
  if (/^\s*(static\s+)?func\b/.test(l)) return !/\)\s*(->[^=]*)?=\s*\S/.test(l);
  if (/^\s*type\b/.test(l)) return !/[=)]\s*$|=\s*\S/.test(l);
  if (/^\s*choice\b/.test(l)) return !/=/.test(l);
  return true;
};
const indent = indentService.of((cx, pos) => {
  const line = cx.state.doc.lineAt(pos);
  let n = line.number - 1;
  if (cx.simulatedBreak != null && cx.simulatedBreak > line.from && cx.simulatedBreak <= line.to) n = line.number;
  while (n > 0 && !cx.state.doc.line(n).text.trim()) n--;
  if (n < 1) return 0;
  let prev = cx.state.doc.line(n).text;
  if (n === line.number && cx.simulatedBreak != null) prev = prev.slice(0, cx.simulatedBreak - line.from);
  let i = prev.match(/^\s*/)[0].length;
  if (opens(prev)) i += 4;
  else if (/^\s*(return|break|continue|fail)\b/.test(prev) && (prev.match(/\(/g) || []).length === (prev.match(/\)/g) || []).length) i -= 4;
  const text = n === line.number ? '' : line.text;
  if (/^\s*(else|catch|finally)\b/.test(text) && !opens(prev)) {
    // stand below the statement it belongs to
    const heads = /^\s*else/.test(text) ? /^\s*(if|else if)\b/ : /^\s*(try|catch)\b/;
    for (let m = n; m > 0; m--) { const l = cx.state.doc.line(m).text, k = l.match(/^\s*/)[0].length; if (l.trim() && k < prev.match(/^\s*/)[0].length + 1 && heads.test(l)) return k; }
  }
  return Math.max(0, i);
});
export const mcode = () => new LanguageSupport(mcodeLanguage, [indent, indentUnit.of('    ')]);
