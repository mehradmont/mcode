/* native Windows windows, controls, dialogs, pictures and sound */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <math.h>
#include "mcrt.h"
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <windowsx.h>
#include <commctrl.h>
#include <commdlg.h>
#include <shlobj.h>
#include <mmsystem.h>
#include <gc.h>
const wchar_t *mc_wide(mc_text t);
mc_text mc_from_wide(const wchar_t *w, i64 n);
void mc_print_error(mc_error *e);
void *GC_malloc_uncollectable(size_t);

/* kinds of controls */
enum { G_LABEL = 1, G_BUTTON, G_INPUT, G_AREA, G_CHECK, G_CHOICE, G_LIST, G_PROGRESS, G_SLIDER, G_CANVAS, G_TABLE, G_LINE, G_RADIO, G_PASSWORD };
/* events: 1 click, 2 change, 3 close, 4 resize, 5 timer, 6 menu, 7 key, 8 mouse move, 9 mouse down, 10 mouse up, 11 double click, 12 enter, 13 mouse wheel, 14 call from another thread */
static mc_fn handler; static bool ready; static UINT dpi = 96; static HFONT font_ui; static ATOM cls, ccls; static HINSTANCE inst; static DWORD ui_thread;
typedef struct { int kind; i64 id; mc_bytes *px; i64 pw, ph; WNDPROC old; COLORREF fg, bg; bool hfg, hbg; HBRUSH br; HFONT font; } Ctl;
static int S(f64 v) { return (int)floor(v * dpi / 96 + 0.5); }

static void fire(i64 id, i64 ev, i64 a, i64 b, mc_text t) {
  if (!handler.fn) return; mc_try tr; mc_try_push(&tr);
  if (__builtin_setjmp(tr.jb) == 0) { ((mc_unit(*)(void*, i64, i64, i64, i64, mc_text))handler.fn)(handler.env, id, ev, a, b, t); mc_try_pop(&tr); }
  else { mc_print_error(tr.err); mc_flush(); static bool showing; if (!showing && !GetConsoleWindow()) { showing = true; MessageBoxW(NULL, mc_wide(tr.err->message), L"Error", MB_ICONERROR); showing = false; } }
}
static mc_text keyname(WPARAM v) {
  switch (v) { case VK_LEFT: return MC_LIT("left"); case VK_RIGHT: return MC_LIT("right"); case VK_UP: return MC_LIT("up"); case VK_DOWN: return MC_LIT("down"); case VK_SPACE: return MC_LIT("space"); case VK_RETURN: return MC_LIT("enter"); case VK_ESCAPE: return MC_LIT("escape"); case VK_BACK: return MC_LIT("backspace"); case VK_TAB: return MC_LIT("tab"); case VK_SHIFT: return MC_LIT("shift"); case VK_CONTROL: return MC_LIT("ctrl"); case VK_MENU: return MC_LIT("alt"); case VK_DELETE: return MC_LIT("delete"); case VK_HOME: return MC_LIT("home"); case VK_END: return MC_LIT("end"); case VK_PRIOR: return MC_LIT("page up"); case VK_NEXT: return MC_LIT("page down"); case VK_INSERT: return MC_LIT("insert"); }
  char b[8]; if ((v >= '0' && v <= '9') || (v >= 'A' && v <= 'Z')) { b[0] = v >= 'A' ? v + 32 : v; return mc_mk(b, 1); } if (v >= VK_F1 && v <= VK_F12) return mc_mk(b, sprintf(b, "f%d", (int)(v - VK_F1 + 1))); return mc_mk(b, sprintf(b, "#%d", (int)v));
}
static void paint(HWND h, Ctl *c) {
  PAINTSTRUCT ps; HDC dc = BeginPaint(h, &ps); RECT r; GetClientRect(h, &r);
  if (c && c->px && c->pw > 0 && c->ph > 0) { BITMAPV4HEADER bi; memset(&bi, 0, sizeof bi); bi.bV4Size = sizeof bi; bi.bV4Width = (LONG)c->pw; bi.bV4Height = -(LONG)c->ph; bi.bV4Planes = 1; bi.bV4BitCount = 32; bi.bV4V4Compression = BI_BITFIELDS; bi.bV4RedMask = 0xff; bi.bV4GreenMask = 0xff00; bi.bV4BlueMask = 0xff0000;
    f64 k = fmin((f64)r.right / c->pw, (f64)r.bottom / c->ph); int w = (int)(c->pw * k + 0.5), g = (int)(c->ph * k + 0.5), x = (r.right - w) / 2, y = (r.bottom - g) / 2; SetStretchBltMode(dc, w == c->pw ? COLORONCOLOR : HALFTONE); SetBrushOrgEx(dc, 0, 0, NULL); StretchDIBits(dc, x, y, w, g, 0, 0, (int)c->pw, (int)c->ph, c->px->data, (BITMAPINFO*)&bi, DIB_RGB_COLORS, SRCCOPY);
    HBRUSH b = GetStockObject(BLACK_BRUSH); RECT q; if (x > 0) { q = (RECT){0, 0, x, r.bottom}; FillRect(dc, &q, b); q = (RECT){x + w, 0, r.right, r.bottom}; FillRect(dc, &q, b); } if (y > 0) { q = (RECT){0, 0, r.right, y}; FillRect(dc, &q, b); q = (RECT){0, y + g, r.right, r.bottom}; FillRect(dc, &q, b); } }
  EndPaint(h, &ps);
}
/* mouse position in picture pixels */
static void mouse(HWND h, Ctl *c, i64 ev, LPARAM l, i64 btn) { RECT r; GetClientRect(h, &r); f64 x = GET_X_LPARAM(l), y = GET_Y_LPARAM(l); if (c->pw > 0 && c->ph > 0 && r.right > 0 && r.bottom > 0) { f64 k = fmin((f64)r.right / c->pw, (f64)r.bottom / c->ph); x = (x - (r.right - c->pw * k) / 2) / k; y = (y - (r.bottom - c->ph * k) / 2) / k; } fire(c->id, ev, (i64)floor(x), (i64)floor(y), btn == 0 ? MC_LIT("left") : btn == 1 ? MC_LIT("right") : MC_LIT("middle")); }
static LRESULT CALLBACK canvas_proc(HWND h, UINT m, WPARAM w, LPARAM l) {
  Ctl *c = (Ctl*)GetWindowLongPtrW(h, GWLP_USERDATA); if (!c) return DefWindowProcW(h, m, w, l);
  switch (m) {
  case WM_PAINT: paint(h, c); return 0; case WM_ERASEBKGND: return c->px ? 1 : DefWindowProcW(h, m, w, l);
  case WM_MOUSEMOVE: mouse(h, c, 8, l, 0); return 0; case WM_LBUTTONDOWN: SetFocus(h); SetCapture(h); mouse(h, c, 9, l, 0); return 0; case WM_LBUTTONUP: ReleaseCapture(); mouse(h, c, 10, l, 0); return 0;
  case WM_RBUTTONDOWN: SetFocus(h); mouse(h, c, 9, l, 1); return 0; case WM_RBUTTONUP: mouse(h, c, 10, l, 1); return 0; case WM_MBUTTONDOWN: mouse(h, c, 9, l, 2); return 0; case WM_MBUTTONUP: mouse(h, c, 10, l, 2); return 0;
  case WM_MOUSEWHEEL: fire(c->id, 13, GET_WHEEL_DELTA_WPARAM(w) / WHEEL_DELTA, 0, MC_LIT("")); return 0;
  case WM_KEYDOWN: case WM_SYSKEYDOWN: fire(c->id, 7, 1, !(l & 0x40000000), keyname(w)); if (m == WM_SYSKEYDOWN) break; return 0; case WM_KEYUP: case WM_SYSKEYUP: fire(c->id, 7, 0, 0, keyname(w)); if (m == WM_SYSKEYUP) break; return 0;
  case WM_GETDLGCODE: return DLGC_WANTALLKEYS;
  }
  return DefWindowProcW(h, m, w, l);
}
static LRESULT CALLBACK input_proc(HWND h, UINT m, WPARAM w, LPARAM l) {
  Ctl *c = (Ctl*)GetWindowLongPtrW(h, GWLP_USERDATA); if (m == WM_KEYDOWN && w == VK_RETURN && c->kind != G_AREA) { fire(c->id, 12, 0, 0, MC_LIT("")); return 0; } if (m == WM_CHAR && w == '\r' && c->kind != G_AREA) return 0; if (m == WM_CHAR && w == 1) { SendMessageW(h, EM_SETSEL, 0, -1); return 0; }
  return CallWindowProcW(c->old, h, m, w, l);
}
static LRESULT CALLBACK win_proc(HWND h, UINT m, WPARAM w, LPARAM l) {
  i64 id = GetWindowLongPtrW(h, GWLP_USERDATA);
  switch (m) {
  case WM_SIZE: if (w != SIZE_MINIMIZED) fire(id, 4, LOWORD(l) * 96 / dpi, HIWORD(l) * 96 / dpi, MC_LIT("")); return 0;
  case WM_CLOSE: fire(id, 3, 0, 0, MC_LIT("")); return 0;
  case WM_TIMER: fire(id, 5, w, 0, MC_LIT("")); return 0;
  case WM_COMMAND: { HWND k = (HWND)l; if (!k) { fire(id, 6, LOWORD(w), 0, MC_LIT("")); return 0; } Ctl *c = (Ctl*)GetWindowLongPtrW(k, GWLP_USERDATA); if (!c) break; int n = HIWORD(w);
    if ((c->kind == G_BUTTON || c->kind == G_LABEL) && n == BN_CLICKED) fire(c->id, 1, 0, 0, MC_LIT("")); else if ((c->kind == G_CHECK || c->kind == G_RADIO) && n == BN_CLICKED) fire(c->id, 2, 0, 0, MC_LIT("")); else if ((c->kind == G_INPUT || c->kind == G_AREA || c->kind == G_PASSWORD) && n == EN_CHANGE) fire(c->id, 2, 0, 0, MC_LIT("")); else if (c->kind == G_CHOICE && n == CBN_SELCHANGE) fire(c->id, 2, 0, 0, MC_LIT("")); else if (c->kind == G_LIST && n == LBN_SELCHANGE) fire(c->id, 2, 0, 0, MC_LIT("")); else if (c->kind == G_LIST && n == LBN_DBLCLK) fire(c->id, 11, 0, 0, MC_LIT("")); return 0; }
  case WM_HSCROLL: { Ctl *c = l ? (Ctl*)GetWindowLongPtrW((HWND)l, GWLP_USERDATA) : NULL; if (c) fire(c->id, 2, 0, 0, MC_LIT("")); return 0; }
  case WM_NOTIFY: { NMHDR *n = (NMHDR*)l; Ctl *c = (Ctl*)GetWindowLongPtrW(n->hwndFrom, GWLP_USERDATA); if (c && c->kind == G_TABLE) { if (n->code == LVN_ITEMCHANGED && (((NMLISTVIEW*)l)->uNewState & LVIS_SELECTED)) fire(c->id, 2, 0, 0, MC_LIT("")); if (n->code == NM_DBLCLK) fire(c->id, 11, 0, 0, MC_LIT("")); if (n->code == LVN_COLUMNCLICK) fire(c->id, 1, ((NMLISTVIEW*)l)->iSubItem, 0, MC_LIT("")); } break; }
  case WM_CTLCOLORSTATIC: case WM_CTLCOLOREDIT: case WM_CTLCOLORBTN: case WM_CTLCOLORLISTBOX: { Ctl *c = (Ctl*)GetWindowLongPtrW((HWND)l, GWLP_USERDATA); LRESULT d = DefWindowProcW(h, m, w, l); bool flat = c && (c->kind == G_LABEL || c->kind == G_CHECK || c->kind == G_RADIO || c->kind == G_SLIDER); if (flat) { SetBkMode((HDC)w, TRANSPARENT); d = (LRESULT)GetClassLongPtrW(h, GCLP_HBRBACKGROUND); } if (c && c->hfg) SetTextColor((HDC)w, c->fg); if (c && c->hbg) { SetBkColor((HDC)w, c->bg); d = (LRESULT)c->br; } return d; }
  case WM_APP + 1: { mc_fn *f = (mc_fn*)l; mc_fn g = *f; GC_free(f); mc_try tr; mc_try_push(&tr); if (__builtin_setjmp(tr.jb) == 0) { ((mc_unit(*)(void*))g.fn)(g.env); mc_try_pop(&tr); } else mc_print_error(tr.err); return 0; }
  case WM_KEYDOWN: fire(id, 7, 1, !(l & 0x40000000), keyname(w)); return 0; case WM_KEYUP: fire(id, 7, 0, 0, keyname(w)); return 0;
  case WM_GETMINMAXINFO: { MINMAXINFO *i = (MINMAXINFO*)l; i->ptMinTrackSize.x = S(200); i->ptMinTrackSize.y = S(120); return 0; }
  }
  return DefWindowProcW(h, m, w, l);
}
static void setup(void) {
  if (ready) return; ready = true; inst = GetModuleHandleW(NULL); ui_thread = GetCurrentThreadId();
  HMODULE u = GetModuleHandleW(L"user32"); BOOL (WINAPI *aw)(HANDLE) = (void*)GetProcAddress(u, "SetProcessDpiAwarenessContext"); if (!aw || !aw((HANDLE)-2)) SetProcessDPIAware(); HDC d = GetDC(NULL); dpi = GetDeviceCaps(d, LOGPIXELSX); ReleaseDC(NULL, d); if (!dpi) dpi = 96;
  INITCOMMONCONTROLSEX ic = {sizeof ic, ICC_STANDARD_CLASSES | ICC_BAR_CLASSES | ICC_PROGRESS_CLASS | ICC_LISTVIEW_CLASSES}; InitCommonControlsEx(&ic); CoInitializeEx(NULL, COINIT_APARTMENTTHREADED);
  font_ui = CreateFontW(-S(14), 0, 0, 0, FW_NORMAL, 0, 0, 0, DEFAULT_CHARSET, 0, 0, CLEARTYPE_QUALITY, 0, L"Segoe UI");
  HICON ico = LoadIconW(inst, MAKEINTRESOURCEW(1)); if (!ico) ico = LoadIconW(NULL, (LPCWSTR)IDI_APPLICATION);
  WNDCLASSEXW c = {sizeof c}; c.style = CS_HREDRAW | CS_VREDRAW; c.lpfnWndProc = win_proc; c.hInstance = inst; c.hIcon = c.hIconSm = ico; c.hCursor = LoadCursorW(NULL, (LPCWSTR)IDC_ARROW); c.hbrBackground = CreateSolidBrush(RGB(250, 250, 252)); c.lpszClassName = L"McodeWindow"; cls = RegisterClassExW(&c);
  c.style = CS_DBLCLKS; c.lpfnWndProc = canvas_proc; c.hbrBackground = GetStockObject(WHITE_BRUSH); c.lpszClassName = L"McodeCanvas"; ccls = RegisterClassExW(&c);
}
void ui_handler(mc_fn f) { static bool r; if (!r) { r = true; GC_add_roots(&handler, &handler + 1); } handler = f; setup(); }
void *ui_window(i64 id, mc_text title, i64 w, i64 h, bool fixed, bool shown) {
  setup(); DWORD st = fixed ? WS_OVERLAPPED | WS_CAPTION | WS_SYSMENU | WS_MINIMIZEBOX | WS_CLIPCHILDREN : WS_OVERLAPPEDWINDOW | WS_CLIPCHILDREN; RECT r = {0, 0, S(w), S(h)}; AdjustWindowRectEx(&r, st, FALSE, 0); int W = r.right - r.left, H = r.bottom - r.top; RECT a; SystemParametersInfoW(SPI_GETWORKAREA, 0, &a, 0); int x = a.left + (a.right - a.left - W) / 2, y = a.top + (a.bottom - a.top - H) / 2;
  HWND q = CreateWindowExW(0, L"McodeWindow", mc_wide(title), st, x < 0 ? 0 : x, y < 0 ? 0 : y, W, H, NULL, NULL, inst, NULL); if (!q) mc_fail(NULL, "the window could not be created"); SetWindowLongPtrW(q, GWLP_USERDATA, id); if (shown) { ShowWindow(q, SW_SHOWNORMAL); UpdateWindow(q); } return q;
}
void ui_show(void *w, bool on) { ShowWindow(w, on ? SW_SHOW : SW_HIDE); if (on) SetForegroundWindow(w); }
void ui_background(void *w, i64 rgb) { SetClassLongPtrW(w, GCLP_HBRBACKGROUND, (LONG_PTR)CreateSolidBrush(RGB(rgb >> 16 & 255, rgb >> 8 & 255, rgb & 255))); InvalidateRect(w, NULL, TRUE); }
void *ui_control(void *win, i64 id, i64 kind, mc_text t, bool rtl) {
  const wchar_t *k = L"STATIC"; DWORD s = WS_CHILD | WS_VISIBLE, x = rtl ? WS_EX_RTLREADING | WS_EX_RIGHT : 0;
  if (rtl && (kind == G_CHOICE || kind == G_LIST || kind == G_PROGRESS || kind == G_SLIDER || kind == G_TABLE)) x = WS_EX_LAYOUTRTL;
  switch (kind) { case G_LABEL: s |= SS_NOTIFY | SS_NOPREFIX; break; case G_BUTTON: k = L"BUTTON"; s |= WS_TABSTOP; break; case G_INPUT: case G_PASSWORD: k = L"EDIT"; s |= WS_TABSTOP | ES_AUTOHSCROLL | (kind == G_PASSWORD ? ES_PASSWORD : 0); x |= WS_EX_CLIENTEDGE; break; case G_AREA: k = L"EDIT"; s |= WS_TABSTOP | ES_MULTILINE | ES_AUTOVSCROLL | ES_WANTRETURN | WS_VSCROLL; x |= WS_EX_CLIENTEDGE; break; case G_CHECK: k = L"BUTTON"; s |= WS_TABSTOP | BS_AUTOCHECKBOX; break; case G_RADIO: k = L"BUTTON"; s |= WS_TABSTOP | BS_AUTORADIOBUTTON; break; case G_CHOICE: k = L"COMBOBOX"; s |= WS_TABSTOP | CBS_DROPDOWNLIST | WS_VSCROLL; break; case G_LIST: k = L"LISTBOX"; s |= WS_TABSTOP | LBS_NOTIFY | WS_VSCROLL | LBS_NOINTEGRALHEIGHT; x |= WS_EX_CLIENTEDGE; break; case G_PROGRESS: k = PROGRESS_CLASSW; break; case G_SLIDER: k = TRACKBAR_CLASSW; s |= WS_TABSTOP | TBS_NOTICKS | TBS_HORZ; break; case G_CANVAS: k = L"McodeCanvas"; s |= WS_TABSTOP; x = 0; break; case G_TABLE: k = WC_LISTVIEWW; s |= WS_TABSTOP | LVS_REPORT | LVS_SHOWSELALWAYS; x |= WS_EX_CLIENTEDGE; break; case G_LINE: s |= SS_ETCHEDHORZ; break; }
  HWND h = CreateWindowExW(x, k, mc_wide(t), s, 0, 0, 10, 10, win, NULL, inst, NULL); if (!h) mc_fail(NULL, "the control could not be created");
  Ctl *c = GC_malloc_uncollectable(sizeof *c); memset(c, 0, sizeof *c); c->kind = (int)kind; c->id = id; SetWindowLongPtrW(h, GWLP_USERDATA, (LONG_PTR)c); SendMessageW(h, WM_SETFONT, (WPARAM)font_ui, TRUE);
  if (kind == G_INPUT || kind == G_AREA || kind == G_PASSWORD) { c->old = (WNDPROC)SetWindowLongPtrW(h, GWLP_WNDPROC, (LONG_PTR)input_proc); SendMessageW(h, EM_SETLIMITTEXT, 0, 0); } if (kind == G_TABLE) SendMessageW(h, LVM_SETEXTENDEDLISTVIEWSTYLE, 0, LVS_EX_FULLROWSELECT | LVS_EX_GRIDLINES | (rtl ? 0 : LVS_EX_DOUBLEBUFFER)); if (kind == G_PROGRESS) SendMessageW(h, PBM_SETRANGE32, 0, 1000); if (kind == G_SLIDER) SendMessageW(h, TBM_SETRANGEMAX, TRUE, 10000);
  return h;
}
static Ctl *C(void *h) { return (Ctl*)GetWindowLongPtrW(h, GWLP_USERDATA); }
void ui_place(void *h, f64 x, f64 y, f64 w, f64 g) { Ctl *c = C(h); if (c && c->kind == G_CHOICE) g = 300; MoveWindow(h, S(x), S(y), S(x + w) - S(x), S(y + g) - S(y), TRUE); }
void ui_set_text(void *h, mc_text t) { mc_text s = t; if (memchr(t.p, '\n', t.n) && C(h)) { mc_buf b = {0}; for (i64 i = 0; i < t.n; i++) { if (t.p[i] == '\n' && (i == 0 || t.p[i - 1] != '\r')) mc_buf_ch(&b, '\r'); mc_buf_ch(&b, t.p[i]); } s = mc_buf_done(&b); } SetWindowTextW(h, mc_wide(s)); }
void ui_set_title(void *h, mc_text t) { SetWindowTextW(h, mc_wide(t)); }
mc_text ui_get_text(void *h) { int n = GetWindowTextLengthW(h); wchar_t *w = mc_alloc_atomic((n + 2) * 2); n = GetWindowTextW(h, w, n + 1); int o = 0; for (int i = 0; i < n; i++) if (w[i] != '\r') w[o++] = w[i]; return mc_from_wide(w, o); }
/* preferred size in 96 dpi units */
L_float *ui_measure(void *h, f64 width) { Ctl *c = C(h); HDC d = GetDC(h); HFONT f = c->font ? c->font : font_ui; HGDIOBJ o = SelectObject(d, f); int n = GetWindowTextLengthW(h); wchar_t *w = mc_alloc_atomic((n + 2) * 2); n = GetWindowTextW(h, w, n + 1); RECT r = {0, 0, width > 0 ? S(width) : 100000, 0}; if (n == 0) { w[0] = 'X'; n = 1; } DrawTextW(d, w, n, &r, DT_CALCRECT | DT_NOPREFIX | (width > 0 ? DT_WORDBREAK : 0)); SelectObject(d, o); ReleaseDC(h, d); L_float *l = L_float_new(2); L_float_add(l, ceil(r.right * 96.0 / dpi) + 1); L_float_add(l, ceil(r.bottom * 96.0 / dpi)); return l; }
void ui_font(void *h, mc_text name, f64 size, bool bold, bool italic) { Ctl *c = C(h); HFONT f = CreateFontW(-S(size), 0, 0, 0, bold ? FW_SEMIBOLD : FW_NORMAL, italic, 0, 0, DEFAULT_CHARSET, 0, 0, CLEARTYPE_QUALITY, 0, name.n ? mc_wide(name) : L"Segoe UI"); c->font = f; SendMessageW(h, WM_SETFONT, (WPARAM)f, TRUE); }
void ui_color(void *h, i64 fg, i64 bg) { Ctl *c = C(h); if (fg >= 0) { c->hfg = true; c->fg = RGB(fg >> 16 & 255, fg >> 8 & 255, fg & 255); } if (bg >= 0) { c->hbg = true; c->bg = RGB(bg >> 16 & 255, bg >> 8 & 255, bg & 255); c->br = CreateSolidBrush(c->bg); } InvalidateRect(h, NULL, TRUE); }
void ui_enable(void *h, bool on) { EnableWindow(h, on); } void ui_visible(void *h, bool on) { ShowWindow(h, on ? SW_SHOW : SW_HIDE); } void ui_focus(void *h) { SetFocus(h); } void ui_destroy(void *h) { DestroyWindow(h); }
i64 ui_get(void *h) { switch (C(h)->kind) { case G_CHECK: case G_RADIO: return SendMessageW(h, BM_GETCHECK, 0, 0) == BST_CHECKED; case G_CHOICE: return SendMessageW(h, CB_GETCURSEL, 0, 0); case G_LIST: return SendMessageW(h, LB_GETCURSEL, 0, 0); case G_SLIDER: return SendMessageW(h, TBM_GETPOS, 0, 0); case G_PROGRESS: return SendMessageW(h, PBM_GETPOS, 0, 0); case G_TABLE: return SendMessageW(h, LVM_GETNEXTITEM, -1, LVNI_SELECTED); } return 0; }
void ui_set(void *h, i64 v) { switch (C(h)->kind) { case G_CHECK: case G_RADIO: SendMessageW(h, BM_SETCHECK, v ? BST_CHECKED : BST_UNCHECKED, 0); break; case G_CHOICE: SendMessageW(h, CB_SETCURSEL, v, 0); break; case G_LIST: SendMessageW(h, LB_SETCURSEL, v, 0); break; case G_SLIDER: SendMessageW(h, TBM_SETPOS, TRUE, v); break; case G_PROGRESS: SendMessageW(h, PBM_SETPOS, v, 0); break; case G_TABLE: { LVITEMW i = {0}; i.stateMask = LVIS_SELECTED | LVIS_FOCUSED; SendMessageW(h, LVM_SETITEMSTATE, -1, (LPARAM)&i); if (v >= 0) { i.state = i.stateMask; SendMessageW(h, LVM_SETITEMSTATE, v, (LPARAM)&i); SendMessageW(h, LVM_ENSUREVISIBLE, v, FALSE); } break; } } }
void ui_items(void *h, L_text *l) { bool cb = C(h)->kind == G_CHOICE; SendMessageW(h, WM_SETREDRAW, FALSE, 0); SendMessageW(h, cb ? CB_RESETCONTENT : LB_RESETCONTENT, 0, 0); for (i64 i = 0; i < l->len; i++) SendMessageW(h, cb ? CB_ADDSTRING : LB_ADDSTRING, 0, (LPARAM)mc_wide(l->data[i])); SendMessageW(h, WM_SETREDRAW, TRUE, 0); InvalidateRect(h, NULL, TRUE); }
void ui_columns(void *h, L_text *l, i64 width) { while (SendMessageW(h, LVM_DELETECOLUMN, 0, 0)) {} for (i64 i = 0; i < l->len; i++) { LVCOLUMNW c = {LVCF_TEXT | LVCF_WIDTH}; c.pszText = (wchar_t*)mc_wide(l->data[i]); c.cx = S(width); SendMessageW(h, LVM_INSERTCOLUMNW, i, (LPARAM)&c); } }
void ui_clear_rows(void *h) { SendMessageW(h, LVM_DELETEALLITEMS, 0, 0); }
void ui_row(void *h, L_text *l) { LVITEMW i = {LVIF_TEXT}; i.iItem = 0x7fffffff; i.pszText = (wchar_t*)(l->len ? mc_wide(l->data[0]) : L""); i.iItem = (int)SendMessageW(h, LVM_INSERTITEMW, 0, (LPARAM)&i); for (i64 k = 1; k < l->len; k++) { LVITEMW j = {0}; j.iSubItem = (int)k; j.pszText = (wchar_t*)mc_wide(l->data[k]); SendMessageW(h, LVM_SETITEMTEXTW, i.iItem, (LPARAM)&j); } }
void ui_fit_columns(void *h, i64 n) { if (n < 1) return; int *w = mc_alloc_atomic(n * sizeof(int)), sum = 0; RECT r; GetClientRect(h, &r); SendMessageW(h, WM_SETREDRAW, FALSE, 0); for (i64 i = 0; i < n; i++) { SendMessageW(h, LVM_SETCOLUMNWIDTH, i, LVSCW_AUTOSIZE); int a = (int)SendMessageW(h, LVM_GETCOLUMNWIDTH, i, 0); LVCOLUMNW c = {LVCF_TEXT}; wchar_t b[200]; c.pszText = b; c.cchTextMax = 200; b[0] = 0; SendMessageW(h, LVM_GETCOLUMNW, i, (LPARAM)&c); int t = (int)SendMessageW(h, LVM_GETSTRINGWIDTHW, 0, (LPARAM)b); w[i] = (a > t ? a : t) + S(18); sum += w[i]; } int extra = r.right - sum; for (i64 i = 0; i < n; i++) SendMessageW(h, LVM_SETCOLUMNWIDTH, i, w[i] + (extra > 0 ? (int)((i64)extra * w[i] / sum) : 0)); SendMessageW(h, WM_SETREDRAW, TRUE, 0); InvalidateRect(h, NULL, TRUE); }
void ui_picture(void *h, mc_bytes *px, i64 w, i64 g) { Ctl *c = C(h); if (px->len < w * g * 4) mc_fail(NULL, "the picture has a wrong size"); c->px = px; c->pw = w; c->ph = g; InvalidateRect(h, NULL, FALSE); }
void ui_redraw(void *h) { InvalidateRect(h, NULL, FALSE); UpdateWindow(h); }
void ui_timer(void *w, i64 id, i64 ms) { if (ms > 0) SetTimer(w, id, (UINT)ms, NULL); else KillTimer(w, id); }
/* menu: lines "Title", "\tItem" with ids counted from 1; "\t-" is a line */
void ui_menu(void *w, L_text *l) { HMENU bar = CreateMenu(), m = NULL; for (i64 i = 0; i < l->len; i++) { mc_text t = l->data[i]; if (t.n && t.p[0] == '\t') { if (!m) continue; if (t.n == 2 && t.p[1] == '-') AppendMenuW(m, MF_SEPARATOR, 0, NULL); else { mc_text s = mc_mk(t.p + 1, t.n - 1); AppendMenuW(m, MF_STRING, i + 1, mc_wide(s)); } } else { m = CreatePopupMenu(); AppendMenuW(bar, MF_POPUP, (UINT_PTR)m, mc_wide(t)); } } SetMenu(w, bar); }
void ui_loop(void) { MSG m; mc_flush(); while (GetMessageW(&m, NULL, 0, 0) > 0) { HWND r = GetAncestor(m.hwnd, GA_ROOT); wchar_t c[32] = L""; GetClassNameW(m.hwnd, c, 32); bool tab = m.message == WM_KEYDOWN && m.wParam == VK_TAB && wcscmp(c, L"McodeCanvas"); if (tab && r && IsDialogMessageW(r, &m)) continue; TranslateMessage(&m); DispatchMessageW(&m); mc_flush(); } }
/* handles waiting messages; false when the program should end */
bool ui_step(void) { MSG m; while (PeekMessageW(&m, NULL, 0, 0, PM_REMOVE)) { if (m.message == WM_QUIT) return false; TranslateMessage(&m); DispatchMessageW(&m); } return true; }
void ui_quit(void) { PostQuitMessage(0); }
void ui_call(void *w, mc_fn f) { mc_fn *p = GC_malloc_uncollectable(sizeof *p); *p = f; PostMessageW(w, WM_APP + 1, 0, (LPARAM)p); }
L_int *ui_size(void *w) { RECT r; GetClientRect(w, &r); L_int *l = L_int_new(2); L_int_add(l, r.right * 96 / dpi); L_int_add(l, r.bottom * 96 / dpi); return l; }
/* 0 info, 1 yes/no, 2 error, 3 warning; true = yes or ok */
bool ui_message(void *w, mc_text title, mc_text msg, i64 kind) { UINT f = kind == 1 ? MB_YESNO | MB_ICONQUESTION : kind == 2 ? MB_ICONERROR : kind == 3 ? MB_ICONWARNING : MB_ICONINFORMATION; int r = MessageBoxW(w ? w : GetActiveWindow(), mc_wide(msg), mc_wide(title), f); return r == IDYES || r == IDOK; }
/* filter: "Pictures|*.png;*.jpg|All|*.*" */
O_text ui_file(void *w, bool save, mc_text title, mc_text filter, mc_text name) { setup(); wchar_t *b = mc_alloc_atomic(65536); wcsncpy(b, mc_wide(name), 32000); wchar_t *f = (wchar_t*)mc_wide(mc_concat2(filter, MC_LIT("||"))); for (wchar_t *p = f; *p; p++) if (*p == '|') *p = 0; OPENFILENAMEW o = {sizeof o}; o.hwndOwner = w ? w : GetActiveWindow(); o.lpstrFile = b; o.nMaxFile = 32000; o.lpstrFilter = filter.n ? f : NULL; o.lpstrTitle = title.n ? mc_wide(title) : NULL; o.Flags = OFN_EXPLORER | OFN_NOCHANGEDIR | (save ? OFN_OVERWRITEPROMPT : OFN_FILEMUSTEXIST); O_text r = {0}; if (save ? GetSaveFileNameW(&o) : GetOpenFileNameW(&o)) { r.has = true; r.v = mc_from_wide(b, -1); } return r; }
O_text ui_folder(void *w, mc_text title) { setup(); BROWSEINFOW b = {0}; b.hwndOwner = w ? w : GetActiveWindow(); b.lpszTitle = mc_wide(title); b.ulFlags = BIF_RETURNONLYFSDIRS | BIF_NEWDIALOGSTYLE; LPITEMIDLIST i = SHBrowseForFolderW(&b); O_text r = {0}; wchar_t p[MAX_PATH]; if (i && SHGetPathFromIDListW(i, p)) { r.has = true; r.v = mc_from_wide(p, -1); } if (i) CoTaskMemFree(i); return r; }
i64 ui_pick_color(i64 c) { setup(); static COLORREF cu[16]; CHOOSECOLORW k = {sizeof k}; k.hwndOwner = GetActiveWindow(); k.lpCustColors = cu; k.rgbResult = RGB(c >> 16 & 255, c >> 8 & 255, c & 255); k.Flags = CC_FULLOPEN | CC_RGBINIT; return ChooseColorW(&k) ? (i64)GetRValue(k.rgbResult) << 16 | GetGValue(k.rgbResult) << 8 | GetBValue(k.rgbResult) : -1; }
void ui_fullscreen(void *w, bool on) { static LONG st; static RECT r; if (on) { st = GetWindowLongW(w, GWL_STYLE); GetWindowRect(w, &r); MONITORINFO m = {sizeof m}; GetMonitorInfoW(MonitorFromWindow(w, MONITOR_DEFAULTTONEAREST), &m); SetWindowLongW(w, GWL_STYLE, st & ~(WS_OVERLAPPEDWINDOW)); SetWindowPos(w, HWND_TOP, m.rcMonitor.left, m.rcMonitor.top, m.rcMonitor.right - m.rcMonitor.left, m.rcMonitor.bottom - m.rcMonitor.top, SWP_FRAMECHANGED); } else if (st) { SetWindowLongW(w, GWL_STYLE, st); SetWindowPos(w, NULL, r.left, r.top, r.right - r.left, r.bottom - r.top, SWP_FRAMECHANGED); } }
/* sound */
bool snd_play(mc_text file, bool loop) { return PlaySoundW(mc_wide(file), NULL, SND_FILENAME | SND_ASYNC | SND_NODEFAULT | (loop ? SND_LOOP : 0)); }
static mc_bytes *playing;
bool snd_play_bytes(mc_bytes *b, bool wait) { if (!playing) GC_add_roots(&playing, &playing + 1); playing = b; return PlaySoundW((LPCWSTR)b->data, NULL, SND_MEMORY | SND_NODEFAULT | (wait ? SND_SYNC : SND_ASYNC)); }
void snd_stop(void) { PlaySoundW(NULL, NULL, 0); }
mc_text snd_command(mc_text c) { wchar_t b[256] = L""; MCIERROR e = mciSendStringW(mc_wide(c), b, 256, NULL); if (e) { mciGetErrorStringW(e, b, 256); mc_text m = mc_from_wide(b, -1); mc_fail_kind("sound", NULL, "%.*s", m.n, m.p); } return mc_from_wide(b, -1); }
bool sys_wait(i64 pid) { HANDLE h = OpenProcess(SYNCHRONIZE, FALSE, (DWORD)pid); if (!h) return false; WaitForSingleObject(h, INFINITE); CloseHandle(h); return true; }
#else
static MC_NORET void no(void) { mc_fail(NULL, "windows and sound work only on Microsoft Windows"); }
#include <sys/wait.h>
#include <errno.h>
void ui_handler(mc_fn f) { no(); } void *ui_window(i64 id, mc_text t, i64 w, i64 h, bool f, bool s) { no(); } void ui_show(void *w, bool on) { no(); } void ui_background(void *w, i64 c) { no(); } void *ui_control(void *w, i64 id, i64 k, mc_text t, bool r) { no(); }
void ui_place(void *h, f64 x, f64 y, f64 w, f64 g) { no(); } void ui_set_text(void *h, mc_text t) { no(); } void ui_set_title(void *h, mc_text t) { no(); } mc_text ui_get_text(void *h) { no(); } L_float *ui_measure(void *h, f64 w) { no(); } void ui_font(void *h, mc_text n, f64 s, bool b, bool i) { no(); } void ui_color(void *h, i64 f, i64 b) { no(); }
void ui_enable(void *h, bool on) { no(); } void ui_visible(void *h, bool on) { no(); } void ui_focus(void *h) { no(); } void ui_destroy(void *h) { no(); } i64 ui_get(void *h) { no(); } void ui_set(void *h, i64 v) { no(); } void ui_items(void *h, L_text *l) { no(); } void ui_columns(void *h, L_text *l, i64 w) { no(); } void ui_clear_rows(void *h) { no(); } void ui_row(void *h, L_text *l) { no(); } void ui_fit_columns(void *h, i64 n) { no(); }
void ui_picture(void *h, mc_bytes *p, i64 w, i64 g) { no(); } void ui_redraw(void *h) { no(); } void ui_timer(void *w, i64 id, i64 ms) { no(); } void ui_menu(void *w, L_text *l) { no(); } void ui_loop(void) { no(); } bool ui_step(void) { no(); } void ui_quit(void) { no(); } void ui_call(void *w, mc_fn f) { no(); } L_int *ui_size(void *w) { no(); } bool ui_message(void *w, mc_text t, mc_text m, i64 k) { no(); }
O_text ui_file(void *w, bool s, mc_text t, mc_text f, mc_text n) { no(); } O_text ui_folder(void *w, mc_text t) { no(); } i64 ui_pick_color(i64 c) { no(); } void ui_fullscreen(void *w, bool on) { no(); }
bool snd_play(mc_text f, bool l) { return false; } bool snd_play_bytes(mc_bytes *b, bool w) { return false; } void snd_stop(void) {} mc_text snd_command(mc_text c) { no(); }
bool sys_wait(i64 pid) { int s; while (waitpid((int)pid, &s, 0) < 0) if (errno != EINTR) return false; return true; }
#endif
bool ui_message_(void *w, mc_text t, mc_text m, i64 k) { return ui_message(w, t, m, k); }
O_text ui_file_(bool s, mc_text t, mc_text f, mc_text n) { return ui_file(NULL, s, t, f, n); }
O_text ui_folder_(mc_text t) { return ui_folder(NULL, t); }
