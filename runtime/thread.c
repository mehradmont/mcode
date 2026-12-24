/* threads, locks and signals */
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#else
#include <pthread.h>
#include <time.h>
#include <errno.h>
#endif
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <gc.h>
#include "mcrt.h"
void mc_print_error(mc_error *e);

typedef struct Thread {
  mc_fn f; mc_error *err; volatile int done; bool joined, detached; struct Thread *next, *prev;
#ifdef _WIN32
  HANDLE h;
#else
  pthread_t h;
#endif
} Thread;

static Thread *live; /* keeps running threads reachable */
#ifdef _WIN32
static SRWLOCK ll = SRWLOCK_INIT;
#define LL AcquireSRWLockExclusive(&ll)
#define LU ReleaseSRWLockExclusive(&ll)
#else
static pthread_mutex_t ll = PTHREAD_MUTEX_INITIALIZER;
#define LL pthread_mutex_lock(&ll)
#define LU pthread_mutex_unlock(&ll)
#endif

static void body(Thread *t) {
  mc_try tr; mc_try_push(&tr);
  if (__builtin_setjmp(tr.jb) == 0) { ((mc_unit(*)(void*))t->f.fn)(t->f.env); mc_try_pop(&tr); }
  else { t->err = tr.err; if (t->detached) mc_print_error(tr.err); }
  t->f.env = NULL; t->done = 1;
  LL; if (t->prev) t->prev->next = t->next; else live = t->next; if (t->next) t->next->prev = t->prev; LU;
}
#ifdef _WIN32
static DWORD WINAPI entry(void *x) { ULONG g = 65536; SetThreadStackGuarantee(&g); body(x); return 0; }
#else
static void *entry(void *x) { body(x); return NULL; }
#endif

void *th_start(mc_fn f, bool detached) {
  Thread *t = MC_NEW(Thread); t->f = f; t->detached = detached;
  LL; t->next = live; if (live) live->prev = t; live = t; LU;
#ifdef _WIN32
  DWORD id; t->h = GC_CreateThread(NULL, 16 << 20, entry, t, STACK_SIZE_PARAM_IS_A_RESERVATION, &id);
  if (!t->h) mc_fail(NULL, "cannot start another thread"); if (detached) CloseHandle(t->h);
#else
  pthread_attr_t a; pthread_attr_init(&a); pthread_attr_setstacksize(&a, 16 << 20); if (detached) pthread_attr_setdetachstate(&a, PTHREAD_CREATE_DETACHED);
  if (GC_pthread_create(&t->h, &a, entry, t)) mc_fail(NULL, "cannot start another thread");
#endif
  return t;
}
void th_join(void *x) {
  Thread *t = x; if (t->joined) return; t->joined = true;
#ifdef _WIN32
  WaitForSingleObject(t->h, INFINITE); CloseHandle(t->h);
#else
  GC_pthread_join(t->h, NULL);
#endif
  if (t->err) mc_raise(t->err);
}
bool th_done(void *x) { return ((Thread*)x)->done != 0; }

/* locks are allocated outside the collected heap and live until freed */
typedef struct {
#ifdef _WIN32
  CRITICAL_SECTION m; CONDITION_VARIABLE c;
#else
  pthread_mutex_t m; pthread_cond_t c;
#endif
} Lock;
static void fin(void *o, void *d) { Lock *l = *(Lock**)o;
#ifdef _WIN32
  DeleteCriticalSection(&l->m);
#else
  pthread_mutex_destroy(&l->m); pthread_cond_destroy(&l->c);
#endif
  free(l); }
#define L(x) (*(Lock**)(x))
void *lk_new(void) {
  Lock *l = calloc(1, sizeof *l);
#ifdef _WIN32
  InitializeCriticalSectionAndSpinCount(&l->m, 1000); InitializeConditionVariable(&l->c);
#else
  pthread_mutexattr_t a; pthread_mutexattr_init(&a); pthread_mutexattr_settype(&a, PTHREAD_MUTEX_RECURSIVE); pthread_mutex_init(&l->m, &a); pthread_cond_init(&l->c, NULL);
#endif
  Lock **p = mc_alloc_atomic(sizeof(void*)); *p = l; GC_register_finalizer_no_order(p, fin, NULL, NULL, NULL); return p;
}
#ifdef _WIN32
void lk_lock(void *x) { EnterCriticalSection(&L(x)->m); }
void lk_unlock(void *x) { LeaveCriticalSection(&L(x)->m); }
void lk_signal(void *x) { WakeAllConditionVariable(&L(x)->c); }
bool lk_wait(void *x, f64 s) { return SleepConditionVariableCS(&L(x)->c, &L(x)->m, s < 0 ? INFINITE : (DWORD)(s * 1000)); }
#else
void lk_lock(void *x) { pthread_mutex_lock(&L(x)->m); }
void lk_unlock(void *x) { pthread_mutex_unlock(&L(x)->m); }
void lk_signal(void *x) { pthread_cond_broadcast(&L(x)->c); }
bool lk_wait(void *x, f64 s) {
  if (s < 0) return pthread_cond_wait(&L(x)->c, &L(x)->m) == 0;
  struct timespec t; clock_gettime(CLOCK_REALTIME, &t); t.tv_sec += (time_t)s; t.tv_nsec += (long)((s - (time_t)s) * 1e9); if (t.tv_nsec >= 1000000000) { t.tv_sec++; t.tv_nsec -= 1000000000; }
  return pthread_cond_timedwait(&L(x)->c, &L(x)->m, &t) == 0;
}
#endif
