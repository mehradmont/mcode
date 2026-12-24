/* Mcode runtime - shared by generated programs and the native libraries. */
#ifndef MCRT_H
#define MCRT_H
typedef unsigned char u8;
typedef int i32;
typedef unsigned short u16;
typedef unsigned int u32;
typedef long long i64;
typedef unsigned long long u64;
typedef double f64;
typedef u8 mc_unit;
#ifndef __cplusplus
#define bool _Bool
#define true 1
#define false 0
#endif
#ifndef NULL
#define NULL ((void*)0)
#endif
#define MC_LIKELY(x) __builtin_expect(!!(x),1)
#define MC_UNLIKELY(x) __builtin_expect(!!(x),0)
#define MC_COLD __attribute__((noinline,cold))
#define MC_INL static inline __attribute__((unused))
#define MC_NORET __attribute__((noreturn,cold))

void *memcpy(void*, const void*, __SIZE_TYPE__);
void *memmove(void*, const void*, __SIZE_TYPE__);
void *memset(void*, int, __SIZE_TYPE__);
int memcmp(const void*, const void*, __SIZE_TYPE__);
double floor(double); double fmod(double,double); double pow(double,double);

/* text: UTF-8 bytes, byte length, number of characters.
   The top bit of c marks a growable buffer (see mc_concat). */
typedef struct { const char *p; i32 n; u32 c; } mc_text;
#define MC_GROW 0x80000000u
#define MC_T(s,n,c) ((mc_text){(s),(n),(c)})
#define MC_LIT(s) ((mc_text){(s),(i32)sizeof(s)-1,(u32)sizeof(s)-1})
typedef struct { u8 *data; i64 len, cap; } mc_bytes;
struct L_int;
typedef struct { void *fn; void *env; } mc_fn;
typedef struct { void *self; const void *const *vt; } mc_iface;
typedef struct mc_error { mc_text message, kind, place; } mc_error;

enum { MC_NONE, MC_BOOL, MC_INT, MC_FLOAT, MC_TEXT, MC_BYTES, MC_LIST, MC_MAP };
/* mark: this text is finished HTML (made by the library html, never by data from outside) */
typedef struct { i32 tag; u32 mark; union { i64 i; f64 f; bool b; mc_text t; void *p; }; } mc_any;

/* memory */
void *mc_alloc(i64 n);
void *mc_alloc_atomic(i64 n);
#define MC_NEW(T) ((T*)mc_alloc(sizeof(T)))
#define mc_keep(p) __asm__ volatile("" : : "r"(p) : "memory")

/* errors */
typedef struct mc_try { void *jb[5]; struct mc_try *prev; mc_error *err, *pend; } mc_try;
void mc_try_push(mc_try *t);
void mc_try_pop(mc_try *t);
MC_NORET void mc_raise(mc_error *e);
/* the line of the user's program that called a library */
extern const char *mc_here;
MC_NORET void mc_fail(const char *loc, const char *fmt, ...);
MC_NORET void mc_fail_kind(const char *kind, const char *loc, const char *fmt, ...);
MC_NORET void mc_fail_text(mc_text msg, const char *loc);
MC_NORET void mc_fail_index(i64 i, i64 len, const char *loc);
MC_NORET void mc_fail_key(mc_text k, const char *loc);
MC_NORET void mc_fail_none(const char *loc);
MC_NORET void mc_fail_div(const char *loc);
mc_error *mc_error_new(mc_text msg, mc_text kind);
void mc_assert(bool ok, const char *cond, mc_text extra, const char *loc);

/* program */
void mc_start(int argc, char **argv);
void mc_finish(void);
int mc_run_tests(int n, void (**fns)(void), const char **names);
void mc_say(const mc_text *parts, i64 n);
void mc_write(mc_text t);
void mc_flush(void);
void mc_exit(i64 code);

/* text */
mc_text mc_mk(const char *p, i64 n);        /* copies, repairs bad UTF-8 */
mc_text mc_mk_ascii(const char *p, i64 n);  /* copies, known ASCII */
mc_text mc_wrap(const char *p, i64 n);      /* no copy, valid UTF-8 */
mc_text mc_cs(const char *z);
char *mc_cstr(mc_text t);
mc_text mc_concat(const mc_text *parts, i64 n);
mc_text mc_concat2(mc_text a, mc_text b);
mc_text mc_text_at(mc_text t, i64 i, const char *loc);
mc_text mc_text_sub(mc_text t, i64 a, i64 b);
mc_text mc_quote(mc_text t);
int mc_text_cmp(mc_text a, mc_text b);
u64 mc_hash_text(mc_text t);
i64 mc_byte_of(mc_text t, i64 ch);
MC_INL i64 mc_clen(mc_text t) { return t.c & ~MC_GROW; }
MC_INL bool mc_text_eq(mc_text a, mc_text b) { return a.n == b.n && (a.p == b.p || memcmp(a.p, b.p, a.n) == 0); }
/* length of the character that starts at p */
MC_INL i32 mc_chlen(const char *p) { u8 c = (u8)*p; return c < 0x80 ? 1 : c < 0xe0 ? 2 : c < 0xf0 ? 3 : 4; }
mc_text mc_str_int(i64 v);
mc_text mc_str_float(f64 v);
mc_text mc_str_bytes(mc_bytes *b);
mc_text mc_str_any(mc_any a);
mc_text mc_repr_any(mc_any a);
mc_text mc_str_error(mc_error *e);
mc_text mc_str_ptr(void *p);
mc_text mc_fmt_int(i64 v, u32 fill, int align, int width, int comma, int prec, int verb);
mc_text mc_fmt_float(f64 v, u32 fill, int align, int width, int comma, int prec, int verb);
mc_text mc_fmt_text(mc_text v, u32 fill, int align, int width, int comma, int prec, int verb);
i64 mc_t2i(mc_text t, const char *loc);
f64 mc_t2f(mc_text t, const char *loc);
bool mc_t2b(mc_text t, const char *loc);
i64 mc_f2i(f64 v, const char *loc);
bool mc_bytes_eq(mc_bytes *a, mc_bytes *b);
mc_bytes *mc_bytes_new(i64 n);
mc_bytes *mc_text2bytes(mc_text t);
mc_text mc_bytes2text(mc_bytes *b);
mc_bytes *mc_list2bytes(struct L_int *l);
extern int mc_depth;
MC_INL mc_text mc_str_bool(bool b) { return b ? MC_LIT("true") : MC_LIT("false"); }

/* text builder */
typedef struct { char *p; i64 n, cap, chars; } mc_buf;
void mc_buf_add(mc_buf *b, mc_text t);
void mc_buf_raw(mc_buf *b, const char *p, i64 n);
void mc_buf_ch(mc_buf *b, char c);
mc_text mc_buf_done(mc_buf *b);

/* numbers */
MC_INL u64 mc_mix(u64 x) { x ^= x >> 32; x *= 0xd6e8feb86659fd93ull; x ^= x >> 32; x *= 0xd6e8feb86659fd93ull; x ^= x >> 32; return x; }
MC_INL u64 mc_hash_int(i64 v) { return mc_mix((u64)v + 0x9e3779b97f4a7c15ull); }
MC_INL u64 mc_hash_float(f64 v) { union { f64 f; u64 u; } x; x.f = v == 0 ? 0 : v; return mc_mix(x.u + 0x51ull); }
MC_INL i64 mc_idiv(i64 a, i64 b, const char *loc) {
  if (MC_UNLIKELY(b == 0)) mc_fail_div(loc);
  if (MC_UNLIKELY(b == -1)) return (i64)(0 - (u64)a);
  i64 q = a / b; return q - ((a % b != 0) & ((a ^ b) < 0));
}
MC_INL i64 mc_imod(i64 a, i64 b, const char *loc) {
  if (MC_UNLIKELY(b == 0)) mc_fail_div(loc);
  if (MC_UNLIKELY(b == -1)) return 0;
  i64 r = a % b; return r + (((r != 0) & ((r ^ b) < 0)) ? b : 0);
}
MC_INL f64 mc_fdiv(f64 a, f64 b, const char *loc) { if (MC_UNLIKELY(b == 0)) mc_fail_div(loc); return a / b; }
MC_INL f64 mc_fmodp(f64 a, f64 b, const char *loc) { if (MC_UNLIKELY(b == 0)) mc_fail_div(loc); f64 r = fmod(a, b); return r != 0 && (r < 0) != (b < 0) ? r + b : r; }
i64 mc_ipow(i64 a, i64 b, const char *loc);
MC_INL i64 mc_shl(i64 a, i64 b) { return b < 0 || b > 63 ? 0 : (i64)((u64)a << b); }
MC_INL i64 mc_shr(i64 a, i64 b) { return b < 0 ? 0 : b > 63 ? (a < 0 ? -1 : 0) : a >> b; }
MC_INL i64 mc_at(i64 i, i64 len, const char *loc) {
  if (MC_LIKELY((u64)i < (u64)len)) return i;
  if (i < 0 && i + len >= 0) return i + len;
  mc_fail_index(i, len, loc);
}

/* lists */
#define MC_LIST_DECL(N,T) typedef struct N { T *data; i64 len, cap; } N;
#define MC_LIST_IMPL(N,T,ALLOC) \
MC_INL N *N##_new(i64 cap) { N *l = MC_NEW(N); if (cap > 0) { l->data = (T*)ALLOC(cap * sizeof(T)); l->cap = cap; } return l; } \
static MC_COLD void N##_grow(N *l, i64 need) { i64 c = l->cap < 4 ? 4 : l->cap * 2; if (c < need) c = need; \
  T *d = (T*)ALLOC(c * sizeof(T)); if (l->len) memcpy(d, l->data, l->len * sizeof(T)); l->data = d; l->cap = c; } \
MC_INL mc_unit N##_add(N *l, T v) { if (MC_UNLIKELY(l->len >= l->cap)) N##_grow(l, l->len + 1); l->data[l->len++] = v; return 0; } \
MC_INL T N##_get(N *l, i64 i, const char *loc) { return l->data[mc_at(i, l->len, loc)]; } \
MC_INL T *N##_ref(N *l, i64 i, const char *loc) { return &l->data[mc_at(i, l->len, loc)]; } \
MC_INL i64 N##_len(N *l) { return l->len; } \
MC_INL T N##_peek(N *l, i64 i) { return l->data[i]; } \
MC_INL mc_unit N##_poke(N *l, i64 i, T v) { l->data[i] = v; return 0; } \
MC_INL T N##_pop(N *l, const char *loc) { if (l->len == 0) mc_fail(loc, "cannot take an item from an empty list"); T v = l->data[--l->len]; memset(&l->data[l->len], 0, sizeof(T)); return v; } \
MC_INL T N##_take(N *l, i64 i, const char *loc) { i = mc_at(i, l->len, loc); T v = l->data[i]; \
  memmove(l->data + i, l->data + i + 1, (l->len - i - 1) * sizeof(T)); l->len--; memset(&l->data[l->len], 0, sizeof(T)); return v; } \
MC_INL mc_unit N##_insert(N *l, i64 i, T v, const char *loc) { if (i < 0) i += l->len; if (i < 0 || i > l->len) mc_fail_index(i, l->len, loc); \
  if (l->len >= l->cap) N##_grow(l, l->len + 1); memmove(l->data + i + 1, l->data + i, (l->len - i) * sizeof(T)); l->data[i] = v; l->len++; return 0; } \
MC_INL N *N##_slice(N *l, i64 a, i64 b) { if (a < 0) { a += l->len; if (a < 0) a = 0; } if (b < 0) b += l->len; if (b > l->len) b = l->len; if (a > b) a = b; \
  if (b <= 0) { a = b = 0; } N *r = N##_new(b - a); if (b > a) memcpy(r->data, l->data + a, (b - a) * sizeof(T)); r->len = b - a; return r; } \
MC_INL mc_unit N##_extend(N *l, N *o) { i64 n = o->len; if (!n) return 0; if (l->len + n > l->cap) N##_grow(l, l->len + n); memmove(l->data + l->len, o->data, n * sizeof(T)); l->len += n; return 0; } \
MC_INL mc_unit N##_reserve(N *l, i64 n) { if (n > l->cap) N##_grow(l, n); return 0; } \
MC_INL mc_unit N##_resize(N *l, i64 n, T v) { if (n < 0) n = 0; if (n > l->cap) N##_grow(l, n); for (i64 i = l->len; i < n; i++) l->data[i] = v; l->len = n; return 0; } \
MC_INL mc_unit N##_clear(N *l) { l->data = NULL; l->len = l->cap = 0; return 0; } \
MC_INL mc_unit N##_swap(N *l, i64 a, i64 b, const char *loc) { T *x = N##_ref(l, a, loc); T *y = N##_ref(l, b, loc); T t = *x; *x = *y; *y = t; return 0; }

/* insertion ordered hash maps; sets use mc_unit values */
#define MC_MAP_DECL(N,K,V) typedef struct { u64 h; K k; V v; } N##_E; typedef struct N { N##_E *e; i32 *ix; i64 len, n, cap, nix; } N;
#define MC_MAP_IMPL(N,K,V,ALLOC,HASH,EQ) \
MC_INL N *N##_new(i64 cap) { N *m = MC_NEW(N); if (cap > 0) { m->cap = cap < 8 ? 8 : cap; m->e = (N##_E*)ALLOC(m->cap * sizeof(N##_E)); } return m; } \
static void N##_index(N *m) { i64 s = 16; while (s < m->cap * 2) s *= 2; m->ix = (i32*)mc_alloc_atomic(s * sizeof(i32)); m->nix = s; \
  memset(m->ix, 0xff, s * sizeof(i32)); for (i64 i = 0; i < m->n; i++) if (m->e[i].h) { u64 j = m->e[i].h & (s - 1); while (m->ix[j] >= 0) j = (j + 1) & (s - 1); m->ix[j] = (i32)i; } } \
static MC_COLD void N##_grow(N *m) { i64 c = m->len * 2 < 8 ? 8 : m->len * 2; N##_E *e = (N##_E*)ALLOC(c * sizeof(N##_E)); i64 n = 0; \
  for (i64 i = 0; i < m->n; i++) if (m->e[i].h) e[n++] = m->e[i]; m->e = e; m->n = n; m->cap = c; m->ix = NULL; m->nix = 0; if (c > 8) N##_index(m); } \
MC_INL i64 N##_find(N *m, K k) { if (m->len == 0) return -1; u64 h = HASH(k) | 1; \
  if (!m->ix) { for (i64 i = 0; i < m->n; i++) if (m->e[i].h == h && EQ(m->e[i].k, k)) return i; return -1; } \
  u64 s = m->nix - 1, j = h & s; for (;;) { i32 i = m->ix[j]; if (i == -1) return -1; if (i >= 0 && m->e[i].h == h && EQ(m->e[i].k, k)) return i; j = (j + 1) & s; } } \
MC_INL V *N##_slot(N *m, K k) { i64 i = N##_find(m, k); if (i >= 0) return &m->e[i].v; if (m->n >= m->cap) N##_grow(m); \
  i = m->n++; m->len++; u64 h = HASH(k) | 1; m->e[i].h = h; m->e[i].k = k; \
  if (m->ix) { u64 s = m->nix - 1, j = h & s; while (m->ix[j] >= 0) j = (j + 1) & s; m->ix[j] = (i32)i; } return &m->e[i].v; } \
MC_INL mc_unit N##_put(N *m, K k, V v) { V *p = N##_slot(m, k); *p = v; return 0; } \
MC_INL bool N##_has(N *m, K k) { return N##_find(m, k) >= 0; } \
MC_INL V N##_val(N *m, i64 i) { return m->e[i].v; } \
MC_INL K N##_key(N *m, i64 i) { return m->e[i].k; } \
MC_INL bool N##_live(N *m, i64 i) { return m->e[i].h != 0; } \
MC_INL i64 N##_used(N *m) { return m->n; } \
MC_INL i64 N##_len(N *m) { return m->len; } \
MC_INL bool N##_del(N *m, K k) { i64 i = N##_find(m, k); if (i < 0) return false; \
  if (m->ix) { u64 s = m->nix - 1, j = m->e[i].h & s; while (m->ix[j] != i) j = (j + 1) & s; m->ix[j] = -2; } \
  memset(&m->e[i], 0, sizeof(N##_E)); m->len--; if (m->len == 0) { m->n = 0; if (m->ix) memset(m->ix, 0xff, m->nix * sizeof(i32)); } return true; } \
MC_INL mc_unit N##_clear(N *m) { memset(m, 0, sizeof(N)); return 0; } \
MC_INL N *N##_copy(N *m) { N *r = N##_new(m->len); for (i64 i = 0; i < m->n; i++) if (m->e[i].h) *N##_slot(r, m->e[i].k) = m->e[i].v; return r; }

MC_LIST_DECL(L_int,i64) MC_LIST_DECL(L_float,f64) MC_LIST_DECL(L_bool,bool) MC_LIST_DECL(L_text,mc_text) MC_LIST_DECL(L_any,mc_any) MC_LIST_DECL(L_bytes,mc_bytes*)
MC_MAP_DECL(M_text_any,mc_text,mc_any) MC_MAP_DECL(M_text_text,mc_text,mc_text)
MC_LIST_IMPL(L_int,i64,mc_alloc_atomic) MC_LIST_IMPL(L_float,f64,mc_alloc_atomic) MC_LIST_IMPL(L_bool,bool,mc_alloc_atomic)
MC_LIST_IMPL(L_text,mc_text,mc_alloc) MC_LIST_IMPL(L_any,mc_any,mc_alloc) MC_LIST_IMPL(L_bytes,mc_bytes*,mc_alloc)
MC_MAP_IMPL(M_text_any,mc_text,mc_any,mc_alloc,mc_hash_text,mc_text_eq) MC_MAP_IMPL(M_text_text,mc_text,mc_text,mc_alloc,mc_hash_text,mc_text_eq)
L_text *mc_split(mc_text t, mc_text s, i64 max);
typedef struct { bool has; i64 v; } O_int;
typedef struct { bool has; f64 v; } O_float;
typedef struct { bool has; bool v; } O_bool;
typedef struct { bool has; mc_text v; } O_text;
typedef struct { bool has; mc_any v; } O_any;

/* any */
MC_INL mc_any mc_any_none(void) { mc_any a; a.tag = MC_NONE; a.t = (mc_text){0,0,0}; return a; }
MC_INL mc_any mc_any_int(i64 v) { mc_any a; a.tag = MC_INT; a.i = v; return a; }
MC_INL mc_any mc_any_float(f64 v) { mc_any a; a.tag = MC_FLOAT; a.f = v; return a; }
MC_INL mc_any mc_any_bool(bool v) { mc_any a; a.tag = MC_BOOL; a.i = v; return a; }
MC_INL mc_any mc_any_text(mc_text v) { mc_any a; a.tag = MC_TEXT; a.mark = 0; a.t = v; return a; }
MC_INL mc_any mc_any_html(mc_text v) { mc_any a; a.tag = MC_TEXT; a.mark = 1; a.t = v; return a; }
MC_INL bool mc_any_is_html(mc_any a) { return a.tag == MC_TEXT && a.mark == 1; }
MC_INL mc_any mc_any_bytes(mc_bytes *v) { mc_any a; a.tag = MC_BYTES; a.p = v; return a; }
MC_INL mc_any mc_any_list(L_any *v) { mc_any a; a.tag = MC_LIST; a.p = v; return a; }
MC_INL mc_any mc_any_map(M_text_any *v) { mc_any a; a.tag = MC_MAP; a.p = v; return a; }
mc_any mc_any_at(mc_any a, mc_any k, const char *loc);
void mc_any_put(mc_any a, mc_any k, mc_any v, const char *loc);
bool mc_any_eq(mc_any a, mc_any b);
int mc_any_cmp(mc_any a, mc_any b, const char *loc);
bool mc_any_truthy(mc_any a);
mc_any mc_any_op(int op, mc_any a, mc_any b, const char *loc);
const char *mc_any_type(mc_any a);
MC_NORET void mc_any_bad(mc_any a, const char *want, const char *ctx, const char *loc);
bool mc_any_field(mc_any a, const char *name, mc_any *out, const char *ctx, const char *loc);
i64 mc_a2i(mc_any a, const char *loc);
f64 mc_a2f(mc_any a, const char *loc);
MC_INL i64 mc_from_int(mc_any a, const char *ctx, const char *loc) { if (a.tag == MC_INT) return a.i; if (a.tag == MC_FLOAT && a.f == (f64)(i64)a.f) return (i64)a.f; mc_any_bad(a, "int", ctx, loc); }
MC_INL f64 mc_from_float(mc_any a, const char *ctx, const char *loc) { if (a.tag == MC_FLOAT) return a.f; if (a.tag == MC_INT) return (f64)a.i; mc_any_bad(a, "float", ctx, loc); }
MC_INL bool mc_from_bool(mc_any a, const char *ctx, const char *loc) { if (a.tag == MC_BOOL) return a.i != 0; mc_any_bad(a, "bool", ctx, loc); }
MC_INL mc_text mc_from_text(mc_any a, const char *ctx, const char *loc) { if (a.tag == MC_TEXT) return a.t; mc_any_bad(a, "text", ctx, loc); }
MC_INL mc_bytes *mc_from_bytes(mc_any a, const char *ctx, const char *loc) { if (a.tag == MC_BYTES) return (mc_bytes*)a.p; mc_any_bad(a, "bytes", ctx, loc); }
#endif
