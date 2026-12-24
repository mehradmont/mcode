/* JSON, regular expressions, base64, checksums */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <math.h>
#include "mcrt.h"
int mc_fmt_g(char *b, f64 v);

/* ------------------------------------------------------------ JSON */
typedef struct { const char *s, *p, *e; int depth; } J;
static MC_NORET void jbad(J *j, const char *what) { i64 line = 1, col = 1; for (const char *q = j->s; q < j->p; q++) if (*q == '\n') { line++; col = 1; } else col++; mc_fail_kind("json", NULL, "invalid JSON at line %lld, column %lld: %s", line, col, what); }
static void ws(J *j) { while (j->p < j->e && (*j->p == ' ' || *j->p == '\n' || *j->p == '\t' || *j->p == '\r')) j->p++; }
static int hex4(J *j) { if (j->e - j->p < 4) jbad(j, "unfinished \\u code"); int v = 0; for (int i = 0; i < 4; i++) { char c = *j->p++; int d = c >= '0' && c <= '9' ? c - '0' : (c | 32) >= 'a' && (c | 32) <= 'f' ? (c | 32) - 'a' + 10 : -1; if (d < 0) jbad(j, "bad \\u code"); v = v * 16 + d; } return v; }
static int enc(u32 c, char *o) { if (c < 0x80) { o[0] = c; return 1; } if (c < 0x800) { o[0] = 0xc0 | c >> 6; o[1] = 0x80 | (c & 63); return 2; } if (c < 0x10000) { o[0] = 0xe0 | c >> 12; o[1] = 0x80 | (c >> 6 & 63); o[2] = 0x80 | (c & 63); return 3; } o[0] = 0xf0 | c >> 18; o[1] = 0x80 | (c >> 12 & 63); o[2] = 0x80 | (c >> 6 & 63); o[3] = 0x80 | (c & 63); return 4; }
static mc_text jstr(J *j) {
  const char *s = ++j->p; while (j->p < j->e && *j->p != '"' && *j->p != '\\' && (u8)*j->p >= 32) j->p++;
  if (j->p < j->e && *j->p == '"') { mc_text t = mc_wrap(s, j->p - s); j->p++; return t; }
  mc_buf b = {0}; mc_buf_raw(&b, s, j->p - s);
  for (;;) {
    if (j->p >= j->e) jbad(j, "the text is never closed");
    char c = *j->p++;
    if (c == '"') return mc_buf_done(&b);
    if ((u8)c < 32) { j->p--; jbad(j, "a line break inside a text must be written as \\n"); }
    if (c != '\\') { mc_buf_ch(&b, c); continue; }
    if (j->p >= j->e) jbad(j, "unfinished escape");
    c = *j->p++; char o[4];
    switch (c) { case 'n': mc_buf_ch(&b, '\n'); break; case 't': mc_buf_ch(&b, '\t'); break; case 'r': mc_buf_ch(&b, '\r'); break; case 'b': mc_buf_ch(&b, '\b'); break; case 'f': mc_buf_ch(&b, '\f'); break; case '"': case '\\': case '/': mc_buf_ch(&b, c); break;
    case 'u': { u32 u = hex4(j); if (u >= 0xd800 && u < 0xdc00 && j->e - j->p >= 6 && j->p[0] == '\\' && j->p[1] == 'u') { const char *k = j->p; j->p += 2; u32 l = hex4(j); if (l >= 0xdc00 && l < 0xe000) u = 0x10000 + ((u - 0xd800) << 10) + (l - 0xdc00); else j->p = k; } if (u >= 0xd800 && u < 0xe000) u = 0xfffd; mc_buf_raw(&b, o, enc(u, o)); break; }
    default: jbad(j, "unknown escape"); }
  }
}
static mc_any jval(J *j) {
  ws(j); if (j->p >= j->e) jbad(j, "a value is missing"); if (++j->depth > 500) jbad(j, "too deeply nested");
  mc_any r = mc_any_none(); char c = *j->p;
  if (c == '{') { M_text_any *m = M_text_any_new(8); j->p++; ws(j); if (j->p < j->e && *j->p == '}') j->p++; else for (;;) { ws(j); if (j->p >= j->e || *j->p != '"') jbad(j, "expected a name in double quotes"); mc_text k = jstr(j); ws(j); if (j->p >= j->e || *j->p != ':') jbad(j, "expected ':'"); j->p++; mc_any v = jval(j); M_text_any_put(m, k, v); ws(j); if (j->p < j->e && *j->p == ',') { j->p++; continue; } if (j->p < j->e && *j->p == '}') { j->p++; break; } jbad(j, "expected ',' or '}'"); } r = mc_any_map(m); }
  else if (c == '[') { L_any *l = L_any_new(0); j->p++; ws(j); if (j->p < j->e && *j->p == ']') j->p++; else for (;;) { L_any_add(l, jval(j)); ws(j); if (j->p < j->e && *j->p == ',') { j->p++; continue; } if (j->p < j->e && *j->p == ']') { j->p++; break; } jbad(j, "expected ',' or ']'"); } r = mc_any_list(l); }
  else if (c == '"') r = mc_any_text(jstr(j));
  else if (c == '-' || (c >= '0' && c <= '9')) { const char *s = j->p; bool f = false; if (*j->p == '-') j->p++; while (j->p < j->e && ((*j->p >= '0' && *j->p <= '9') || strchr(".eE+-", *j->p))) { if (*j->p < '0' || *j->p > '9') f = true; j->p++; } i64 n = j->p - s; char b[400]; if (n > 390) jbad(j, "the number is too long"); memcpy(b, s, n); b[n] = 0; char *e; if (!f && n < 19) r = mc_any_int(strtoll(b, &e, 10)); else { f64 d = strtod(b, &e); r = mc_any_float(d); if (!f && d > -9.2e18 && d < 9.2e18) r = mc_any_int(strtoll(b, &e, 10)); } if (*e || n == 0 || (n == 1 && c == '-')) { j->p = s; jbad(j, "this is not a number"); } }
  else if (j->e - j->p >= 4 && !memcmp(j->p, "true", 4)) { j->p += 4; r = mc_any_bool(true); }
  else if (j->e - j->p >= 5 && !memcmp(j->p, "false", 5)) { j->p += 5; r = mc_any_bool(false); }
  else if (j->e - j->p >= 4 && !memcmp(j->p, "null", 4)) j->p += 4;
  else jbad(j, "expected a value");
  j->depth--; return r;
}
mc_any js_parse(mc_text t) { J j = {t.p, t.p, t.p + t.n, 0}; if (t.n >= 3 && !memcmp(t.p, "\xef\xbb\xbf", 3)) j.p += 3; mc_any v = jval(&j); ws(&j); if (j.p < j.e) jbad(&j, "there is something after the end"); return v; }
static void jq(mc_buf *b, mc_text t) {
  mc_buf_ch(b, '"'); i64 s = 0;
  for (i64 i = 0; i < t.n; i++) { u8 c = t.p[i]; if (c >= 32 && c != '"' && c != '\\') continue; mc_buf_raw(b, t.p + s, i - s); s = i + 1; char u[8]; switch (c) { case '"': mc_buf_raw(b, "\\\"", 2); break; case '\\': mc_buf_raw(b, "\\\\", 2); break; case '\n': mc_buf_raw(b, "\\n", 2); break; case '\t': mc_buf_raw(b, "\\t", 2); break; case '\r': mc_buf_raw(b, "\\r", 2); break; default: mc_buf_raw(b, u, sprintf(u, "\\u%04x", c)); } }
  mc_buf_raw(b, t.p + s, t.n - s); mc_buf_ch(b, '"');
}
static void nl(mc_buf *b, i64 ind, int d) { mc_buf_ch(b, '\n'); for (i64 i = 0; i < ind * d; i++) mc_buf_ch(b, ' '); }
mc_text b64_encode(mc_bytes *b, bool url);
static void jw(mc_buf *b, mc_any a, i64 ind, int d) {
  if (d > 500) mc_fail_kind("json", NULL, "the data is too deeply nested (does it contain itself?)"); char t[64];
  switch (a.tag) {
  case MC_NONE: mc_buf_raw(b, "null", 4); break; case MC_BOOL: mc_buf_add(b, mc_str_bool(a.i)); break; case MC_INT: mc_buf_raw(b, t, sprintf(t, "%lld", a.i)); break;
  case MC_FLOAT: if (isnan(a.f) || isinf(a.f)) mc_buf_raw(b, "null", 4); else mc_buf_raw(b, t, mc_fmt_g(t, a.f)); break;
  case MC_TEXT: jq(b, a.t); break; case MC_BYTES: jq(b, b64_encode(a.p, false)); break;
  case MC_LIST: { L_any *l = a.p; mc_buf_ch(b, '['); for (i64 i = 0; i < l->len; i++) { if (i) mc_buf_ch(b, ','); if (ind) nl(b, ind, d + 1); jw(b, l->data[i], ind, d + 1); } if (ind && l->len) nl(b, ind, d); mc_buf_ch(b, ']'); break; }
  case MC_MAP: { M_text_any *m = a.p; bool f = true; mc_buf_ch(b, '{'); for (i64 i = 0; i < m->n; i++) if (m->e[i].h) { if (!f) mc_buf_ch(b, ','); f = false; if (ind) nl(b, ind, d + 1); jq(b, m->e[i].k); mc_buf_ch(b, ':'); if (ind) mc_buf_ch(b, ' '); jw(b, m->e[i].v, ind, d + 1); } if (ind && !f) nl(b, ind, d); mc_buf_ch(b, '}'); break; }
  }
}
mc_text js_write(mc_any a, i64 ind) { mc_buf b = {0}; jw(&b, a, ind, 0); return mc_buf_done(&b); }

/* ------------------------------------------------------------ base64 and checksums */
mc_text b64_encode(mc_bytes *b, bool url) {
  const char *a = url ? "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_" : "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"; i64 n = b->len, o = 0; char *r = mc_alloc_atomic(n / 3 * 4 + 8); u8 *p = b->data;
  for (i64 i = 0; i < n; i += 3) { u32 v = p[i] << 16 | (i + 1 < n ? p[i + 1] << 8 : 0) | (i + 2 < n ? p[i + 2] : 0); r[o++] = a[v >> 18]; r[o++] = a[v >> 12 & 63]; if (i + 1 < n) r[o++] = a[v >> 6 & 63]; else if (!url) r[o++] = '='; if (i + 2 < n) r[o++] = a[v & 63]; else if (!url) r[o++] = '='; }
  return MC_T(r, (i32)o, (u32)o);
}
mc_bytes *b64_decode(mc_text t) {
  mc_bytes *b = mc_bytes_new(t.n * 3 / 4 + 3); i64 o = 0; u32 v = 0; int k = 0;
  for (i64 i = 0; i < t.n; i++) { char c = t.p[i]; int d = c >= 'A' && c <= 'Z' ? c - 'A' : c >= 'a' && c <= 'z' ? c - 'a' + 26 : c >= '0' && c <= '9' ? c - '0' + 52 : c == '+' || c == '-' ? 62 : c == '/' || c == '_' ? 63 : c == '=' || c == '\n' || c == '\r' || c == ' ' ? -1 : -2; if (d == -2) mc_fail_kind("value", NULL, "this is not valid base64"); if (d < 0) continue; v = v << 6 | d; if (++k == 4) { b->data[o++] = v >> 16; b->data[o++] = v >> 8; b->data[o++] = v; k = 0; v = 0; } }
  if (k == 1) mc_fail_kind("value", NULL, "this is not valid base64"); if (k == 2) b->data[o++] = v >> 4; if (k == 3) { b->data[o++] = v >> 10; b->data[o++] = v >> 2; } b->len = o; return b;
}
i64 ck_crc32(mc_bytes *b) { static u32 T[256]; if (!T[1]) for (u32 i = 0; i < 256; i++) { u32 c = i; for (int k = 0; k < 8; k++) c = c & 1 ? 0xedb88320u ^ c >> 1 : c >> 1; T[i] = c; } u32 c = ~0u; for (i64 i = 0; i < b->len; i++) c = T[(c ^ b->data[i]) & 255] ^ c >> 8; return ~c; }
i64 ck_adler32(mc_bytes *b) { u32 x = 1, y = 0; for (i64 i = 0; i < b->len; i++) { x = (x + b->data[i]) % 65521; y = (y + x) % 65521; } return y << 16 | x; }
mc_text tx_bytes_sub(mc_text t, i64 a, i64 b) { if (a < 0 || b > t.n || a >= b) return MC_T("", 0, 0); return mc_wrap(t.p + a, b - a); }
i64 tx_char_at_byte(mc_text t, i64 b) { if (b > t.n) b = t.n; return mc_clen(mc_wrap(t.p, b < 0 ? 0 : b)); }

/* ------------------------------------------------------------ regular expressions
   A backtracking matcher over a compiled node list. */
enum { R_CHAR, R_ANY, R_SET, R_START, R_END, R_WORD, R_NWORD, R_SPLIT, R_JMP, R_SAVE, R_MATCH, R_REF, R_LOOK, R_NLOOK, R_LOOKB, R_NLOOKB, R_CNT0, R_CNT, R_EMPTY0, R_EMPTY, R_STOP };
static bool isw(const char *s, const char *e, const char *p);
typedef struct { int op; i32 x, y, z; bool greedy; } Ins;
typedef struct { u32 *r; int n; bool neg; } Set;
typedef struct { Ins *c; int n, cap; Set *sets; int ns; int groups; L_text *names; bool icase, multi, dot; int counters; } Re;
typedef struct { Re *re; const char *s, *p, *e; int depth; } P;
static u32 rd(const char *s, i32 *k) { const u8 *p = (const u8*)s; i32 n = mc_chlen(s); *k = n; return n == 1 ? p[0] : n == 2 ? (p[0] & 31u) << 6 | (p[1] & 63) : n == 3 ? (p[0] & 15u) << 12 | (p[1] & 63u) << 6 | (p[2] & 63) : (p[0] & 7u) << 18 | (p[1] & 63u) << 12 | (p[2] & 63u) << 6 | (p[3] & 63); }
static MC_NORET void rbad(const char *m) { mc_fail_kind("regex", NULL, "invalid pattern: %s", m); }
static int emit(Re *r, int op, i32 x, i32 y) { if (r->n > 20000) rbad("it is too large"); if (r->n >= r->cap) { int c = r->cap ? r->cap * 2 : 32; Ins *q = mc_alloc_atomic(c * sizeof(Ins)); if (r->n) memcpy(q, r->c, r->n * sizeof(Ins)); r->c = q; r->cap = c; } r->c[r->n] = (Ins){op, x, y, 0, true}; return r->n++; }
static void sadd(Set *s, u32 a, u32 b) { u32 *q = mc_alloc_atomic((s->n + 1) * 8); if (s->n) memcpy(q, s->r, s->n * 8); q[s->n * 2] = a; q[s->n * 2 + 1] = b; s->r = q; s->n++; }
static void sclass(Set *s, char c) { switch (c) { case 'd': sadd(s, '0', '9'); sadd(s, 0x660, 0x669); sadd(s, 0x6f0, 0x6f9); break; case 'w': sadd(s, 'a', 'z'); sadd(s, 'A', 'Z'); sadd(s, '0', '9'); sadd(s, '_', '_'); sadd(s, 0xaa, 0xaa); sadd(s, 0xb5, 0xb5); sadd(s, 0xc0, 0xd6); sadd(s, 0xd8, 0xf6); sadd(s, 0xf8, 0x60b); sadd(s, 0x610, 0x61a); sadd(s, 0x620, 0x669); sadd(s, 0x66e, 0x6d3); sadd(s, 0x6d5, 0x1fff); sadd(s, 0x200c, 0x200c); sadd(s, 0x3040, 0xd7ff); sadd(s, 0xf900, 0xfaff); break; case 's': sadd(s, 9, 13); sadd(s, 32, 32); sadd(s, 0xa0, 0xa0); sadd(s, 0x2000, 0x200a); sadd(s, 0x2028, 0x2029); sadd(s, 0x3000, 0x3000); break; } }
static void sneg(Set *d, char c) { Set t = {0}; sclass(&t, c | 32); for (int i = 0; i < t.n; i++) for (int j = i + 1; j < t.n; j++) if (t.r[j * 2] < t.r[i * 2]) { u32 a = t.r[i * 2], b = t.r[i * 2 + 1]; t.r[i * 2] = t.r[j * 2]; t.r[i * 2 + 1] = t.r[j * 2 + 1]; t.r[j * 2] = a; t.r[j * 2 + 1] = b; } u32 at = 0; for (int i = 0; i < t.n; i++) { if (t.r[i * 2] > at) sadd(d, at, t.r[i * 2] - 1); at = t.r[i * 2 + 1] + 1; } sadd(d, at, 0x10ffff); }
static int newset(Re *r, Set s) { Set *q = mc_alloc((r->ns + 1) * sizeof(Set)); if (r->ns) memcpy(q, r->sets, r->ns * sizeof(Set)); q[r->ns] = s; r->sets = q; return r->ns++; }
static u32 esc(P *p, char c) { switch (c) { case 'n': return '\n'; case 't': return '\t'; case 'r': return '\r'; case 'f': return '\f'; case 'v': return '\v'; case '0': return 0; case 'x': case 'u': { int n = c == 'x' ? 2 : 4; u32 v = 0; for (int i = 0; i < n; i++) { if (p->p >= p->e) rbad("unfinished \\x or \\u"); char h = *p->p++; int d = h >= '0' && h <= '9' ? h - '0' : (h | 32) >= 'a' && (h | 32) <= 'f' ? (h | 32) - 'a' + 10 : -1; if (d < 0) rbad("bad \\x or \\u code"); v = v * 16 + d; } return v; } } return (u8)c; }
static void alt(P *p);
static void shift(Re *r, int at, int by) { for (int i = 0; i < by; i++) emit(r, R_JMP, 0, 0); memmove(r->c + at + by, r->c + at, (r->n - by - at) * sizeof(Ins)); for (int i = at + by; i < r->n; i++) { Ins *k = &r->c[i]; if (k->op == R_SPLIT) { if (k->x >= at) k->x += by; if (k->y >= at) k->y += by; } else if (k->op == R_JMP || k->op == R_LOOK || k->op == R_NLOOK || k->op == R_LOOKB || k->op == R_NLOOKB || k->op == R_CNT) { if (k->x >= at) k->x += by; } } }
static void atom(P *p) {
  Re *r = p->re; char c = *p->p;
  if (c == '(') {
    p->p++; if (++p->depth > 100) rbad("too many nested groups"); int g = -1, look = 0;
    if (p->p + 1 < p->e && p->p[0] == '?') { char k = p->p[1]; if (k == ':') p->p += 2; else if (k == '=') { look = R_LOOK; p->p += 2; } else if (k == '!') { look = R_NLOOK; p->p += 2; } else if (k == '<' && p->p + 2 < p->e && (p->p[2] == '=' || p->p[2] == '!')) { look = p->p[2] == '=' ? R_LOOKB : R_NLOOKB; p->p += 3; }
      else if (k == '<' || (k == 'P' && p->p + 2 < p->e && p->p[2] == '<')) { p->p += k == 'P' ? 3 : 2; const char *s = p->p; while (p->p < p->e && *p->p != '>') p->p++; if (p->p >= p->e) rbad("the group name is never closed"); g = r->groups++; while (r->names->len <= g) L_text_add(r->names, MC_T("", 0, 0)); r->names->data[g] = mc_mk(s, p->p - s); p->p++; } else rbad("unknown group type"); }
    else { g = r->groups++; while (r->names->len <= g) L_text_add(r->names, MC_T("", 0, 0)); }
    if (look) { int at = emit(r, look, 0, 0); alt(p); if (look >= R_LOOKB) emit(r, R_STOP, 0, 0); emit(r, R_MATCH, 0, 0); r->c[at].x = r->n; } else { if (g >= 0) emit(r, R_SAVE, g * 2, 0); alt(p); if (g >= 0) emit(r, R_SAVE, g * 2 + 1, 0); }
    if (p->p >= p->e || *p->p != ')') rbad("a ')' is missing"); p->p++; p->depth--; return;
  }
  if (c == '[') {
    p->p++; Set s = {0}; if (p->p < p->e && *p->p == '^') { s.neg = true; p->p++; } bool first = true;
    while (p->p < p->e && (*p->p != ']' || first)) { first = false; i32 k; u32 a; if (*p->p == '\\' && p->p + 1 < p->e) { char q = p->p[1]; p->p += 2; if (strchr("dws", q)) { sclass(&s, q); continue; } if (strchr("DWS", q)) { sneg(&s, q); continue; } a = q == 'b' ? 8 : esc(p, q); } else { a = rd(p->p, &k); p->p += k; }
      u32 b = a; if (p->p + 1 < p->e && *p->p == '-' && p->p[1] != ']') { p->p++; if (*p->p == '\\' && p->p + 1 < p->e) { char q = p->p[1]; p->p += 2; b = esc(p, q); } else { b = rd(p->p, &k); p->p += k; } if (b < a) rbad("a range such as [z-a] is backwards"); } sadd(&s, a, b); }
    if (p->p >= p->e) rbad("a ']' is missing"); p->p++; emit(r, R_SET, newset(r, s), 0); return;
  }
  if (c == '.') { p->p++; emit(r, R_ANY, 0, 0); return; } if (c == '^') { p->p++; emit(r, R_START, 0, 0); return; } if (c == '$') { p->p++; emit(r, R_END, 0, 0); return; }
  if (c == '*' || c == '+' || c == '?') rbad("'*', '+' or '?' has nothing to repeat");
  if (c == '\\') { if (p->p + 1 >= p->e) rbad("it ends with a single \\"); char q = p->p[1]; p->p += 2; if (strchr("dws", q)) { Set s = {0}; sclass(&s, q); emit(r, R_SET, newset(r, s), 0); return; } if (strchr("DWS", q)) { Set s = {0}; sclass(&s, q | 32); s.neg = true; emit(r, R_SET, newset(r, s), 0); return; } if (q == 'b') { emit(r, R_WORD, 0, 0); return; } if (q == 'B') { emit(r, R_NWORD, 0, 0); return; } if (q >= '1' && q <= '9') { emit(r, R_REF, q - '0', 0); return; } emit(r, R_CHAR, esc(p, q), 0); return; }
  i32 k; u32 u = rd(p->p, &k); p->p += k; emit(r, R_CHAR, u, 0);
}
static void rep(P *p) {
  Re *r = p->re; int at = r->n; atom(p);
  while (p->p < p->e) {
    char c = *p->p; i64 lo, hi; if (c == '*') { lo = 0; hi = -1; } else if (c == '+') { lo = 1; hi = -1; } else if (c == '?') { lo = 0; hi = 1; }
    else if (c == '{') { const char *q = p->p + 1; if (q >= p->e || *q < '0' || *q > '9') return; lo = 0; while (q < p->e && *q >= '0' && *q <= '9') { lo = lo * 10 + *q++ - '0'; if (lo > 10000) rbad("a repeat count is too large"); } hi = lo; if (q < p->e && *q == ',') { q++; if (q < p->e && *q != '}') { hi = 0; while (q < p->e && *q >= '0' && *q <= '9') { hi = hi * 10 + *q++ - '0'; if (hi > 10000) rbad("a repeat count is too large"); } } else hi = -1; } if (q >= p->e || *q != '}') return; if (hi >= 0 && hi < lo) rbad("the repeat counts are backwards"); p->p = q; }
    else return;
    p->p++; bool greedy = true; if (p->p < p->e && *p->p == '?') { greedy = false; p->p++; }
    if (lo == 0 && hi == 1) { shift(r, at, 1); r->c[at] = (Ins){R_SPLIT, at + 1, r->n, 0, greedy}; }
    else if (lo == 0 && hi == -1) { int k = r->counters++; shift(r, at, 2); r->c[at] = (Ins){R_SPLIT, at + 1, r->n + 2, 0, greedy}; r->c[at + 1] = (Ins){R_EMPTY0, k, 0}; emit(r, R_EMPTY, k, 0); emit(r, R_JMP, at, 0); }
    else if (lo == 1 && hi == -1) { int k = r->counters++; shift(r, at, 1); r->c[at] = (Ins){R_EMPTY0, k, 0}; emit(r, R_EMPTY, k, 0); int s = emit(r, R_SPLIT, at, 0); r->c[s].y = s + 1; r->c[s].greedy = greedy; }
    else { int k = r->counters++; shift(r, at, 1); r->c[at] = (Ins){R_CNT0, k, 0}; int s = emit(r, R_CNT, at + 1, k); r->c[s].z = newset(r, (Set){0}); u32 *q = mc_alloc_atomic(8); q[0] = (u32)lo; q[1] = (u32)hi; r->sets[r->c[s].z].r = q; r->c[s].greedy = greedy; if (lo == 0) { shift(r, at, 1); r->c[at] = (Ins){R_SPLIT, at + 1, r->n, 0, greedy}; } }
  }
}
static void seq(P *p) { while (p->p < p->e && *p->p != '|' && *p->p != ')') rep(p); }
static void alt(P *p) { Re *r = p->re; int at = r->n; seq(p); if (p->p < p->e && *p->p == '|') { p->p++; shift(r, at, 1); int j = emit(r, R_JMP, 0, 0); r->c[at] = (Ins){R_SPLIT, at + 1, r->n, 0, true}; alt(p); r->c[j].x = r->n; } }
static void *compile(mc_text t, bool icase, bool multi, bool dot) {
  isw("", "", ""); Re *r = MC_NEW(Re); r->names = L_text_new(4); r->icase = icase; r->multi = multi; r->dot = dot; r->groups = 1; L_text_add(r->names, MC_T("", 0, 0)); t = mc_cs(mc_cstr(t)); P p = {r, t.p, t.p, t.p + t.n, 0};
  emit(r, R_SAVE, 0, 0); alt(&p); if (p.p < p.e) rbad("there is a ')' without '('"); emit(r, R_SAVE, 1, 0); emit(r, R_MATCH, 0, 0); return r;
}
/* the most recent patterns stay compiled */
typedef struct { mc_text t; int fl; Re *r; } Ce;
void *re_compile(mc_text t, bool icase, bool multi, bool dot) {
  static Ce *volatile cache[64]; int fl = icase | multi << 1 | dot << 2; Ce *volatile *c = &cache[(mc_hash_text(t) + fl) & 63], *e = *c; if (e && e->fl == fl && mc_text_eq(e->t, t)) return e->r;
  Ce *n = MC_NEW(Ce); n->t = mc_cs(mc_cstr(t)); n->fl = fl; n->r = compile(t, icase, multi, dot); *c = n; return n->r;
}
L_text *re_names(void *x) { return ((Re*)x)->names; }
static u32 fold(u32 c) { return c < 128 ? (c >= 'A' && c <= 'Z' ? c + 32 : c) : (c >= 0xc0 && c <= 0xde && c != 0xd7) || (c >= 0x391 && c <= 0x3a9) || (c >= 0x410 && c <= 0x42f) ? c + 32 : c; }
static bool inset(Re *r, Set *s, u32 c) { bool f = false; for (int i = 0; i < s->n && !f; i++) f = c >= s->r[i * 2] && c <= s->r[i * 2 + 1]; if (!f && r->icase) { u32 l = fold(c), u = c >= 'a' && c <= 'z' ? c - 32 : c; for (int i = 0; i < s->n && !f; i++) f = (l >= s->r[i * 2] && l <= s->r[i * 2 + 1]) || (u >= s->r[i * 2] && u <= s->r[i * 2 + 1]); } return f != s->neg; }
static bool isw(const char *s, const char *e, const char *p);
static bool isw(const char *s, const char *e, const char *p) { static Set w; if (!w.n) { Set t = {0}; sclass(&t, 'w'); w.r = t.r; w.n = t.n; } if (p < s || p >= e) return false; i32 k; u32 c = rd(p, &k); for (int i = 0; i < w.n; i++) if (c >= w.r[i * 2] && c <= w.r[i * 2 + 1]) return true; return false; }
typedef struct { int pc; const char *p; int slot; i64 old; } Bt;
typedef struct { Re *r; const char *s, *e; i64 *sv; Bt *st; i64 n, cap, steps; const char *stop; } M;
static void bpush(M *m, int pc, const char *p, int slot, i64 old) { if (m->n >= m->cap) { m->cap = m->cap ? m->cap * 2 : 256; if (m->cap > 1 << 25) mc_fail_kind("regex", NULL, "this pattern is too complex for this text"); m->st = realloc(m->st, m->cap * sizeof(Bt)); } m->st[m->n++] = (Bt){pc, p, slot, old}; }
static void setv(M *m, int slot, i64 v) { bpush(m, -1, NULL, slot, m->sv[slot]); m->sv[slot] = v; }
static bool rrun(M *m, int pc, const char *p) {
  Re *r = m->r; i64 base = m->n; int G = r->groups * 2, C = G + r->counters;
  for (;;) {
    Ins *i = &r->c[pc]; i32 k; bool ok = true;
    if (++m->steps > 200000000) { free(m->st); m->st = NULL; mc_fail_kind("regex", NULL, "this pattern is too slow for this text"); }
    switch (i->op) {
    case R_CHAR: if (p < m->e) { u32 c = rd(p, &k); ok = c == (u32)i->x || (r->icase && fold(c) == fold(i->x)); if (ok) { p += k; pc++; } } else ok = false; break;
    case R_ANY: if (p < m->e && (r->dot || *p != '\n')) { p += mc_chlen(p); pc++; } else ok = false; break;
    case R_SET: if (p < m->e) { u32 c = rd(p, &k); ok = inset(r, &r->sets[i->x], c); if (ok) { p += k; pc++; } } else ok = false; break;
    case R_START: ok = p == m->s || (r->multi && p[-1] == '\n'); pc++; break; case R_END: ok = p == m->e || (r->multi && *p == '\n'); pc++; break;
    case R_WORD: case R_NWORD: { const char *q = p; if (q > m->s) { q--; while (q > m->s && ((u8)*q & 0xc0) == 0x80) q--; } bool a = p > m->s && isw(m->s, m->e, q), b = isw(m->s, m->e, p); ok = (a != b) == (i->op == R_WORD); pc++; break; }
    case R_SPLIT: if (i->greedy) { bpush(m, i->y, p, 0, 0); pc = i->x; } else { bpush(m, i->x, p, 0, 0); pc = i->y; } break;
    case R_JMP: pc = i->x; break; case R_SAVE: setv(m, i->x, p - m->s); pc++; break;
    case R_MATCH: return true;
    case R_REF: { if (i->x >= r->groups) { ok = false; break; } i64 a = m->sv[i->x * 2], b = m->sv[i->x * 2 + 1]; if (a < 0 || b < 0) { ok = false; break; } i64 n = b - a; ok = m->e - p >= n && memcmp(m->s + a, p, n) == 0; if (ok) p += n; pc++; break; }
    case R_LOOK: case R_NLOOK: { i64 b = m->n; bool f = rrun(m, pc + 1, p); if (i->op == R_NLOOK) { while (m->n > b) { Bt *t = &m->st[--m->n]; if (t->pc < 0) m->sv[t->slot] = t->old; } f = !f; } else if (f) { i64 w = b; for (i64 j = b; j < m->n; j++) if (m->st[j].pc < 0) m->st[w++] = m->st[j]; m->n = w; } ok = f; pc = i->x; break; }
    case R_STOP: ok = p == m->stop; pc++; break;
    case R_LOOKB: case R_NLOOKB: { bool f = false; /* try every start in front of p; the match must end exactly at p */
      for (const char *q = p; !f; q--) { if (q == p || ((u8)*q & 0xc0) != 0x80) { M t = *m; t.st = NULL; t.n = t.cap = 0; t.stop = p; t.sv = mc_alloc_atomic(C * 8); memcpy(t.sv, m->sv, C * 8); f = rrun(&t, pc + 1, q); m->steps = t.steps; free(t.st); } if (q == m->s) break; }
      ok = f == (i->op == R_LOOKB); pc = i->x; break; }
    case R_CNT0: setv(m, G + i->x, 0); pc++; break;
    case R_CNT: { u32 *q = r->sets[i->z].r; i64 lo = q[0], hi = (i32)q[1], n = m->sv[G + i->y] + 1; if (n < lo) { setv(m, G + i->y, n); pc = i->x; } else if (hi >= 0 && n >= hi) pc++; else if (i->greedy) { bpush(m, pc + 1, p, 0, 0); setv(m, G + i->y, n); pc = i->x; } else { /* try to leave first */ bpush(m, -2 - pc, p, G + i->y, n); pc++; } break; }
    case R_EMPTY0: setv(m, G + i->x, p - m->s); pc++; break; case R_EMPTY: ok = m->sv[G + i->x] != p - m->s; if (!ok) { ok = true; pc += r->c[pc + 1].op == R_JMP ? 2 : 2; } else pc++; break;
    }
    if (ok) continue;
    for (;;) { if (m->n <= base) return false; Bt *t = &m->st[--m->n]; if (t->pc == -1) { m->sv[t->slot] = t->old; continue; } if (t->pc < -1) { int q = -2 - t->pc; const char *z = t->p; int sl = t->slot; i64 v = t->old; setv(m, sl, v); pc = r->c[q].x; p = z; break; } pc = t->pc; p = t->p; break; }
  }
}
/* byte offsets of all groups (start, end; -1 when unused), or an empty list */
L_int *re_exec(void *x, mc_text t, i64 from) {
  Re *r = x; L_int *l = L_int_new(0); if (from < 0) from = 0; i64 ns = r->groups * 2 + r->counters; M m = {r, t.p, t.p + t.n}; m.sv = mc_alloc_atomic(ns * 8);
  int op = r->c[1].op; u32 c0 = r->c[1].x; bool quick = op == R_CHAR && c0 < 128 && !r->icase;
  for (const char *p = t.p + from; p <= m.e; p += p < m.e ? mc_chlen(p) : 1) { if (quick) { p = memchr(p, c0, m.e - p); if (!p) break; } for (i64 i = 0; i < ns; i++) m.sv[i] = -1; m.n = 0; if (rrun(&m, 0, p)) { for (int i = 0; i < r->groups * 2; i++) L_int_add(l, m.sv[i]); break; } if (op == R_START && !r->multi) break; }
  free(m.st); return l;
}
