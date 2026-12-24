#define _GNU_SOURCE
/* Mcode core runtime: memory, errors, text, numbers, dynamic values, I/O. */
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <shellapi.h>
#undef bool
#else
#include <unistd.h>
#include <signal.h>
#include <pthread.h>
#include <sys/mman.h>
#include <sys/time.h>
#endif
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdarg.h>
#include <math.h>
#include <wctype.h>
#include <gc.h>
#include "mcrt.h"

/* ------------------------------------------------------------ memory */
MC_NORET static void oom(void) { mc_flush(); fprintf(stderr, "error: out of memory\n"); exit(3); }

void *mc_alloc(i64 n) { void *p = GC_malloc(n); if (!p) oom(); return p; }
void *mc_alloc_atomic(i64 n) { void *p = GC_malloc_atomic(n); if (!p) oom(); return p; }

/* ------------------------------------------------------------ errors */
#ifdef _WIN32
static DWORD tls_key;
static mc_try *top_get(void) { return (mc_try*)TlsGetValue(tls_key); }
static void top_set(mc_try *t) { TlsSetValue(tls_key, t); }
#else
static __thread mc_try *tls_top;
static mc_try *top_get(void) { return tls_top; }
static void top_set(mc_try *t) { tls_top = t; }
#endif

void mc_try_push(mc_try *t) { t->prev = top_get(); t->err = t->pend = NULL; top_set(t); }
void mc_try_pop(mc_try *t) { top_set(t->prev); }

mc_error *mc_error_new(mc_text msg, mc_text kind) { mc_error *e = MC_NEW(mc_error); e->message = msg; e->kind = kind; return e; }

static bool err_color(void);
void mc_print_error(mc_error *e) {
  mc_flush();
  mc_text w = MC_LIT("error: ");
  bool col = err_color();
  if (col) fputs("\033[91m", stderr);
  fwrite(w.p, 1, w.n, stderr);
  if (col) fputs("\033[0m", stderr);
  fwrite(e->message.p, 1, e->message.n, stderr);
  if (e->place.n) { fputs("\n   at ", stderr); fwrite(e->place.p, 1, e->place.n, stderr); }
  fputc('\n', stderr);
  fflush(stderr);
}

const char *mc_here;
void mc_raise(mc_error *e) {
  if (!e->place.n && mc_here) e->place = mc_cs(mc_here);
  mc_try *t = top_get();
  if (!t) { mc_print_error(e); mc_flush();
#ifdef _WIN32
    ExitProcess(1);
#else
    _exit(1);
#endif
  }
  top_set(t->prev);
  t->err = e;
  mc_depth = 0;
  __builtin_longjmp(t->jb, 1);
}

static MC_NORET void vfail(const char *kind, const char *loc, const char *fmt, va_list ap) {
  char buf[2048];
  int n = vsnprintf(buf, sizeof buf, fmt, ap);
  if (n < 0) n = 0;
  if (n >= (int)sizeof buf) n = sizeof buf - 1;
  mc_error *e = mc_error_new(mc_mk(buf, n), mc_cs(kind));
  if (loc) e->place = mc_cs(loc);
  mc_raise(e);
}
void mc_fail(const char *loc, const char *fmt, ...) { va_list ap; va_start(ap, fmt); vfail("error", loc, fmt, ap); }
void mc_fail_kind(const char *kind, const char *loc, const char *fmt, ...) { va_list ap; va_start(ap, fmt); vfail(kind, loc, fmt, ap); }
void mc_fail_text(mc_text msg, const char *loc) { mc_error *e = mc_error_new(msg, MC_LIT("error")); e->place = mc_cs(loc); mc_raise(e); }
void mc_fail_index(i64 i, i64 len, const char *loc) {
  if (len == 0) mc_fail_kind("index", loc, "position %lld does not exist: the list is empty", i);
  mc_fail_kind("index", loc, "position %lld does not exist: valid positions are 0 to %lld", i, len - 1);
}
void mc_fail_key(mc_text k, const char *loc) { mc_fail_kind("key", loc, "the map has no key %.*s", (int)(k.n > 200 ? 200 : k.n), k.p); }
void mc_fail_none(const char *loc) { mc_fail_kind("none", loc, "a value was expected here but it is none"); }
void mc_fail_div(const char *loc) { mc_fail_kind("math", loc, "division by zero"); }
void mc_assert(bool ok, const char *cond, mc_text extra, const char *loc) {
  if (MC_LIKELY(ok)) return;
  if (extra.n) mc_fail_kind("assert", loc, "assertion failed: %s\n        %.*s", cond, extra.n, extra.p);
  mc_fail_kind("assert", loc, "assertion failed: %s", cond);
}

/* ------------------------------------------------------------ output */
static char obuf[1 << 16];
static i64 on;
static int tty = -1, unbuf;
#ifdef _WIN32
static CRITICAL_SECTION olock;
static void lock_out(void) { EnterCriticalSection(&olock); }
static void unlock_out(void) { LeaveCriticalSection(&olock); }
static void raw_out(const char *p, i64 n) {
  HANDLE h = GetStdHandle(STD_OUTPUT_HANDLE);
  while (n > 0) { DWORD w = 0; if (!WriteFile(h, p, n > 1 << 20 ? 1 << 20 : (DWORD)n, &w, NULL) || !w) break; p += w; n -= w; }
}
static bool err_color(void) { DWORD m; return GetConsoleMode(GetStdHandle(STD_ERROR_HANDLE), &m) != 0; }
#else
static pthread_mutex_t olock = PTHREAD_MUTEX_INITIALIZER;
static void lock_out(void) { pthread_mutex_lock(&olock); }
static void unlock_out(void) { pthread_mutex_unlock(&olock); }
static void raw_out(const char *p, i64 n) { while (n > 0) { ssize_t w = write(1, p, n); if (w <= 0) break; p += w; n -= w; } }
static bool err_color(void) { return isatty(2); }
#endif
static void flush_locked(void) { if (on) { raw_out(obuf, on); on = 0; } }
void mc_flush(void) { lock_out(); flush_locked(); unlock_out(); }
static void put(const char *p, i64 n) {
  if (on + n > (i64)sizeof obuf) { flush_locked(); if (n > (i64)sizeof obuf / 2) { raw_out(p, n); return; } }
  memcpy(obuf + on, p, n); on += n;
}
void mc_say(const mc_text *a, i64 n) {
  lock_out();
  for (i64 i = 0; i < n; i++) { if (i) put(" ", 1); put(a[i].p, a[i].n); }
  put("\n", 1);
  if (tty || unbuf) flush_locked();
  unlock_out();
}
void mc_write(mc_text t) { lock_out(); put(t.p, t.n); if (tty || unbuf) flush_locked(); unlock_out(); }

/* reads one line; none at the end of input */
O_text mc_read_line(void) {
  mc_flush();
  O_text r = {0};
#ifdef _WIN32
  HANDLE h = GetStdHandle(STD_INPUT_HANDLE); DWORD mode;
  if (GetConsoleMode(h, &mode)) {
    wchar_t *w = NULL; i64 n = 0, cap = 0;
    for (;;) {
      if (n + 512 > cap) { cap = cap ? cap * 2 : 1024; w = realloc(w, cap * 2); }
      DWORD got = 0;
      if (!ReadConsoleW(h, w + n, 511, &got, NULL) || !got) break;
      n += got;
      if (w[n - 1] == '\n') break;
    }
    if (n == 0 || w[0] == 26) { free(w); return r; }
    while (n > 0 && (w[n - 1] == '\n' || w[n - 1] == '\r')) n--;
    int m = WideCharToMultiByte(CP_UTF8, 0, w, (int)n, NULL, 0, NULL, NULL);
    char *b = mc_alloc_atomic(m + 1);
    WideCharToMultiByte(CP_UTF8, 0, w, (int)n, b, m, NULL, NULL);
    free(w);
    r.has = true; r.v = mc_mk(b, m); return r;
  }
#endif
  static char ib[1 << 16]; static i64 ip, il;
  mc_buf b = {0}; bool any = false;
  for (;;) {
    if (ip >= il) {
#ifdef _WIN32
      DWORD got = 0; if (!ReadFile(h, ib, sizeof ib, &got, NULL)) got = 0; il = got;
#else
      il = read(0, ib, sizeof ib);
#endif
      ip = 0; if (il <= 0) { il = 0; break; }
    }
    any = true;
    char *e = memchr(ib + ip, '\n', il - ip);
    i64 n = (e ? e - ib : il) - ip;
    mc_buf_raw(&b, ib + ip, n); ip += n;
    if (e) { ip++; break; }
  }
  if (!any) return r;
  if (b.n && b.p[b.n - 1] == '\r') b.n--;
  r.has = true; r.v = mc_mk(b.p, b.n); return r;
}

/* ------------------------------------------------------------ start and stop */
static int g_argc; static char **g_argv;
static void warn_none(char *msg, GC_word arg) { (void)msg; (void)arg; }
void mc_init_libs(void) __attribute__((weak));

static const char CRASH[] = "error: the program used too much stack (endless recursion?)\n";
static const char CRASH2[] = "error: a value was used before it was set, or a native call failed\n";
#ifdef _WIN32
static LONG CALLBACK on_crash(EXCEPTION_POINTERS *x) {
  DWORD c = x->ExceptionRecord->ExceptionCode; DWORD w;
  if (c == EXCEPTION_STACK_OVERFLOW) { raw_out(obuf, on); on = 0; WriteFile(GetStdHandle(STD_ERROR_HANDLE), CRASH, sizeof CRASH - 1, &w, NULL); TerminateProcess(GetCurrentProcess(), 1); }
  return EXCEPTION_CONTINUE_SEARCH;
}
static LONG WINAPI on_fatal(EXCEPTION_POINTERS *x) {
  DWORD w; (void)x; raw_out(obuf, on); on = 0;
  WriteFile(GetStdHandle(STD_ERROR_HANDLE), CRASH2, sizeof CRASH2 - 1, &w, NULL); TerminateProcess(GetCurrentProcess(), 1); return 0;
}
#else
static char *stk_lo;
static void on_segv(int s, siginfo_t *si, void *u) {
  (void)s; (void)u; raw_out(obuf, on);
  char *a = (char*)si->si_addr; char here; (void)here;
  bool deep = a > stk_lo - (1 << 20) && a < stk_lo + (1 << 20);
  const char *m = deep ? CRASH : CRASH2;
  if (write(2, m, strlen(m))) {} _exit(1);
}
#endif

void mc_start(int argc, char **argv) {
  g_argc = argc; g_argv = argv;
#ifdef _WIN32
  InitializeCriticalSection(&olock);
  tls_key = TlsAlloc();
  SetConsoleOutputCP(65001);
  HANDLE h = GetStdHandle(STD_OUTPUT_HANDLE); DWORD m;
  tty = GetConsoleMode(h, &m) != 0;
  if (tty) SetConsoleMode(h, m | 4);
  HANDLE he = GetStdHandle(STD_ERROR_HANDLE);
  if (GetConsoleMode(he, &m)) SetConsoleMode(he, m | 4);
  ULONG guard = 65536; SetThreadStackGuarantee(&guard);
  AddVectoredExceptionHandler(1, on_crash);
  SetUnhandledExceptionFilter(on_fatal);
#else
  tty = isatty(1);
#endif
  unbuf = getenv("MCODE_UNBUFFERED") != NULL;
  GC_set_no_dls(1);
  GC_INIT();
#ifndef GC_THREADS
  GC_set_free_space_divisor(1); /* the kernel: collect rarely, memory is there */
#endif
  /* the global variables of the program are always kept */
#ifdef _WIN32
  { extern char __data_start__[], __data_end__[], __bss_start__[], __bss_end__[]; GC_add_roots(__data_start__, __data_end__); GC_add_roots(__bss_start__, __bss_end__); }
#else
  { extern char __data_start[], _end[]; GC_add_roots(__data_start, _end); }
#endif
#ifdef GC_THREADS
  GC_allow_register_threads();
#endif
  GC_set_warn_proc(warn_none);
  GC_expand_hp(16 << 20);
#ifndef _WIN32
  { pthread_attr_t at; void *lo; size_t sz; pthread_getattr_np(pthread_self(), &at); pthread_attr_getstack(&at, &lo, &sz); stk_lo = lo; pthread_attr_destroy(&at);
    static char alt[65536]; stack_t ss = {0}; ss.ss_sp = alt; ss.ss_size = sizeof alt; sigaltstack(&ss, NULL);
    struct sigaction sa; memset(&sa, 0, sizeof sa); sa.sa_sigaction = on_segv; sa.sa_flags = SA_SIGINFO | SA_ONSTACK; sigaction(SIGSEGV, &sa, NULL); sigaction(SIGBUS, &sa, NULL); signal(SIGPIPE, SIG_IGN); }
#endif
}
void mc_finish(void) { mc_flush(); }
void mc_exit(i64 code) {
  mc_flush();
#ifdef _WIN32
  ExitProcess((UINT)code);
#else
  _exit((int)code);
#endif
}
L_text *mc_args(void) {
  L_text *l = L_text_new(g_argc);
#ifdef _WIN32
  int n; LPWSTR *w = CommandLineToArgvW(GetCommandLineW(), &n);
  for (int i = 1; w && i < n; i++) { int m = WideCharToMultiByte(CP_UTF8, 0, w[i], -1, NULL, 0, NULL, NULL); char *b = mc_alloc_atomic(m); WideCharToMultiByte(CP_UTF8, 0, w[i], -1, b, m, NULL, NULL); L_text_add(l, mc_cs(b)); }
#else
  for (int i = 1; i < g_argc; i++) L_text_add(l, mc_cs(g_argv[i]));
#endif
  return l;
}

int mc_run_tests(int n, void (**fns)(void), const char **names) {
  int bad = 0;
  for (int i = 0; i < n; i++) {
    mc_try t; mc_try_push(&t);
    if (__builtin_setjmp(t.jb) == 0) { fns[i](); mc_try_pop(&t); mc_flush(); printf("  ok    %s\n", names[i]); fflush(stdout); }
    else { bad++; mc_flush(); printf("  FAIL  %s\n        %.*s\n", names[i], t.err->message.n, t.err->message.p); if (t.err->place.n) printf("        at %.*s\n", t.err->place.n, t.err->place.p); fflush(stdout); }
  }
  printf("%d passed, %d failed\n", n - bad, bad); fflush(stdout);
  return bad ? 1 : 0;
}

/* ------------------------------------------------------------ text basics */
static i64 count_chars(const char *p, i64 n) { i64 c = 0; for (i64 i = 0; i < n; i++) c += ((u8)p[i] & 0xc0) != 0x80; return c; }

static bool valid_utf8(const char *s, i64 n) {
  const u8 *p = (const u8*)s, *e = p + n;
  while (p < e) {
    if (*p < 0x80) { p++; continue; }
    int k = *p >= 0xc2 && *p <= 0xdf ? 1 : (*p & 0xf0) == 0xe0 ? 2 : *p >= 0xf0 && *p <= 0xf4 ? 3 : 0;
    if (!k || p + k > e - 1) return false;
    for (int i = 1; i <= k; i++) if ((p[i] & 0xc0) != 0x80) return false;
    if (*p == 0xe0 && p[1] < 0xa0) return false;
    if (*p == 0xf0 && p[1] < 0x90) return false;
    if (*p == 0xed && p[1] > 0x9f) return false;
    if (*p == 0xf4 && p[1] > 0x8f) return false;
    p += k + 1;
  }
  return true;
}
static void too_long(i64 n) { if (n > 0x7ffffff0) mc_fail(NULL, "this text is too long (over 2 GB)"); }

mc_text mc_wrap(const char *p, i64 n) { too_long(n); return MC_T(p, (i32)n, (u32)count_chars(p, n)); }
mc_text mc_mk_ascii(const char *p, i64 n) { if (!n) return MC_T("", 0, 0); too_long(n); char *b = mc_alloc_atomic(n); memcpy(b, p, n); return MC_T(b, (i32)n, (u32)n); }
mc_text mc_mk(const char *p, i64 n) {
  if (n <= 0) return MC_T("", 0, 0);
  too_long(n);
  if (valid_utf8(p, n)) { char *b = mc_alloc_atomic(n); memcpy(b, p, n); return mc_wrap(b, n); }
  mc_buf b = {0};
  for (i64 i = 0; i < n;) {
    int k = (u8)p[i] < 0x80 ? 1 : mc_chlen(p + i);
    if (i + k <= n && valid_utf8(p + i, k)) { mc_buf_raw(&b, p + i, k); i += k; }
    else { mc_buf_raw(&b, "\xef\xbf\xbd", 3); i++; }
  }
  return mc_buf_done(&b);
}
mc_text mc_cs(const char *z) { return z ? mc_mk(z, strlen(z)) : MC_T("", 0, 0); }
char *mc_cstr(mc_text t) { char *b = mc_alloc_atomic((i64)t.n + 1); memcpy(b, t.p, t.n); b[t.n] = 0; return b; }

/* Growable buffers: a hidden header sits before the bytes. When the left side
   of a concatenation is the newest part of such a buffer the right side is
   written behind it, so building a text in a loop is linear. */
typedef struct { volatile i64 used; i64 cap; } ghdr;
mc_text mc_concat(const mc_text *a, i64 n) {
  i64 len = 0; u64 ch = 0;
  for (i64 i = 0; i < n; i++) { len += a[i].n; ch += mc_clen(a[i]); }
  if (len == 0) return MC_T("", 0, 0);
  too_long(len);
  char *b; i64 at = 0, s = 0;
  if (a[0].c & MC_GROW) {
    ghdr *h = (ghdr*)a[0].p - 1;
    if (len <= h->cap && __sync_bool_compare_and_swap(&h->used, (i64)a[0].n, len)) { b = (char*)a[0].p; at = a[0].n; s = 1; goto fill; }
    i64 cap = len * 2;
    h = mc_alloc_atomic(sizeof(ghdr) + cap); h->used = len; h->cap = cap; b = (char*)(h + 1);
  } else {
    i64 cap = ((len + 15) & ~15ll);
    ghdr *h = mc_alloc_atomic(sizeof(ghdr) + cap); h->used = len; h->cap = cap; b = (char*)(h + 1);
  }
fill:
  for (i64 i = s; i < n; i++) { memcpy(b + at, a[i].p, a[i].n); at += a[i].n; }
  return MC_T(b, (i32)len, (u32)ch | MC_GROW);
}
mc_text mc_concat2(mc_text a, mc_text b) { mc_text x[2] = {a, b}; return mc_concat(x, 2); }

i64 mc_byte_of(mc_text t, i64 ch) {
  if (mc_clen(t) == t.n) return ch;
  if (ch >= mc_clen(t)) return t.n;
  if (ch > mc_clen(t) / 2) { i64 i = t.n, c = mc_clen(t); while (c > ch) { i--; while (((u8)t.p[i] & 0xc0) == 0x80) i--; c--; } return i; }
  i64 i = 0; while (ch-- > 0) i += mc_chlen(t.p + i); return i;
}
mc_text mc_text_at(mc_text t, i64 i, const char *loc) {
  i64 n = mc_clen(t);
  if (MC_UNLIKELY((u64)i >= (u64)n)) { if (i < 0 && i + n >= 0) i += n; else if (n == 0) mc_fail_kind("index", loc, "position %lld does not exist: the text is empty", i); else mc_fail_kind("index", loc, "position %lld does not exist: valid positions are 0 to %lld", i, n - 1); }
  if (n == t.n) return MC_T(t.p + i, 1, 1);
  i64 b = mc_byte_of(t, i); return MC_T(t.p + b, mc_chlen(t.p + b), 1);
}
mc_text mc_text_sub(mc_text t, i64 a, i64 b) {
  i64 n = mc_clen(t);
  if (a < 0) { a += n; if (a < 0) a = 0; }
  if (b < 0) b += n;
  if (b > n) b = n;
  if (a >= b) return MC_T("", 0, 0);
  if (n == t.n) return MC_T(t.p + a, (i32)(b - a), (u32)(b - a));
  i64 x = mc_byte_of(t, a), y = b == n ? t.n : mc_byte_of(t, b);
  return MC_T(t.p + x, (i32)(y - x), (u32)(b - a));
}
int mc_text_cmp(mc_text a, mc_text b) { i32 n = a.n < b.n ? a.n : b.n; int c = memcmp(a.p, b.p, n); return c ? (c < 0 ? -1 : 1) : a.n < b.n ? -1 : a.n > b.n; }
u64 mc_hash_text(mc_text t) {
  u64 h = 0x9ae16a3b2f90404full ^ (u64)t.n; const char *p = t.p; i64 n = t.n; u64 w;
  while (n >= 8) { memcpy(&w, p, 8); h = (h ^ w) * 0x9fb21c651e98df25ull; h ^= h >> 35; p += 8; n -= 8; }
  if (n) { w = 0; memcpy(&w, p, n); h = (h ^ w) * 0x9fb21c651e98df25ull; h ^= h >> 35; }
  return mc_mix(h);
}
mc_text mc_quote(mc_text t) {
  mc_buf b = {0}; mc_buf_ch(&b, '"');
  for (i64 i = 0; i < t.n; i++) {
    char c = t.p[i];
    if (c == '"' || c == '\\') { mc_buf_ch(&b, '\\'); mc_buf_ch(&b, c); }
    else if (c == '\n') mc_buf_raw(&b, "\\n", 2); else if (c == '\t') mc_buf_raw(&b, "\\t", 2); else if (c == '\r') mc_buf_raw(&b, "\\r", 2);
    else mc_buf_ch(&b, c);
  }
  mc_buf_ch(&b, '"'); return mc_buf_done(&b);
}

void mc_buf_raw(mc_buf *b, const char *p, i64 n) {
  if (b->n + n > b->cap) { i64 c = b->cap ? b->cap * 2 : 64; while (c < b->n + n) c *= 2; char *q = mc_alloc_atomic(c); if (b->n) memcpy(q, b->p, b->n); b->p = q; b->cap = c; }
  memcpy(b->p + b->n, p, n); b->n += n;
}
void mc_buf_add(mc_buf *b, mc_text t) { mc_buf_raw(b, t.p, t.n); }
void mc_buf_ch(mc_buf *b, char c) { if (b->n < b->cap) b->p[b->n++] = c; else mc_buf_raw(b, &c, 1); }
mc_text mc_buf_done(mc_buf *b) { return b->n ? mc_wrap(b->p, b->n) : MC_T("", 0, 0); }

/* ------------------------------------------------------------ text functions */
static u32 dec(const char *s, i32 *k) {
  const u8 *p = (const u8*)s; i32 n = mc_chlen(s); *k = n;
  return n == 1 ? p[0] : n == 2 ? (p[0] & 31u) << 6 | (p[1] & 63) : n == 3 ? (p[0] & 15u) << 12 | (p[1] & 63u) << 6 | (p[2] & 63) : (p[0] & 7u) << 18 | (p[1] & 63u) << 12 | (p[2] & 63u) << 6 | (p[3] & 63);
}
static int enc(u32 c, char *o) {
  if (c < 0x80) { o[0] = (char)c; return 1; }
  if (c < 0x800) { o[0] = (char)(0xc0 | c >> 6); o[1] = (char)(0x80 | (c & 63)); return 2; }
  if (c < 0x10000) { o[0] = (char)(0xe0 | c >> 12); o[1] = (char)(0x80 | (c >> 6 & 63)); o[2] = (char)(0x80 | (c & 63)); return 3; }
  o[0] = (char)(0xf0 | c >> 18); o[1] = (char)(0x80 | (c >> 12 & 63)); o[2] = (char)(0x80 | (c >> 6 & 63)); o[3] = (char)(0x80 | (c & 63)); return 4;
}
static u32 up(u32 c) {
  if (c < 128) return c >= 'a' && c <= 'z' ? c - 32 : c;
  if ((c >= 0xe0 && c <= 0xfe && c != 0xf7)) return c - 32;
  if (c == 0xff) return 0x178;
  if (c >= 0x100 && c <= 0x17f) { if (c == 0x131) return 'I'; if ((c >= 0x139 && c <= 0x148) || (c >= 0x179 && c <= 0x17e)) return c & 1 ? c : c - 1; return c & 1 ? c - 1 : c; }
  if (c >= 0x3b1 && c <= 0x3c9 && c != 0x3c2) return c - 32;
  if (c >= 0x430 && c <= 0x44f) return c - 32;
  if (c >= 0x450 && c <= 0x45f) return c - 80;
  return c;
}
static u32 low(u32 c) {
  if (c < 128) return c >= 'A' && c <= 'Z' ? c + 32 : c;
  if (c >= 0xc0 && c <= 0xde && c != 0xd7) return c + 32;
  if (c == 0x178) return 0xff;
  if (c >= 0x100 && c <= 0x17f) { if (c == 0x130) return 'i'; if ((c >= 0x139 && c <= 0x148) || (c >= 0x179 && c <= 0x17e)) return c & 1 ? c + 1 : c; return c & 1 ? c : c + 1; }
  if (c >= 0x391 && c <= 0x3a9) return c + 32;
  if (c >= 0x410 && c <= 0x42f) return c + 32;
  if (c >= 0x400 && c <= 0x40f) return c + 80;
  return c;
}
static mc_text remap(mc_text t, u32 (*f)(u32)) {
  if (mc_clen(t) == t.n) { char *b = mc_alloc_atomic((i64)t.n + 1); for (i32 i = 0; i < t.n; i++) b[i] = (char)f((u8)t.p[i]); return MC_T(b, t.n, (u32)t.n); }
  mc_buf b = {0}; char o[4];
  for (i64 i = 0; i < t.n;) { i32 k; u32 c = dec(t.p + i, &k); int m = enc(f(c), o); mc_buf_raw(&b, o, m); i += k; }
  return mc_buf_done(&b);
}
mc_text mc_upper(mc_text t) { return remap(t, up); }
mc_text mc_lower(mc_text t) { return remap(t, low); }

static bool is_space(u32 c) { return c == ' ' || (c >= 9 && c <= 13) || c == 0xa0 || c == 0x2028 || c == 0x2029 || (c >= 0x2000 && c <= 0x200a) || c == 0x3000 || c == 0xfeff; }
static bool is_digit(u32 c) { return (c >= '0' && c <= '9') || (c >= 0x660 && c <= 0x669) || (c >= 0x6f0 && c <= 0x6f9); }
static bool is_letter(u32 c) { if (c < 128) return (c | 32) >= 'a' && (c | 32) <= 'z'; if (is_digit(c) || is_space(c)) return false; if (c == 0xd7 || c == 0xf7 || (c >= 0x80 && c < 0xc0 && c != 0xaa && c != 0xb5 && c != 0xba)) return false; if (c >= 0x2000 && c < 0x2c00) return false; if (c >= 0x1f000) return false; if (c == 0x60c || c == 0x61b || c == 0x61f || (c >= 0x64b && c <= 0x65f) || (c >= 0x66a && c <= 0x66d) || c == 0x6d4) return false; return c >= 0xfb00 && c < 0xfb50 ? true : c < 0x3000 ? true : c >= 0x3040; }
static bool all(mc_text t, bool (*f)(u32)) { if (!t.n) return false; for (i64 i = 0; i < t.n;) { i32 k; if (!f(dec(t.p + i, &k))) return false; i += k; } return true; }
bool mc_is_space(mc_text t) { return all(t, is_space); }
bool mc_is_digit(mc_text t) { return all(t, is_digit); }
bool mc_is_letter(mc_text t) { return all(t, is_letter); }
static bool is_up(u32 c) { return low(c) != c; }
static bool is_low(u32 c) { return up(c) != c; }
bool mc_is_upper(mc_text t) { return all(t, is_up); }
bool mc_is_lower(mc_text t) { return all(t, is_low); }
i64 mc_code(mc_text t) { if (!t.n) mc_fail(NULL, "'code' needs a text with at least one character"); i32 k; return dec(t.p, &k); }
mc_text mc_chr(i64 c) { if (c < 0 || c > 0x10ffff || (c >= 0xd800 && c < 0xe000)) mc_fail(NULL, "%lld is not a valid character code", c); char o[4]; int k = enc((u32)c, o); mc_text t = mc_mk_ascii(o, k); t.c = 1; return t; }

mc_text mc_trim(mc_text t, i64 side) {
  i64 a = 0, b = t.n; u32 ch = (u32)mc_clen(t);
  if (side & 1) while (a < b) { i32 k; if (!is_space(dec(t.p + a, &k))) break; a += k; ch--; }
  if (side & 2) while (b > a) { i64 s = b - 1; while (((u8)t.p[s] & 0xc0) == 0x80) s--; i32 k; if (!is_space(dec(t.p + s, &k))) break; b = s; ch--; }
  return MC_T(t.p + a, (i32)(b - a), ch);
}
static i64 bfind(const char *h, i64 n, const char *s, i64 m, i64 from) {
  if (m == 0) return from <= n ? from : -1;
  for (i64 i = from; i + m <= n;) { const char *p = memchr(h + i, s[0], n - m - i + 1); if (!p) return -1; if (memcmp(p, s, m) == 0) return p - h; i = p - h + 1; }
  return -1;
}
i64 mc_find(mc_text t, mc_text s, i64 from) {
  if (from < 0) { from += mc_clen(t); if (from < 0) from = 0; }
  if (from > mc_clen(t)) return -1;
  i64 r = bfind(t.p, t.n, s.p, s.n, mc_byte_of(t, from));
  return r < 0 ? -1 : mc_clen(t) == t.n ? r : count_chars(t.p, r);
}
i64 mc_find_last(mc_text t, mc_text s) {
  for (i64 i = (i64)t.n - s.n; i >= 0; i--) if (memcmp(t.p + i, s.p, s.n) == 0) return mc_clen(t) == t.n ? i : count_chars(t.p, i);
  return -1;
}
bool mc_contains(mc_text t, mc_text s) { return bfind(t.p, t.n, s.p, s.n, 0) >= 0; }
bool mc_starts(mc_text t, mc_text s) { return t.n >= s.n && memcmp(t.p, s.p, s.n) == 0; }
bool mc_ends(mc_text t, mc_text s) { return t.n >= s.n && memcmp(t.p + t.n - s.n, s.p, s.n) == 0; }
i64 mc_count(mc_text t, mc_text s) { if (!s.n) return mc_clen(t) + 1; i64 c = 0, i = 0; while ((i = bfind(t.p, t.n, s.p, s.n, i)) >= 0) { c++; i += s.n; } return c; }
mc_text mc_replace(mc_text t, mc_text a, mc_text b, i64 max) {
  if (!a.n || max == 0) return t;
  i64 i = 0, j; mc_buf o = {0};
  while (max != 0 && (j = bfind(t.p, t.n, a.p, a.n, i)) >= 0) { mc_buf_raw(&o, t.p + i, j - i); mc_buf_add(&o, b); i = j + a.n; max--; }
  if (!i) return t;
  mc_buf_raw(&o, t.p + i, t.n - i); return mc_buf_done(&o);
}
L_text *mc_split(mc_text t, mc_text s, i64 max) {
  L_text *l = L_text_new(4);
  if (!s.n) { for (i64 i = 0; i < t.n;) { i32 k = mc_chlen(t.p + i); L_text_add(l, MC_T(t.p + i, k, 1)); i += k; } return l; }
  i64 i = 0, j; bool as = mc_clen(t) == t.n;
  while (max != 0 && (j = bfind(t.p, t.n, s.p, s.n, i)) >= 0) { L_text_add(l, as ? MC_T(t.p + i, (i32)(j - i), (u32)(j - i)) : mc_wrap(t.p + i, j - i)); i = j + s.n; max--; }
  L_text_add(l, as ? MC_T(t.p + i, (i32)(t.n - i), (u32)(t.n - i)) : mc_wrap(t.p + i, t.n - i));
  return l;
}
L_text *mc_words(mc_text t) {
  L_text *l = L_text_new(4); i64 i = 0;
  while (i < t.n) { i32 k; while (i < t.n && is_space(dec(t.p + i, &k))) i += k; i64 s = i; while (i < t.n && !is_space(dec(t.p + i, &k))) i += k; if (i > s) L_text_add(l, mc_wrap(t.p + s, i - s)); }
  return l;
}
L_text *mc_lines(mc_text t) {
  L_text *l = L_text_new(8); i64 i = 0;
  while (i < t.n) { const char *e = memchr(t.p + i, '\n', t.n - i); i64 j = e ? e - t.p : t.n, k = j; if (k > i && t.p[k - 1] == '\r') k--; L_text_add(l, mc_wrap(t.p + i, k - i)); i = j + 1; }
  return l;
}
mc_text mc_join(L_text *l, mc_text s) {
  i64 n = 0; u64 ch = 0;
  for (i64 i = 0; i < l->len; i++) { n += l->data[i].n; ch += mc_clen(l->data[i]); }
  if (l->len > 1) { n += (l->len - 1) * s.n; ch += (l->len - 1) * mc_clen(s); }
  if (!n) return MC_T("", 0, 0);
  too_long(n);
  char *b = mc_alloc_atomic(n); i64 at = 0;
  for (i64 i = 0; i < l->len; i++) { if (i) { memcpy(b + at, s.p, s.n); at += s.n; } memcpy(b + at, l->data[i].p, l->data[i].n); at += l->data[i].n; }
  return MC_T(b, (i32)n, (u32)ch);
}
mc_text mc_repeat(mc_text t, i64 k) {
  if (k <= 0 || !t.n) return MC_T("", 0, 0);
  too_long(t.n > 0 && k > 0x7ffffff0 / t.n ? 0x7fffffffffll : t.n * k);
  char *b = mc_alloc_atomic(t.n * k); for (i64 i = 0; i < k; i++) memcpy(b + i * t.n, t.p, t.n);
  return MC_T(b, (i32)(t.n * k), (u32)(mc_clen(t) * k));
}
mc_text mc_reverse(mc_text t) {
  char *b = mc_alloc_atomic((i64)t.n + 1); i64 at = t.n;
  for (i64 i = 0; i < t.n;) { i32 k = mc_chlen(t.p + i); at -= k; memcpy(b + at, t.p + i, k); i += k; }
  return MC_T(b, t.n, (u32)mc_clen(t));
}

/* ------------------------------------------------------------ numbers and text */
mc_text mc_str_int(i64 v) {
  char b[24]; int i = 24; u64 u = v < 0 ? 0 - (u64)v : (u64)v;
  do { b[--i] = '0' + u % 10; u /= 10; } while (u);
  if (v < 0) b[--i] = '-';
  return mc_mk_ascii(b + i, 24 - i);
}
int mc_fmt_g(char *b, f64 v) {
  if (isnan(v)) return sprintf(b, "nan");
  if (isinf(v)) return sprintf(b, v < 0 ? "-inf" : "inf");
  if (v == floor(v) && fabs(v) < 1e15) return sprintf(b, "%.1f", v);
  for (int p = 15; p <= 17; p++) { sprintf(b, "%.*g", p, v); if (strtod(b, NULL) == v) break; }
  if (!strpbrk(b, ".e")) strcat(b, ".0");
  /* 1e+020 -> 1e+20 */
  char *e = strchr(b, 'e'); if (e && e[1] && strlen(e) == 5 && e[2] == '0') memmove(e + 2, e + 3, 3);
  return (int)strlen(b);
}
mc_text mc_str_float(f64 v) { char b[64]; int n = mc_fmt_g(b, v); return mc_mk_ascii(b, n); }
mc_text mc_str_ptr(void *p) { char b[40]; int n = sprintf(b, "ptr(%llx)", (u64)(__UINTPTR_TYPE__)p); return mc_mk_ascii(b, n); }
mc_text mc_str_error(mc_error *e) { return e->message; }

static mc_text pad(mc_text t, u32 fill, int align, int width, int def) {
  i64 n = mc_clen(t); if (n >= width) return t;
  if (!align) align = def;
  i64 k = width - n, l = align == '<' ? 0 : align == '>' ? k : k / 2, r = k - l;
  mc_buf b = {0}; char o[4]; int m = enc(fill, o);
  if (fill == '0' && t.n && t.p[0] == '-' && align == '>') { mc_buf_ch(&b, '-'); t.p++; t.n--; t.c--; }
  while (l-- > 0) mc_buf_raw(&b, o, m);
  mc_buf_add(&b, t);
  while (r-- > 0) mc_buf_raw(&b, o, m);
  return mc_buf_done(&b);
}
static int commas(char *b, int n) {
  int s = b[0] == '-', e = s; while (e < n && b[e] >= '0' && b[e] <= '9') e++;
  int d = e - s, k = (d - 1) / 3; if (d <= 3) return n;
  memmove(b + e + k, b + e, n - e + 1);
  for (int i = e - 1, j = e + k - 1, c = 0; i >= s; i--) { b[j--] = b[i]; if (++c % 3 == 0 && i > s) b[j--] = ','; }
  return n + k;
}
mc_text mc_fmt_float(f64 v, u32 fill, int align, int width, int comma, int prec, int verb) {
  char b[512]; int n;
  if (prec > 60) prec = 60;
  if (verb == '%') { n = snprintf(b, 400, "%.*f%%", prec < 0 ? 0 : prec, v * 100); }
  else if (verb == 'e') n = snprintf(b, 400, "%.*e", prec < 0 ? 6 : prec, v);
  else if (prec >= 0) n = snprintf(b, 400, "%.*f", prec, v);
  else n = mc_fmt_g(b, v);
  if (n > 399) n = 399;
  if (comma) n = commas(b, n);
  return pad(mc_mk_ascii(b, n), fill, align, width, '>');
}
mc_text mc_fmt_int(i64 v, u32 fill, int align, int width, int comma, int prec, int verb) {
  char b[128]; int n;
  if (prec >= 0 || verb == '%' || verb == 'e') return mc_fmt_float((f64)v, fill, align, width, comma, prec, verb);
  u64 u = v < 0 ? 0 - (u64)v : (u64)v; const char *sg = v < 0 ? "-" : "";
  if (verb == 'x') n = sprintf(b, "%s%llx", sg, u); else if (verb == 'X') n = sprintf(b, "%s%llX", sg, u); else if (verb == 'o') n = sprintf(b, "%s%llo", sg, u);
  else if (verb == 'b') { char t[65]; int i = 64; t[64] = 0; do { t[--i] = '0' + (u & 1); u >>= 1; } while (u); n = sprintf(b, "%s%s", sg, t + i); }
  else n = sprintf(b, "%lld", v);
  if (comma) n = commas(b, n);
  return pad(mc_mk_ascii(b, n), fill, align, width, '>');
}
mc_text mc_fmt_text(mc_text v, u32 fill, int align, int width, int comma, int prec, int verb) { (void)comma; (void)verb; if (prec >= 0) v = mc_text_sub(v, 0, prec); return pad(v, fill, align, width, '<'); }

/* copies a number to ASCII, accepting Persian and Arabic digits */
static int num_ascii(mc_text t, char *b, int cap) {
  t = mc_trim(t, 3); int n = 0;
  for (i64 i = 0; i < t.n && n < cap - 1;) { i32 k; u32 c = dec(t.p + i, &k); i += k; if (c >= 0x6f0 && c <= 0x6f9) c = c - 0x6f0 + '0'; else if (c >= 0x660 && c <= 0x669) c = c - 0x660 + '0'; else if (c == 0x66b) c = '.'; if (c == '_' && n > 0) continue; if (c >= 128) return -1; b[n++] = (char)c; }
  b[n] = 0; return n;
}
O_int mc_parse_int(mc_text t) {
  O_int r = {0}; char b[80]; int n = num_ascii(t, b, 80); if (n <= 0 || n > 70) return r;
  char *p = b; bool neg = false; if (*p == '-' || *p == '+') neg = *p++ == '-';
  int base = 10; if (p[0] == '0' && (p[1] | 32) == 'x') { base = 16; p += 2; }
  if (!*p) return r;
  u64 v = 0;
  for (; *p; p++) { int d = *p >= '0' && *p <= '9' ? *p - '0' : (*p | 32) >= 'a' && (*p | 32) <= 'f' ? (*p | 32) - 'a' + 10 : 99; if (d >= base) return r; if (__builtin_mul_overflow(v, (u64)base, &v) || __builtin_add_overflow(v, (u64)d, &v)) return r; }
  if (v > 0x7fffffffffffffffull + neg) return r;
  r.has = true; r.v = neg ? (i64)(0 - v) : (i64)v; return r;
}
O_float mc_parse_float(mc_text t) {
  O_float r = {0}; char b[400]; int n = num_ascii(t, b, 400); if (n <= 0) return r;
  for (char *p = b; *p; p++) if (!strchr("0123456789+-.eE", *p)) return r;
  char *e; f64 v = strtod(b, &e); if (*e || e == b) return r;
  r.has = true; r.v = v; return r;
}
static MC_NORET void bad_num(mc_text t, const char *w, const char *loc) { t = mc_text_sub(t, 0, 60); mc_fail_kind("value", loc, "\"%.*s\" is not a valid %s", t.n, t.p, w); }
i64 mc_t2i(mc_text t, const char *loc) { O_int r = mc_parse_int(t); if (!r.has) bad_num(t, "whole number", loc); return r.v; }
f64 mc_t2f(mc_text t, const char *loc) { O_float r = mc_parse_float(t); if (!r.has) bad_num(t, "number", loc); return r.v; }
bool mc_t2b(mc_text t, const char *loc) { mc_text l = mc_lower(mc_trim(t, 3)); if (mc_text_eq(l, MC_LIT("true")) || mc_text_eq(l, MC_LIT("yes")) || mc_text_eq(l, MC_LIT("1")) || mc_text_eq(l, MC_LIT("on"))) return true; if (mc_text_eq(l, MC_LIT("false")) || mc_text_eq(l, MC_LIT("no")) || mc_text_eq(l, MC_LIT("0")) || mc_text_eq(l, MC_LIT("off"))) return false; bad_num(t, "true/false value", loc); }
i64 mc_f2i(f64 v, const char *loc) { if (!(v > -9.3e18 && v < 9.3e18) || v >= 9223372036854775808.0 || v < -9223372036854775808.0) mc_fail_kind("value", loc, "this number is too large for int"); return (i64)v; }
i64 mc_ipow(i64 a, i64 b, const char *loc) {
  if (b < 0) mc_fail_kind("math", loc, "a whole number cannot be raised to a negative power; use a float such as 2.0 ** -1");
  u64 r = 1, x = (u64)a; while (b) { if (b & 1) r *= x; x *= x; b >>= 1; } return (i64)r;
}
mc_bytes *mc_text2bytes(mc_text t) { mc_bytes *b = MC_NEW(mc_bytes); b->data = mc_alloc_atomic(t.n ? t.n : 1); memcpy(b->data, t.p, t.n); b->len = b->cap = t.n; return b; }
mc_bytes *mc_list2bytes(L_int *l) { mc_bytes *b = mc_bytes_new(l->len); for (i64 i = 0; i < l->len; i++) b->data[i] = (u8)l->data[i]; return b; }
mc_text mc_bytes2text(mc_bytes *b) { return mc_mk((char*)b->data, b->len); }
mc_text mc_str_bytes(mc_bytes *b) { char s[40]; int n = sprintf(s, "bytes(%lld)", b->len); return mc_mk_ascii(s, n); }

/* ------------------------------------------------------------ bytes */
mc_bytes *mc_bytes_new(i64 n) { if (n < 0) mc_fail(NULL, "a byte count cannot be negative"); mc_bytes *b = MC_NEW(mc_bytes); b->data = mc_alloc_atomic(n ? n : 1); memset(b->data, 0, n); b->len = b->cap = n; return b; }
mc_bytes *mc_embedded(const u8 *a, const u8 *e) { mc_bytes *b = mc_bytes_new(e - a); memcpy(b->data, a, e - a); return b; }
i64 mc_bytes_len(mc_bytes *b) { return b->len; }
void mc_bytes_add(mc_bytes *b, i64 v) { if (b->len >= b->cap) { i64 c = b->cap < 16 ? 32 : b->cap * 2; u8 *d = mc_alloc_atomic(c); memcpy(d, b->data, b->len); b->data = d; b->cap = c; } b->data[b->len++] = (u8)v; }
void mc_bytes_extend(mc_bytes *b, mc_bytes *o) { i64 n = o->len; if (b->len + n > b->cap) { i64 c = (b->len + n) * 2; u8 *d = mc_alloc_atomic(c); memcpy(d, b->data, b->len); b->data = d; b->cap = c; } memmove(b->data + b->len, o->data, n); b->len += n; }
mc_bytes *mc_bytes_slice(mc_bytes *b, i64 x, i64 y) { if (x < 0) { x += b->len; if (x < 0) x = 0; } if (y < 0) y += b->len; if (y > b->len) y = b->len; if (x > y) x = y; if (y <= 0) x = y = 0; mc_bytes *r = mc_bytes_new(y - x); memcpy(r->data, b->data + x, y - x); return r; }
bool mc_bytes_eq(mc_bytes *a, mc_bytes *b) { return a->len == b->len && memcmp(a->data, b->data, a->len) == 0; }

/* ------------------------------------------------------------ any */
int mc_depth;
const char *mc_any_type(mc_any a) { static const char *n[] = {"none", "bool", "int", "float", "text", "bytes", "list", "map"}; return n[a.tag]; }
mc_text mc_any_kind(mc_any a) { return mc_cs(mc_any_type(a)); }
void mc_any_bad(mc_any a, const char *want, const char *ctx, const char *loc) {
  if (ctx && *ctx) mc_fail_kind("data", loc, "expected %s for '%s' but found %s", want, ctx, mc_any_type(a));
  mc_fail_kind("type", loc, "expected %s but found %s", want, mc_any_type(a));
}
static void any_buf(mc_buf *b, mc_any a, bool q, int d) {
  switch (a.tag) {
  case MC_NONE: mc_buf_raw(b, "none", 4); break;
  case MC_BOOL: mc_buf_add(b, mc_str_bool(a.i)); break;
  case MC_INT: mc_buf_add(b, mc_str_int(a.i)); break;
  case MC_FLOAT: mc_buf_add(b, mc_str_float(a.f)); break;
  case MC_TEXT: mc_buf_add(b, q ? mc_quote(a.t) : a.t); break;
  case MC_BYTES: mc_buf_add(b, mc_str_bytes(a.p)); break;
  case MC_LIST: { L_any *l = a.p; mc_buf_ch(b, '['); if (d > 40) mc_buf_raw(b, "...", 3); else for (i64 i = 0; i < l->len; i++) { if (i) mc_buf_raw(b, ", ", 2); any_buf(b, l->data[i], true, d + 1); } mc_buf_ch(b, ']'); break; }
  case MC_MAP: { M_text_any *m = a.p; bool f = true; mc_buf_ch(b, '{'); if (d > 40) mc_buf_raw(b, "...", 3); else for (i64 i = 0; i < m->n; i++) if (m->e[i].h) { if (!f) mc_buf_raw(b, ", ", 2); f = false; mc_buf_add(b, mc_quote(m->e[i].k)); mc_buf_raw(b, ": ", 2); any_buf(b, m->e[i].v, true, d + 1); } mc_buf_ch(b, '}'); break; }
  }
}
mc_text mc_str_any(mc_any a) { if (a.tag == MC_TEXT) return a.t; mc_buf b = {0}; any_buf(&b, a, false, 0); return mc_buf_done(&b); }
mc_text mc_repr_any(mc_any a) { mc_buf b = {0}; any_buf(&b, a, true, 0); return mc_buf_done(&b); }
mc_any mc_any_at(mc_any a, mc_any k, const char *loc) {
  if (a.tag == MC_MAP) { mc_text t = k.tag == MC_TEXT ? k.t : mc_str_any(k); M_text_any *m = a.p; i64 i = M_text_any_find(m, t); return i < 0 ? mc_any_none() : m->e[i].v; }
  if (a.tag == MC_LIST && k.tag == MC_INT) { L_any *l = a.p; return l->data[mc_at(k.i, l->len, loc)]; }
  if (a.tag == MC_TEXT && k.tag == MC_INT) return mc_any_text(mc_text_at(a.t, k.i, loc));
  mc_text s = mc_repr_any(k);
  mc_fail_kind("type", loc, "cannot read %.*s from a value of type %s", s.n, s.p, mc_any_type(a));
}
void mc_any_put(mc_any a, mc_any k, mc_any v, const char *loc) {
  if (a.tag == MC_MAP) { M_text_any_put(a.p, k.tag == MC_TEXT ? k.t : mc_str_any(k), v); return; }
  if (a.tag == MC_LIST && k.tag == MC_INT) { *L_any_ref(a.p, k.i, loc) = v; return; }
  mc_fail_kind("type", loc, "cannot set a field on a value of type %s", mc_any_type(a));
}
bool mc_any_field(mc_any a, const char *name, mc_any *out, const char *ctx, const char *loc) {
  if (a.tag != MC_MAP) mc_any_bad(a, "map", ctx, loc);
  mc_text k = MC_T(name, (i32)strlen(name), 0); i64 i = M_text_any_find(a.p, k);
  if (i < 0) return false; *out = ((M_text_any*)a.p)->e[i].v; return true;
}
bool mc_any_eq(mc_any a, mc_any b) {
  if (a.tag != b.tag) { if (a.tag == MC_INT && b.tag == MC_FLOAT) return (f64)a.i == b.f; if (a.tag == MC_FLOAT && b.tag == MC_INT) return a.f == (f64)b.i; return false; }
  switch (a.tag) {
  case MC_NONE: return true; case MC_BOOL: case MC_INT: return a.i == b.i; case MC_FLOAT: return a.f == b.f; case MC_TEXT: return mc_text_eq(a.t, b.t); case MC_BYTES: return mc_bytes_eq(a.p, b.p);
  case MC_LIST: { L_any *x = a.p, *y = b.p; if (x->len != y->len) return false; for (i64 i = 0; i < x->len; i++) if (!mc_any_eq(x->data[i], y->data[i])) return false; return true; }
  case MC_MAP: { M_text_any *x = a.p, *y = b.p; if (x->len != y->len) return false; for (i64 i = 0; i < x->n; i++) if (x->e[i].h) { i64 j = M_text_any_find(y, x->e[i].k); if (j < 0 || !mc_any_eq(x->e[i].v, y->e[j].v)) return false; } return true; }
  }
  return false;
}
int mc_any_cmp(mc_any a, mc_any b, const char *loc) {
  if ((a.tag == MC_INT || a.tag == MC_FLOAT) && (b.tag == MC_INT || b.tag == MC_FLOAT)) {
    if (a.tag == MC_INT && b.tag == MC_INT) return a.i < b.i ? -1 : a.i > b.i;
    f64 x = a.tag == MC_INT ? (f64)a.i : a.f, y = b.tag == MC_INT ? (f64)b.i : b.f; return x < y ? -1 : x > y;
  }
  if (a.tag == MC_TEXT && b.tag == MC_TEXT) return mc_text_cmp(a.t, b.t);
  if (a.tag == MC_BOOL && b.tag == MC_BOOL) return (int)(a.i - b.i);
  mc_fail_kind("type", loc, "cannot compare %s with %s", mc_any_type(a), mc_any_type(b));
}
bool mc_any_truthy(mc_any a) { switch (a.tag) { case MC_NONE: return false; case MC_BOOL: case MC_INT: return a.i != 0; case MC_FLOAT: return a.f != 0; case MC_TEXT: return a.t.n > 0; case MC_LIST: return ((L_any*)a.p)->len > 0; case MC_MAP: return ((M_text_any*)a.p)->len > 0; } return true; }
mc_any mc_any_op(int op, mc_any a, mc_any b, const char *loc) {
  if (op == '+' && (a.tag == MC_TEXT || b.tag == MC_TEXT)) return mc_any_text(mc_concat2(mc_str_any(a), mc_str_any(b)));
  if (op == '+' && a.tag == MC_LIST && b.tag == MC_LIST) { L_any *l = L_any_slice(a.p, 0, ((L_any*)a.p)->len); L_any_extend(l, b.p); return mc_any_list(l); }
  bool n1 = a.tag == MC_INT || a.tag == MC_FLOAT, n2 = b.tag == MC_INT || b.tag == MC_FLOAT;
  if (!n1 || !n2) mc_fail_kind("type", loc, "'%s' does not work between %s and %s", op == 'q' ? "//" : op == 'p' ? "**" : (char[]){(char)op, 0}, mc_any_type(a), mc_any_type(b));
  if (a.tag == MC_INT && b.tag == MC_INT && op != '/') {
    i64 x = a.i, y = b.i;
    switch (op) { case '+': return mc_any_int((i64)((u64)x + (u64)y)); case '-': return mc_any_int((i64)((u64)x - (u64)y)); case '*': return mc_any_int((i64)((u64)x * (u64)y)); case 'q': return mc_any_int(mc_idiv(x, y, loc)); case '%': return mc_any_int(mc_imod(x, y, loc)); case 'p': return mc_any_int(mc_ipow(x, y, loc)); }
  }
  f64 x = a.tag == MC_INT ? (f64)a.i : a.f, y = b.tag == MC_INT ? (f64)b.i : b.f;
  switch (op) { case '+': return mc_any_float(x + y); case '-': return mc_any_float(x - y); case '*': return mc_any_float(x * y); case '/': return mc_any_float(mc_fdiv(x, y, loc)); case 'q': return mc_any_float(floor(mc_fdiv(x, y, loc))); case '%': return mc_any_float(mc_fmodp(x, y, loc)); }
  return mc_any_float(pow(x, y));
}
i64 mc_a2i(mc_any a, const char *loc) { switch (a.tag) { case MC_INT: case MC_BOOL: return a.i; case MC_FLOAT: return mc_f2i(a.f, loc); case MC_TEXT: return mc_t2i(a.t, loc); } mc_any_bad(a, "a number", "", loc); }
f64 mc_a2f(mc_any a, const char *loc) { switch (a.tag) { case MC_INT: case MC_BOOL: return (f64)a.i; case MC_FLOAT: return a.f; case MC_TEXT: return mc_t2f(a.t, loc); } mc_any_bad(a, "a number", "", loc); }
i64 mc_any_len(mc_any a) { switch (a.tag) { case MC_TEXT: return mc_clen(a.t); case MC_LIST: return ((L_any*)a.p)->len; case MC_MAP: return ((M_text_any*)a.p)->len; case MC_BYTES: return ((mc_bytes*)a.p)->len; case MC_NONE: return 0; } mc_any_bad(a, "a list, map or text", "", NULL); }
bool mc_any_has(mc_any a, mc_any k) { if (a.tag == MC_MAP) return k.tag == MC_TEXT && M_text_any_has(a.p, k.t); if (a.tag == MC_LIST) { L_any *l = a.p; for (i64 i = 0; i < l->len; i++) if (mc_any_eq(l->data[i], k)) return true; return false; } if (a.tag == MC_TEXT && k.tag == MC_TEXT) return mc_contains(a.t, k.t); return false; }
void mc_any_add(mc_any a, mc_any v) { if (a.tag != MC_LIST) mc_any_bad(a, "list", "", NULL); L_any_add(a.p, v); }
bool mc_any_del(mc_any a, mc_text k) { if (a.tag != MC_MAP) mc_any_bad(a, "map", "", NULL); return M_text_any_del(a.p, k); }
i64 mc_text_length(mc_text t) { return mc_clen(t); }
i64 mc_text_bytes(mc_text t) { return t.n; }
#ifdef _WIN32
const unsigned short *mc_wide(mc_text t) { int n = MultiByteToWideChar(CP_UTF8, 0, t.p, t.n, NULL, 0); wchar_t *w = mc_alloc_atomic((i64)(n + 1) * 2); MultiByteToWideChar(CP_UTF8, 0, t.p, t.n, w, n); w[n] = 0; return (const unsigned short*)w; }
mc_text mc_from_wide(const unsigned short *w, i64 n) { if (n < 0) n = wcslen((const wchar_t*)w); int m = WideCharToMultiByte(CP_UTF8, 0, (const wchar_t*)w, (int)n, NULL, 0, NULL, NULL); char *b = mc_alloc_atomic(m + 1); WideCharToMultiByte(CP_UTF8, 0, (const wchar_t*)w, (int)n, b, m, NULL, NULL); return mc_mk(b, m); }
#endif
