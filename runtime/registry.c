/* Windows registry */
#include <string.h>
#include "mcrt.h"
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
const wchar_t *mc_wide(mc_text t);
mc_text mc_from_wide(const wchar_t *w, i64 n);
static HKEY root(mc_text p, const wchar_t **rest) {
  const wchar_t *w = mc_wide(p); struct { const wchar_t *n; HKEY k; } r[] = {{L"HKCU", HKEY_CURRENT_USER}, {L"HKLM", HKEY_LOCAL_MACHINE}, {L"HKCR", HKEY_CLASSES_ROOT}, {L"HKU", HKEY_USERS}, {L"HKEY_CURRENT_USER", HKEY_CURRENT_USER}, {L"HKEY_LOCAL_MACHINE", HKEY_LOCAL_MACHINE}, {L"HKEY_CLASSES_ROOT", HKEY_CLASSES_ROOT}};
  for (int i = 0; i < 7; i++) { size_t n = wcslen(r[i].n); if (!_wcsnicmp(w, r[i].n, n) && (w[n] == L'\\' || !w[n])) { *rest = w[n] ? w + n + 1 : w + n; return r[i].k; } }
  mc_fail_kind("registry", NULL, "'%.*s' must start with HKCU, HKLM or HKCR", p.n, p.p);
}
mc_any reg_get(mc_text path, mc_text name) {
  const wchar_t *sub; HKEY r = root(path, &sub), k; if (RegOpenKeyExW(r, sub, 0, KEY_READ, &k)) return mc_any_none(); DWORD t = 0, n = 0; mc_any v = mc_any_none(); const wchar_t *nm = mc_wide(name);
  if (!RegQueryValueExW(k, nm, NULL, &t, NULL, &n)) { u8 *b = mc_alloc_atomic(n + 8); memset(b, 0, n + 8); if (!RegQueryValueExW(k, nm, NULL, &t, b, &n)) { if (t == REG_DWORD) v = mc_any_int(*(DWORD*)b); else if (t == REG_QWORD) v = mc_any_int(*(i64*)b); else if (t == REG_SZ || t == REG_EXPAND_SZ) v = mc_any_text(mc_from_wide((wchar_t*)b, -1)); else if (t == REG_MULTI_SZ) { L_any *l = L_any_new(4); for (wchar_t *w = (wchar_t*)b; *w; w += wcslen(w) + 1) L_any_add(l, mc_any_text(mc_from_wide(w, -1))); v = mc_any_list(l); } else { mc_bytes *o = mc_bytes_new(n); memcpy(o->data, b, n); v = mc_any_bytes(o); } } }
  RegCloseKey(k); return v;
}
void reg_set(mc_text path, mc_text name, mc_any v) {
  const wchar_t *sub; HKEY r = root(path, &sub), k; LONG e = RegCreateKeyExW(r, sub, 0, NULL, 0, KEY_WRITE, NULL, &k, NULL); if (e) mc_fail_kind("registry", NULL, "cannot write to '%.*s'%s", path.n, path.p, e == ERROR_ACCESS_DENIED ? ": access is denied" : "");
  const wchar_t *nm = mc_wide(name); if (v.tag == MC_INT && v.i >= 0 && v.i <= 0xffffffffLL) { DWORD d = (DWORD)v.i; e = RegSetValueExW(k, nm, 0, REG_DWORD, (BYTE*)&d, 4); } else if (v.tag == MC_INT) e = RegSetValueExW(k, nm, 0, REG_QWORD, (BYTE*)&v.i, 8); else { const wchar_t *w = mc_wide(mc_str_any(v)); e = RegSetValueExW(k, nm, 0, REG_SZ, (BYTE*)w, (DWORD)(wcslen(w) + 1) * 2); }
  RegCloseKey(k); if (e) mc_fail_kind("registry", NULL, "cannot write to '%.*s'", path.n, path.p);
}
bool reg_delete(mc_text path, mc_text name, bool whole) { const wchar_t *sub; HKEY r = root(path, &sub), k; if (whole) { if (!*sub || !wcschr(sub, L'\\')) mc_fail_kind("registry", NULL, "'%.*s' is too important to delete", path.n, path.p); return RegDeleteTreeW(r, sub) == 0; } if (RegOpenKeyExW(r, sub, 0, KEY_WRITE, &k)) return false; bool ok = RegDeleteValueW(k, mc_wide(name)) == 0; RegCloseKey(k); return ok; }
L_text *reg_keys(mc_text path) { L_text *l = L_text_new(8); const wchar_t *sub; HKEY r = root(path, &sub), k; if (RegOpenKeyExW(r, sub, 0, KEY_READ, &k)) return l; wchar_t b[260]; for (DWORD i = 0;; i++) { DWORD n = 260; if (RegEnumKeyExW(k, i, b, &n, NULL, NULL, NULL, NULL)) break; L_text_add(l, mc_from_wide(b, n)); } RegCloseKey(k); return l; }
#else
static MC_NORET void no(void) { mc_fail(NULL, "the registry exists only on Windows"); }
mc_any reg_get(mc_text path, mc_text name) { no(); }
void reg_set(mc_text path, mc_text name, mc_any v) { no(); }
bool reg_delete(mc_text path, mc_text name, bool whole) { no(); }
L_text *reg_keys(mc_text path) { no(); }
#endif
