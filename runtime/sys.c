/* files, time, processes, environment */
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <shellapi.h>
#include <shlobj.h>
#else
#define _GNU_SOURCE
#include <unistd.h>
#include <dirent.h>
#include <errno.h>
#include <fcntl.h>
#include <poll.h>
#include <pwd.h>
#include <signal.h>
#include <sys/stat.h>
#include <sys/time.h>
#include <sys/wait.h>
#endif
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include <gc.h>
#include "mcrt.h"

const wchar_t *mc_wide(mc_text t);
mc_text mc_from_wide(const wchar_t *w, i64 n);
#define NO(what, x_) mc_fail_kind("file", NULL, "cannot " what " '%.*s': %s", (x_).n, (x_).p, why())

#ifdef _WIN32
static const char *why(void) {
  DWORD e = GetLastError(); char *b = mc_alloc_atomic(300); wchar_t w[256];
  switch (e) {
  case ERROR_FILE_NOT_FOUND: case ERROR_PATH_NOT_FOUND: return "it does not exist";
  case ERROR_ACCESS_DENIED: return "access is denied";
  case ERROR_SHARING_VIOLATION: return "another program is using it";
  case ERROR_ALREADY_EXISTS: case ERROR_FILE_EXISTS: return "it already exists";
  }
  if (!FormatMessageW(FORMAT_MESSAGE_FROM_SYSTEM | FORMAT_MESSAGE_IGNORE_INSERTS, NULL, e, 0, w, 256, NULL)) sprintf(b, "error %lu", e);
  else { int n = WideCharToMultiByte(CP_UTF8, 0, w, -1, b, 299, NULL, NULL); while (n > 1 && (b[n - 2] == '\n' || b[n - 2] == '\r' || b[n - 2] == '.')) b[--n - 1] = 0; }
  return b;
}
/* paths over 260 characters need the \\?\ form */
static const wchar_t *wpath(mc_text p) {
  const wchar_t *w = mc_wide(p); i64 n = wcslen(w);
  if (n < 248 || wcsncmp(w, L"\\\\?\\", 4) == 0) return w;
  wchar_t *f = mc_alloc_atomic(65536); DWORD k = GetFullPathNameW(w, 32000, f + 4, NULL); if (!k || k > 32000) return w; memcpy(f, L"\\\\?\\", 8); return f;
}
#else
static const char *why(void) { switch (errno) { case ENOENT: return "it does not exist"; case EACCES: case EPERM: return "access is denied"; case EEXIST: return "it already exists"; case ENOTEMPTY: return "the folder is not empty"; } return strerror(errno); }
#endif

mc_bytes *fs_read(mc_text path) {
#ifdef _WIN32
  HANDLE h = CreateFileW(wpath(path), GENERIC_READ, FILE_SHARE_READ | FILE_SHARE_WRITE | FILE_SHARE_DELETE, NULL, OPEN_EXISTING, 0, NULL);
  if (h == INVALID_HANDLE_VALUE) NO("read", path);
  mc_bytes *b = mc_bytes_new(0); i64 cap = 0; LARGE_INTEGER z; if (GetFileSizeEx(h, &z)) cap = z.QuadPart; cap += 4096;
  b->data = mc_alloc_atomic(cap); b->cap = cap;
  for (;;) { if (b->len == b->cap) { u8 *d = mc_alloc_atomic(b->cap * 2); memcpy(d, b->data, b->len); b->data = d; b->cap *= 2; }
    DWORD got = 0; i64 want = b->cap - b->len; if (want > 1 << 28) want = 1 << 28; if (!ReadFile(h, b->data + b->len, (DWORD)want, &got, NULL) || !got) break; b->len += got; }
  CloseHandle(h); return b;
#else
  int f = open(mc_cstr(path), O_RDONLY); if (f < 0) NO("read", path);
  struct stat st; if (fstat(f, &st) == 0 && S_ISDIR(st.st_mode)) { close(f); errno = EISDIR; NO("read", path); }
  mc_bytes *b = mc_bytes_new(0); i64 cap = st.st_size + 4096; b->data = mc_alloc_atomic(cap); b->cap = cap;
  for (;;) { if (b->len == b->cap) { u8 *d = mc_alloc_atomic(b->cap * 2); memcpy(d, b->data, b->len); b->data = d; b->cap *= 2; }
    ssize_t k = read(f, b->data + b->len, b->cap - b->len); if (k < 0 && errno == EINTR) continue; if (k <= 0) break; b->len += k; }
  close(f); return b;
#endif
}
mc_text fs_read_text(mc_text path) {
  mc_bytes *b = fs_read(path); u8 *p = b->data; i64 n = b->len;
  if (n >= 3 && p[0] == 0xef && p[1] == 0xbb && p[2] == 0xbf) { p += 3; n -= 3; }
#ifdef _WIN32
  if (n >= 2 && p[0] == 0xff && p[1] == 0xfe) return mc_from_wide((wchar_t*)(p + 2), (n - 2) / 2);
#endif
  return mc_mk((char*)p, n);
}
static void write_all(mc_text path, const void *d, i64 n, bool app) {
#ifdef _WIN32
  HANDLE h = CreateFileW(wpath(path), app ? FILE_APPEND_DATA : GENERIC_WRITE, FILE_SHARE_READ, NULL, app ? OPEN_ALWAYS : CREATE_ALWAYS, FILE_ATTRIBUTE_NORMAL, NULL);
  if (h == INVALID_HANDLE_VALUE) NO("write", path);
  const char *p = d; while (n > 0) { DWORD w = 0; if (!WriteFile(h, p, n > 1 << 28 ? 1 << 28 : (DWORD)n, &w, NULL) || !w) { DWORD e = GetLastError(); CloseHandle(h); SetLastError(e); NO("write", path); } p += w; n -= w; }
  CloseHandle(h);
#else
  int f = open(mc_cstr(path), O_WRONLY | O_CREAT | (app ? O_APPEND : O_TRUNC), 0644); if (f < 0) NO("write", path);
  const char *p = d; while (n > 0) { ssize_t w = write(f, p, n); if (w < 0 && errno == EINTR) continue; if (w <= 0) { close(f); NO("write", path); } p += w; n -= w; }
  close(f);
#endif
}
void fs_write_text(mc_text path, mc_text t, bool app) { write_all(path, t.p, t.n, app); }
void fs_write(mc_text path, mc_bytes *b, bool app) { write_all(path, b->data, b->len, app); }

/* 0 missing, 1 file, 2 folder */
i64 fs_kind(mc_text path) {
#ifdef _WIN32
  DWORD a = GetFileAttributesW(wpath(path)); return a == INVALID_FILE_ATTRIBUTES ? 0 : a & FILE_ATTRIBUTE_DIRECTORY ? 2 : 1;
#else
  struct stat st; return stat(mc_cstr(path), &st) ? 0 : S_ISDIR(st.st_mode) ? 2 : 1;
#endif
}
i64 fs_size(mc_text path) {
#ifdef _WIN32
  WIN32_FILE_ATTRIBUTE_DATA d; if (!GetFileAttributesExW(wpath(path), GetFileExInfoStandard, &d)) NO("open", path); return (i64)d.nFileSizeHigh << 32 | d.nFileSizeLow;
#else
  struct stat st; if (stat(mc_cstr(path), &st)) NO("open", path); return st.st_size;
#endif
}
#ifdef _WIN32
static f64 ft(FILETIME f) { u64 v = (u64)f.dwHighDateTime << 32 | f.dwLowDateTime; return (f64)(i64)(v - 116444736000000000ull) / 1e7; }
#endif
f64 fs_modified(mc_text path) {
#ifdef _WIN32
  WIN32_FILE_ATTRIBUTE_DATA d; if (!GetFileAttributesExW(wpath(path), GetFileExInfoStandard, &d)) NO("open", path); return ft(d.ftLastWriteTime);
#else
  struct stat st; if (stat(mc_cstr(path), &st)) NO("open", path); return st.st_mtim.tv_sec + st.st_mtim.tv_nsec / 1e9;
#endif
}
void fs_delete(mc_text path) {
#ifdef _WIN32
  if (!DeleteFileW(wpath(path))) NO("delete", path);
#else
  if (unlink(mc_cstr(path))) NO("delete", path);
#endif
}
void fs_rmdir(mc_text path) {
#ifdef _WIN32
  if (!RemoveDirectoryW(wpath(path))) NO("delete the folder", path);
#else
  if (rmdir(mc_cstr(path))) NO("delete the folder", path);
#endif
}
bool fs_mkdir1(mc_text path) {
#ifdef _WIN32
  return CreateDirectoryW(wpath(path), NULL) || GetLastError() == ERROR_ALREADY_EXISTS;
#else
  return mkdir(mc_cstr(path), 0755) == 0 || errno == EEXIST;
#endif
}
void fs_mkdir(mc_text path) { if (!fs_mkdir1(path)) NO("create the folder", path); }
void fs_rename(mc_text a, mc_text b) {
#ifdef _WIN32
  if (!MoveFileExW(wpath(a), wpath(b), MOVEFILE_REPLACE_EXISTING | MOVEFILE_COPY_ALLOWED)) NO("move", a);
#else
  if (rename(mc_cstr(a), mc_cstr(b))) NO("move", a);
#endif
}
void fs_copy(mc_text a, mc_text b) {
#ifdef _WIN32
  if (!CopyFileW(wpath(a), wpath(b), FALSE)) NO("copy", a);
#else
  fs_write(b, fs_read(a), false);
#endif
}
static int cmpt(const void *a, const void *b) { return mc_text_cmp(*(mc_text*)a, *(mc_text*)b); }
L_text *fs_list(mc_text path) {
  L_text *l = L_text_new(16);
#ifdef _WIN32
  WIN32_FIND_DATAW d; HANDLE h = FindFirstFileW(wpath(mc_concat2(path, MC_LIT("\\*"))), &d); if (h == INVALID_HANDLE_VALUE) NO("list the folder", path);
  do { if (wcscmp(d.cFileName, L".") && wcscmp(d.cFileName, L"..")) L_text_add(l, mc_from_wide(d.cFileName, -1)); } while (FindNextFileW(h, &d)); FindClose(h);
#else
  DIR *d = opendir(mc_cstr(path)); if (!d) NO("list the folder", path); struct dirent *e;
  while ((e = readdir(d))) if (strcmp(e->d_name, ".") && strcmp(e->d_name, "..")) L_text_add(l, mc_cs(e->d_name)); closedir(d);
#endif
  if (l->len) qsort(l->data, l->len, sizeof(mc_text), cmpt); return l;
}
mc_text fs_absolute(mc_text path) {
#ifdef _WIN32
  wchar_t *b = mc_alloc_atomic(65536); DWORD n = GetFullPathNameW(mc_wide(path), 32000, b, NULL); return n && n < 32000 ? mc_from_wide(b, n) : path;
#else
  if (path.n && path.p[0] == '/') return path; char b[4096]; if (!getcwd(b, sizeof b)) return path; if (!path.n) return mc_cs(b); mc_text x[3] = {mc_cs(b), MC_LIT("/"), path}; return mc_concat(x, 3);
#endif
}
mc_text sys_cwd(void) {
#ifdef _WIN32
  wchar_t *b = mc_alloc_atomic(65536); return mc_from_wide(b, GetCurrentDirectoryW(32000, b));
#else
  char b[4096]; return getcwd(b, sizeof b) ? mc_cs(b) : MC_LIT(".");
#endif
}
void sys_chdir(mc_text p) {
#ifdef _WIN32
  if (!SetCurrentDirectoryW(mc_wide(p))) NO("enter the folder", p);
#else
  if (chdir(mc_cstr(p))) NO("enter the folder", p);
#endif
}
/* 0 home, 1 temp, 2 app data, 3 desktop, 4 documents, 5 downloads, 6 this program */
mc_text sys_folder(i64 w) {
#ifdef _WIN32
  wchar_t b[MAX_PATH + 1]; b[0] = 0;
  if (w == 1) { DWORD n = GetTempPathW(MAX_PATH, b); if (n > 1) n--; return mc_from_wide(b, n); }
  if (w == 6) { wchar_t *x = mc_alloc_atomic(65536); return mc_from_wide(x, GetModuleFileNameW(NULL, x, 32000)); }
  int id = w == 0 ? CSIDL_PROFILE : w == 2 ? CSIDL_APPDATA : w == 3 ? CSIDL_DESKTOPDIRECTORY : w == 4 ? CSIDL_PERSONAL : CSIDL_PROFILE;
  SHGetFolderPathW(NULL, id, NULL, 0, b); mc_text t = mc_from_wide(b, -1); return w == 5 ? mc_concat2(t, MC_LIT("\\Downloads")) : t;
#else
  if (w == 1) return MC_LIT("/tmp");
  if (w == 6) { char b[4096]; ssize_t n = readlink("/proc/self/exe", b, sizeof b); return n > 0 ? mc_mk(b, n) : MC_LIT(""); }
  const char *h = getenv("HOME"); mc_text t = mc_cs(h ? h : "/"); return w == 0 ? t : mc_concat2(t, w == 2 ? MC_LIT("/.config") : w == 3 ? MC_LIT("/Desktop") : w == 4 ? MC_LIT("/Documents") : MC_LIT("/Downloads"));
#endif
}

/* line reader */
void *fs_open(mc_text path) {
#ifdef _WIN32
  FILE *f = _wfopen(wpath(path), L"rb");
#else
  FILE *f = fopen(mc_cstr(path), "rb");
#endif
  if (!f) NO("open", path); setvbuf(f, NULL, _IOFBF, 1 << 16); return f;
}
O_text fs_next_line(void *h) {
  FILE *f = h; O_text r = {0}; mc_buf b = {0}; char t[4096]; bool any = false;
  while (fgets(t, sizeof t, f)) { any = true; size_t n = strlen(t); if (n == 0) break; if (t[n - 1] == '\n') { mc_buf_raw(&b, t, n - 1); break; } mc_buf_raw(&b, t, n); }
  if (!any) return r; if (b.n && b.p[b.n - 1] == '\r') b.n--; r.has = true; r.v = mc_mk(b.p, b.n); return r;
}
void fs_close(void *h) { fclose(h); }

/* ------------------------------------------------------------ time */
f64 sys_now(void) {
#ifdef _WIN32
  FILETIME f; GetSystemTimePreciseAsFileTime(&f); return ft(f);
#else
  struct timespec t; clock_gettime(CLOCK_REALTIME, &t); return t.tv_sec + t.tv_nsec / 1e9;
#endif
}
f64 sys_clock(void) {
#ifdef _WIN32
  static LARGE_INTEGER q; LARGE_INTEGER c; if (!q.QuadPart) QueryPerformanceFrequency(&q); QueryPerformanceCounter(&c); return (f64)c.QuadPart / q.QuadPart;
#else
  struct timespec t; clock_gettime(CLOCK_MONOTONIC, &t); return t.tv_sec + t.tv_nsec / 1e9;
#endif
}
void sys_sleep(f64 s) {
  mc_flush(); if (!(s > 0)) return;
#ifdef _WIN32
  Sleep((DWORD)(s * 1000 + 0.5));
#else
  f64 end = sys_clock() + s; for (;;) { f64 r = end - sys_clock(); if (r <= 0) break; struct timespec t = {(time_t)r, (long)((r - (time_t)r) * 1e9)}; nanosleep(&t, NULL); }
#endif
}
/* seconds east of UTC at a moment */
i64 sys_utc_offset(f64 at) {
#ifdef _WIN32
  u64 v = (u64)((at + 11644473600.0) * 1e7); FILETIME f = {(DWORD)v, (DWORD)(v >> 32)}; SYSTEMTIME u, l; if (!FileTimeToSystemTime(&f, &u) || !SystemTimeToTzSpecificLocalTime(NULL, &u, &l)) return 0;
  FILETIME g, h; SystemTimeToFileTime(&u, &h); SystemTimeToFileTime(&l, &g); return (i64)(ft(g) - ft(h) + (ft(g) >= ft(h) ? 0.5 : -0.5));
#else
  time_t t = (time_t)at; struct tm m; localtime_r(&t, &m); return m.tm_gmtoff;
#endif
}

/* ------------------------------------------------------------ environment */
O_text sys_env(mc_text k) {
  O_text r = {0};
#ifdef _WIN32
  wchar_t *b = mc_alloc_atomic(65536 * 2); SetLastError(0); DWORD n = GetEnvironmentVariableW(mc_wide(k), b, 65535); if (n || GetLastError() == 0) { r.has = true; r.v = mc_from_wide(b, n); }
#else
  char *v = getenv(mc_cstr(k)); if (v) { r.has = true; r.v = mc_cs(v); }
#endif
  return r;
}
void sys_set_env(mc_text k, mc_text v) {
#ifdef _WIN32
  SetEnvironmentVariableW(mc_wide(k), mc_wide(v));
#else
  setenv(mc_cstr(k), mc_cstr(v), 1);
#endif
}
/* 0 os, 1 computer name, 2 user name, 3 os version */
mc_text sys_info(i64 w) {
#ifdef _WIN32
  wchar_t b[256]; DWORD n = 256;
  if (w == 0) return MC_LIT("windows");
  if (w == 1) return GetComputerNameW(b, &n) ? mc_from_wide(b, n) : MC_LIT("");
  if (w == 2) return GetUserNameW(b, &n) ? mc_from_wide(b, n - 1) : MC_LIT("");
  typedef LONG (WINAPI *RV)(OSVERSIONINFOW*); OSVERSIONINFOW v = {sizeof v}; RV f = (RV)(void*)GetProcAddress(GetModuleHandleW(L"ntdll"), "RtlGetVersion"); if (f) f(&v);
  char s[80]; sprintf(s, "%lu.%lu.%lu", v.dwMajorVersion, v.dwMinorVersion, v.dwBuildNumber); return mc_cs(s);
#else
  char b[256] = ""; if (w == 0) return MC_LIT("linux"); if (w == 1) { gethostname(b, 255); return mc_cs(b); } if (w == 2) { struct passwd *p = getpwuid(getuid()); return mc_cs(p ? p->pw_name : ""); } return MC_LIT("");
#endif
}
/* 0 processors, 1 total memory, 2 free memory, 3 process id, 4 memory used by this program */
i64 sys_number(i64 w) {
#ifdef _WIN32
  if (w == 0) { SYSTEM_INFO s; GetSystemInfo(&s); return s.dwNumberOfProcessors; }
  if (w == 3) return GetCurrentProcessId();
  MEMORYSTATUSEX m = {sizeof m}; GlobalMemoryStatusEx(&m); if (w == 1) return m.ullTotalPhys; if (w == 2) return m.ullAvailPhys;
#else
  if (w == 0) return sysconf(_SC_NPROCESSORS_ONLN); if (w == 3) return getpid();
  if (w == 1) return (i64)sysconf(_SC_PHYS_PAGES) * sysconf(_SC_PAGESIZE); if (w == 2) return (i64)sysconf(_SC_AVPHYS_PAGES) * sysconf(_SC_PAGESIZE);
#endif
  return GC_get_heap_size();
}
bool sys_open(mc_text what) {
#ifdef _WIN32
  return (INT_PTR)ShellExecuteW(NULL, L"open", mc_wide(what), NULL, NULL, SW_SHOWNORMAL) > 32;
#else
  (void)what; return false;
#endif
}
O_text sys_clip_get(void) {
  O_text r = {0};
#ifdef _WIN32
  for (int i = 0; i < 20 && !OpenClipboard(NULL); i++) { if (i == 19) return r; Sleep(10); }
  HANDLE h = GetClipboardData(CF_UNICODETEXT); if (h) { wchar_t *w = GlobalLock(h); if (w) { r.has = true; r.v = mc_from_wide(w, -1); GlobalUnlock(h); } } CloseClipboard();
#endif
  return r;
}
bool sys_clip_set(mc_text t) {
#ifdef _WIN32
  const wchar_t *w = mc_wide(t); size_t n = (wcslen(w) + 1) * 2; for (int i = 0; i < 20 && !OpenClipboard(NULL); i++) { if (i == 19) return false; Sleep(10); }
  EmptyClipboard(); HGLOBAL g = GlobalAlloc(GMEM_MOVEABLE, n); memcpy(GlobalLock(g), w, n); GlobalUnlock(g); bool ok = SetClipboardData(CF_UNICODETEXT, g) != NULL; CloseClipboard(); return ok;
#else
  (void)t; return false;
#endif
}

/* ------------------------------------------------------------ processes */
#ifdef _WIN32
typedef struct { HANDLE h; const char *p; i64 n; mc_buf b; char *out; i64 on, cap; } Pump;
static DWORD WINAPI pump_in(void *x) { Pump *p = x; while (p->n > 0) { DWORD w = 0; if (!WriteFile(p->h, p->p, p->n > 65536 ? 65536 : (DWORD)p->n, &w, NULL) || !w) break; p->p += w; p->n -= w; } CloseHandle(p->h); return 0; }
static DWORD WINAPI pump_out(void *x) { Pump *p = x; for (;;) { if (p->cap - p->on < 65536) { p->cap = p->cap * 2 + 131072; p->out = realloc(p->out, p->cap); } DWORD g = 0; if (!ReadFile(p->h, p->out + p->on, 65536, &g, NULL) || !g) break; p->on += g; } CloseHandle(p->h); return 0; }
#endif
/* runs a command line and returns [exit code, output, errors] */
L_text *sys_run(mc_text cmd, mc_text input, mc_text dir) {
  mc_flush(); L_text *r = L_text_new(3);
#ifdef _WIN32
  SECURITY_ATTRIBUTES sa = {sizeof sa, NULL, TRUE}; HANDLE ir, iw, or, ow, er, ew;
  CreatePipe(&ir, &iw, &sa, 0); CreatePipe(&or, &ow, &sa, 0); CreatePipe(&er, &ew, &sa, 0);
  SetHandleInformation(iw, HANDLE_FLAG_INHERIT, 0); SetHandleInformation(or, HANDLE_FLAG_INHERIT, 0); SetHandleInformation(er, HANDLE_FLAG_INHERIT, 0);
  STARTUPINFOW si = {sizeof si}; si.dwFlags = STARTF_USESTDHANDLES | STARTF_USESHOWWINDOW; si.wShowWindow = SW_HIDE; si.hStdInput = ir; si.hStdOutput = ow; si.hStdError = ew; PROCESS_INFORMATION pi;
  wchar_t *line = (wchar_t*)mc_wide(cmd);
  BOOL ok = CreateProcessW(NULL, line, NULL, NULL, TRUE, CREATE_NO_WINDOW, NULL, dir.n ? mc_wide(dir) : NULL, &si, &pi);
  if (!ok) { mc_text x[2] = {MC_LIT("cmd.exe /c "), cmd}; ok = CreateProcessW(NULL, (wchar_t*)mc_wide(mc_concat(x, 2)), NULL, NULL, TRUE, CREATE_NO_WINDOW, NULL, dir.n ? mc_wide(dir) : NULL, &si, &pi); }
  CloseHandle(ir); CloseHandle(ow); CloseHandle(ew);
  if (!ok) { CloseHandle(iw); CloseHandle(or); CloseHandle(er); mc_fail_kind("process", NULL, "cannot run '%.*s': %s", cmd.n, cmd.p, why()); }
  Pump a = {iw, input.p, input.n}, b = {or}, c = {er}; HANDLE t[3] = {CreateThread(0, 0, pump_in, &a, 0, 0), CreateThread(0, 0, pump_out, &b, 0, 0), CreateThread(0, 0, pump_out, &c, 0, 0)};
  WaitForSingleObject(pi.hProcess, INFINITE); WaitForMultipleObjects(3, t, TRUE, INFINITE); DWORD code = 0; GetExitCodeProcess(pi.hProcess, &code);
  for (int i = 0; i < 3; i++) CloseHandle(t[i]); CloseHandle(pi.hProcess); CloseHandle(pi.hThread);
  L_text_add(r, mc_str_int((int)code)); L_text_add(r, mc_mk(b.out, b.on)); L_text_add(r, mc_mk(c.out, c.on)); free(b.out); free(c.out);
#else
  int i[2], o[2], e[2]; if (pipe(i) || pipe(o) || pipe(e)) mc_fail(NULL, "cannot create a pipe"); char *c = mc_cstr(cmd), *d = dir.n ? mc_cstr(dir) : NULL;
  pid_t p = fork(); if (p == 0) { dup2(i[0], 0); dup2(o[1], 1); dup2(e[1], 2); for (int k = 3; k < 256; k++) close(k); if (d && chdir(d)) _exit(127); execl("/bin/sh", "sh", "-c", c, (char*)0); _exit(127); }
  close(i[0]); close(o[1]); close(e[1]); mc_buf bo = {0}, be = {0}; i64 at = 0; bool in = true, oo = true, oe = true; fcntl(i[1], F_SETFL, O_NONBLOCK);
  if (!input.n) { close(i[1]); in = false; }
  while (oo || oe) { struct pollfd f[3] = {{oo ? o[0] : -1, POLLIN}, {oe ? e[0] : -1, POLLIN}, {in ? i[1] : -1, POLLOUT}}; if (poll(f, 3, -1) < 0) continue; char t[65536]; ssize_t k;
    if (f[0].revents) { k = read(o[0], t, sizeof t); if (k > 0) mc_buf_raw(&bo, t, k); else if (k == 0 || errno != EINTR) oo = false; }
    if (f[1].revents) { k = read(e[0], t, sizeof t); if (k > 0) mc_buf_raw(&be, t, k); else if (k == 0 || errno != EINTR) oe = false; }
    if (f[2].revents) { k = write(i[1], input.p + at, input.n - at); if (k > 0) at += k; if (at >= input.n || (k < 0 && errno != EAGAIN && errno != EINTR)) { close(i[1]); in = false; } } }
  if (in) close(i[1]); close(o[0]); close(e[0]); int st = 0; while (waitpid(p, &st, 0) < 0 && errno == EINTR) {}
  L_text_add(r, mc_str_int(WIFEXITED(st) ? WEXITSTATUS(st) : 128 + WTERMSIG(st))); L_text_add(r, mc_mk(bo.p, bo.n)); L_text_add(r, mc_mk(be.p, be.n));
#endif
  return r;
}
/* starts a program without waiting; returns its process id */
i64 sys_start(mc_text cmd) {
  mc_flush();
#ifdef _WIN32
  STARTUPINFOW si = {sizeof si}; PROCESS_INFORMATION pi; if (!CreateProcessW(NULL, (wchar_t*)mc_wide(cmd), NULL, NULL, FALSE, 0, NULL, NULL, &si, &pi)) mc_fail_kind("process", NULL, "cannot run '%.*s': %s", cmd.n, cmd.p, why());
  CloseHandle(pi.hProcess); CloseHandle(pi.hThread); return pi.dwProcessId;
#else
  char *c = mc_cstr(cmd); pid_t p = fork(); if (p == 0) { setsid(); execl("/bin/sh", "sh", "-c", c, (char*)0); _exit(127); } return p;
#endif
}
bool sys_kill(i64 pid) {
#ifdef _WIN32
  HANDLE h = OpenProcess(PROCESS_TERMINATE, FALSE, (DWORD)pid); if (!h) return false; bool ok = TerminateProcess(h, 1); CloseHandle(h); return ok;
#else
  return kill((pid_t)pid, SIGTERM) == 0;
#endif
}

/* ------------------------------------------------------------ console */
#ifndef _WIN32
#include <termios.h>
#include <sys/ioctl.h>
#endif
L_int *con_size(void) {
  L_int *l = L_int_new(2); i64 w = 80, h = 25;
#ifdef _WIN32
  CONSOLE_SCREEN_BUFFER_INFO b; if (GetConsoleScreenBufferInfo(GetStdHandle(STD_OUTPUT_HANDLE), &b)) { w = b.srWindow.Right - b.srWindow.Left + 1; h = b.srWindow.Bottom - b.srWindow.Top + 1; }
#else
  struct winsize s; if (ioctl(1, TIOCGWINSZ, &s) == 0 && s.ws_col) { w = s.ws_col; h = s.ws_row; }
#endif
  L_int_add(l, w); L_int_add(l, h); return l;
}
/* reads one key; special keys give names such as "up" */
mc_text con_key(void) {
  mc_flush();
#ifdef _WIN32
  HANDLE h = GetStdHandle(STD_INPUT_HANDLE); INPUT_RECORD r; DWORD n;
  while (ReadConsoleInputW(h, &r, 1, &n)) { if (r.EventType != KEY_EVENT || !r.Event.KeyEvent.bKeyDown) continue; WORD v = r.Event.KeyEvent.wVirtualKeyCode; wchar_t c = r.Event.KeyEvent.uChar.UnicodeChar;
    switch (v) { case VK_UP: return MC_LIT("up"); case VK_DOWN: return MC_LIT("down"); case VK_LEFT: return MC_LIT("left"); case VK_RIGHT: return MC_LIT("right"); case VK_RETURN: return MC_LIT("enter"); case VK_ESCAPE: return MC_LIT("escape"); case VK_BACK: return MC_LIT("backspace"); case VK_TAB: return MC_LIT("tab"); case VK_DELETE: return MC_LIT("delete"); case VK_HOME: return MC_LIT("home"); case VK_END: return MC_LIT("end"); }
    if (c == 3) mc_exit(130); if (c >= 32) return mc_from_wide(&c, 1); }
  return MC_LIT("");
#else
  struct termios o, t; bool raw = tcgetattr(0, &o) == 0; if (raw) { t = o; t.c_lflag &= ~(ICANON | ECHO); tcsetattr(0, TCSANOW, &t); } char b[8]; ssize_t n = read(0, b, 8); if (raw) tcsetattr(0, TCSANOW, &o);
  if (n <= 0) return MC_LIT(""); if (n == 1) switch (b[0]) { case '\n': case '\r': return MC_LIT("enter"); case 27: return MC_LIT("escape"); case 127: return MC_LIT("backspace"); case '\t': return MC_LIT("tab"); }
  if (n >= 3 && b[0] == 27) switch (b[2]) { case 'A': return MC_LIT("up"); case 'B': return MC_LIT("down"); case 'C': return MC_LIT("right"); case 'D': return MC_LIT("left"); } return mc_mk(b, n);
#endif
}
bool con_is_terminal(void) {
#ifdef _WIN32
  DWORD m; return GetConsoleMode(GetStdHandle(STD_OUTPUT_HANDLE), &m) != 0;
#else
  return isatty(1);
#endif
}
/* reads a line without showing it */
mc_text con_secret(void) {
  O_text mc_read_line(void); mc_flush(); O_text r;
#ifdef _WIN32
  HANDLE h = GetStdHandle(STD_INPUT_HANDLE); DWORD m; bool c = GetConsoleMode(h, &m); if (c) SetConsoleMode(h, m & ~ENABLE_ECHO_INPUT); r = mc_read_line(); if (c) { SetConsoleMode(h, m); mc_write(MC_LIT("\n")); }
#else
  struct termios o, t; bool raw = tcgetattr(0, &o) == 0; if (raw) { t = o; t.c_lflag &= ~ECHO; tcsetattr(0, TCSANOW, &t); } r = mc_read_line(); if (raw) { tcsetattr(0, TCSANOW, &o); mc_write(MC_LIT("\n")); }
#endif
  return r.has ? r.v : MC_LIT("");
}
/* shorter waiting times for games */
void sys_fine_timer(void) {
#ifdef _WIN32
  HMODULE m = LoadLibraryW(L"winmm.dll"); UINT (WINAPI *f)(UINT) = m ? (void*)GetProcAddress(m, "timeBeginPeriod") : NULL; if (f) f(1);
#endif
}
