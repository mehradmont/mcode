/* Programs for Microsoft Windows run on Mcode OS with this small library inside of them.
   It has the names that those programs look for and hands nearly everything over to the
   kernel, which is written in Mcode (os/programs). */
#define _KERNEL32_
#define _USER32_
#define _GDI32_
#define _ADVAPI32_
#define _SHELL32_
#define _COMCTL32_
#define _COMDLG32_
#define _WINMM_
#define _NTSYSTEM_
#define UNICODE
#define _WIN32_WINNT 0x0A00
#define WIN32_LEAN_AND_MEAN
#define _INC_STDIO_S
#include <windows.h>
typedef LONG NTSTATUS;
typedef unsigned long long u64; typedef long long i64; typedef unsigned int u32; typedef int i32; typedef unsigned short u16; typedef unsigned char u8; typedef double f64;
typedef wchar_t W;
static inline u64 sys_(u64 n, u64 *a) { u64 r; __asm__ volatile("syscall" : "=a"(r) : "a"(n), "d"(a) : "rcx", "r11", "memory"); return r; }
#define SYS(n, ...) sys_(n, (u64[]){__VA_ARGS__, 0})
#define P(x) ((u64)(x))
enum { S_EXIT = 1, S_THREAD_END, S_ALLOC, S_FREE, S_PROTECT, S_QUERY, S_THREAD, S_WAIT, S_OBJECT, S_SIGNAL, S_CLOSE, S_DUP, S_OPEN, S_READ, S_WRITE, S_SEEK, S_STAT, S_SETEND, S_PATHOP, S_FIND, S_TIME, S_SLEEP, S_CONSOLE, S_SUSPEND, S_RESUME, S_GETCONTEXT, S_SETCONTEXT, S_LOAD, S_MODULE, S_MODNAME, S_PROCESS, S_LOG, S_FULLPATH, S_CHDIR, S_INFO, S_THREADINFO, S_CODE, S_RANDOM, S_HANDLER, S_NAME,
  S_MISSING = 99, U_CLASS = 100, U_CREATE, U_DESTROY, U_GET, U_SET, U_MOVE, U_SHOW, U_TEXT, U_GETTEXT, U_MESSAGE, U_POST, U_QUIT, U_INVALID, U_BEGIN, U_END, U_CONTROL, U_TIMER, U_FOCUS, U_CAPTURE, U_RECT, U_BOX, U_KEY, U_CURSOR, U_CLIP, U_MENU, U_RELATIVE, U_FILE, U_COLOR, U_METRIC, U_KIDS, U_SHAPE, U_ENABLE, U_AT, U_POPUP, U_SCROLL,
  G_DC = 150, G_FREE, G_OBJECT, G_SELECT, G_DELETE, G_SET, G_FILL, G_SHAPE, G_TEXT, G_MEASURE, G_BLIT, G_DIB, G_GETDIB, G_PIXEL, G_METRICS, G_CLIP, G_INFO, G_PATTERN, G_DRAWTEXT };
static inline u64 gs(u32 o) { u64 r; __asm__("mov %%gs:(%1),%0" : "=r"(r) : "r"((u64)o)); return r; }
static inline u8 *teb(void) { return (u8*)gs(0x30); }
#define LAST(e) (*(u32*)(teb() + 0x68) = (u32)(e))
/* a result below zero is an error of Windows with the sign changed */
static inline BOOL ok(u64 r) { if ((i64)r < 0) { LAST(-(i64)r); return FALSE; } return TRUE; }
#ifndef _INC_STDLIB
void *malloc(size_t); void *calloc(size_t, size_t); void *realloc(void*, size_t); void free(void*); void *memcpy(void*, const void*, size_t); void *memmove(void*, const void*, size_t); void *memset(void*, int, size_t); size_t strlen(const char*); size_t wcslen(const W*); int strcmp(const char*, const char*);
#else
void *malloc(unsigned long long); void *calloc(unsigned long long, unsigned long long); void *realloc(void*, unsigned long long); void free(void*); unsigned long long _msize(void*); unsigned long long wcslen(const unsigned short*); unsigned long long strlen(const char*);
#endif
W *widen(const char *s, W *b); /* UTF-8 to UTF-16 */
#define WS(s) ((s) == NULL ? NULL : IS_INTRESOURCE(s) ? (W*)(s) : widen((const char*)(s), __builtin_alloca(strlen((const char*)(s)) * 2 + 2)))
int narrow(const W *w, char *b, int cap); /* length without the zero */
