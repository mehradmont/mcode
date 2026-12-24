/* small helpers used by several libraries */
#include <math.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "mcrt.h"
f64 ma_inf(void) { return INFINITY; }
f64 ma_sqrt(f64 x) { if (x < 0) mc_fail_kind("math", NULL, "a negative number has no square root"); return sqrt(x); }

/* xoshiro256** */
static u64 S[4]; static bool seeded;
mc_bytes *cr_random(i64 n);
static u64 rl(u64 x, int k) { return x << k | x >> (64 - k); }
void rnd_seed(i64 n) { u64 z = (u64)n; for (int i = 0; i < 4; i++) { z += 0x9e3779b97f4a7c15ull; u64 y = z; y = (y ^ y >> 30) * 0xbf58476d1ce4e5b9ull; y = (y ^ y >> 27) * 0x94d049bb133111ebull; S[i] = y ^ y >> 31; } seeded = true; }
i64 rnd_next(void) { if (!seeded) { memcpy(S, cr_random(32)->data, 32); seeded = true; } u64 r = rl(S[1] * 5, 7) * 9, t = S[1] << 17; S[2] ^= S[0]; S[3] ^= S[1]; S[1] ^= S[2]; S[0] ^= S[3]; S[2] ^= t; S[3] = rl(S[3], 45); return (i64)r; }
f64 rnd_float(void) { return ((u64)rnd_next() >> 11) * 0x1.0p-53; }
i64 rnd_range(i64 a, i64 b) { if (b < a) { i64 t = a; a = b; b = t; } u64 n = (u64)b - (u64)a + 1; if (n == 0) return rnd_next(); u64 lim = -n % n, r; do r = (u64)rnd_next(); while (r < lim); return (i64)((u64)a + r % n); }
f64 rnd_normal(f64 m, f64 s) { f64 u, v, q; do { u = rnd_float() * 2 - 1; v = rnd_float() * 2 - 1; q = u * u + v * v; } while (q >= 1 || q == 0); return m + s * u * sqrt(-2 * log(q) / q); }

mc_text url_encode(mc_text t) { mc_buf b = {0}; for (i64 i = 0; i < t.n; i++) { u8 c = t.p[i]; if ((c >= '0' && c <= '9') || ((c | 32) >= 'a' && (c | 32) <= 'z') || c == '-' || c == '_' || c == '.' || c == '~') mc_buf_ch(&b, c); else { char h[4]; sprintf(h, "%%%02X", c); mc_buf_raw(&b, h, 3); } } return mc_buf_done(&b); }
static int hx(char c) { return c >= '0' && c <= '9' ? c - '0' : (c | 32) >= 'a' && (c | 32) <= 'f' ? (c | 32) - 'a' + 10 : -1; }
mc_text url_decode(mc_text t, bool plus) { char *o = mc_alloc_atomic(t.n + 1); i64 n = 0; for (i64 i = 0; i < t.n; i++) { char c = t.p[i]; if (c == '%' && i + 2 < t.n + 0 && hx(t.p[i + 1]) >= 0 && hx(t.p[i + 2]) >= 0) { o[n++] = hx(t.p[i + 1]) * 16 + hx(t.p[i + 2]); i += 2; } else o[n++] = c == '+' && plus ? ' ' : c; } return mc_mk(o, n); }
/* escapes text for HTML and XML */
mc_text html_escape(mc_text t) { i64 i = 0; while (i < t.n && !strchr("&<>\"'", t.p[i])) i++; if (i == t.n) return t; mc_buf b = {0}; mc_buf_raw(&b, t.p, i); for (; i < t.n; i++) switch (t.p[i]) { case '&': mc_buf_raw(&b, "&amp;", 5); break; case '<': mc_buf_raw(&b, "&lt;", 4); break; case '>': mc_buf_raw(&b, "&gt;", 4); break; case '"': mc_buf_raw(&b, "&quot;", 6); break; case '\'': mc_buf_raw(&b, "&#39;", 5); break; default: mc_buf_ch(&b, t.p[i]); } return mc_buf_done(&b); }
/* a fast text builder for libraries */
void *sb_new(void) { return MC_NEW(mc_buf); }
void sb_add(void *b, mc_text t) { mc_buf_add(b, t); }
i64 sb_len(void *b) { return ((mc_buf*)b)->n; }
mc_text sb_text(void *b) { mc_buf *x = b; return x->n ? mc_mk(x->p, x->n) : MC_LIT(""); }
i64 by_find(mc_bytes *b, mc_text t, i64 from) { if (from < 0) from = 0; for (i64 i = from; i + t.n <= b->len; i++) { u8 *q = memchr(b->data + i, t.p[0], b->len - t.n - i + 1); if (!q) return -1; i = q - b->data; if (memcmp(q, t.p, t.n) == 0) return i; } return -1; }
/* numbers inside bytes, lowest byte first */
static void span(mc_bytes *b, i64 at, i64 n) { if (at < 0 || n < 0 || at + n > b->len) mc_fail_kind("index", NULL, "%lld bytes at position %lld do not fit into %lld bytes", n, at, b->len); }
i64 by_get(mc_bytes *b, i64 at, i64 size) { span(b, at, size); u64 v = 0; memcpy(&v, b->data + at, size); return (i64)v; }
void by_put(mc_bytes *b, i64 at, i64 v, i64 size) { span(b, at, size); memcpy(b->data + at, &v, size); }
void by_copy(mc_bytes *d, i64 at, mc_bytes *s, i64 from, i64 n) { span(d, at, n); span(s, from, n); memmove(d->data + at, s->data + from, n); }
void by_fill(mc_bytes *b, i64 at, i64 n, i64 v) { span(b, at, n); memset(b->data + at, (int)v, n); }
i64 by_sum16(mc_bytes *b, i64 at, i64 n, i64 start) { span(b, at, n); u64 s = (u64)start; for (i64 i = 0; i + 1 < n; i += 2) s += (u32)b->data[at + i] << 8 | b->data[at + i + 1]; if (n & 1) s += (u32)b->data[at + n - 1] << 8; while (s >> 16) s = (s & 0xffff) + (s >> 16); return (i64)s; }
