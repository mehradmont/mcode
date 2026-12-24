/* sockets and the HTTP client */
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <winsock2.h>
#include <ws2tcpip.h>
#include <windows.h>
#include <winhttp.h>
typedef SOCKET sock;
#define BAD INVALID_SOCKET
#define SHUT_RDWR SD_BOTH
#define MSG_NOSIGNAL 0
#else
#include <unistd.h>
#include <errno.h>
#include <sys/socket.h>
#include <sys/time.h>
#include <netinet/in.h>
#include <netinet/tcp.h>
#include <arpa/inet.h>
#include <netdb.h>
typedef int sock;
#define BAD (-1)
#define closesocket close
#endif
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "mcrt.h"
const wchar_t *mc_wide(mc_text t);
mc_text mc_from_wide(const wchar_t *w, i64 n);

typedef struct { sock s; bool open; } Sock;
static void init(void) {
#ifdef _WIN32
  static volatile LONG done; if (!done) { WSADATA d; WSAStartup(0x202, &d); done = 1; }
#endif
}
static bool again(void) {
#ifdef _WIN32
  return false;
#else
  return errno == EINTR;
#endif
}
static bool timed_out(void) {
#ifdef _WIN32
  return WSAGetLastError() == WSAETIMEDOUT;
#else
  return errno == EAGAIN || errno == EWOULDBLOCK;
#endif
}
static Sock *mk(sock s) { Sock *k = mc_alloc_atomic(sizeof *k); k->s = s; k->open = true; return k; }
static struct addrinfo *look(mc_text host, i64 port, int type, bool passive) {
  init(); struct addrinfo h, *r = NULL; memset(&h, 0, sizeof h); h.ai_socktype = type; h.ai_family = passive ? AF_INET : AF_UNSPEC; if (passive) h.ai_flags = AI_PASSIVE; char p[16]; sprintf(p, "%d", (int)port);
  if (getaddrinfo(host.n ? mc_cstr(host) : NULL, p, &h, &r) || !r) mc_fail_kind("network", NULL, "cannot find the address '%.*s'", host.n, host.p); return r;
}
void *net_connect(mc_text host, i64 port, f64 timeout) {
  struct addrinfo *r = look(host, port, SOCK_STREAM, false); sock s = BAD;
  for (struct addrinfo *a = r; a; a = a->ai_next) { s = socket(a->ai_family, a->ai_socktype, a->ai_protocol); if (s == BAD) continue;
#ifdef _WIN32
    u_long nb = 1; ioctlsocket(s, FIONBIO, &nb); int c = connect(s, a->ai_addr, (int)a->ai_addrlen);
    if (c && WSAGetLastError() == WSAEWOULDBLOCK) { fd_set w, e; FD_ZERO(&w); FD_SET(s, &w); FD_ZERO(&e); FD_SET(s, &e); struct timeval t = {(long)timeout, 0}; c = select(0, NULL, &w, &e, timeout > 0 ? &t : NULL) > 0 && FD_ISSET(s, &w) ? 0 : 1; }
    nb = 0; ioctlsocket(s, FIONBIO, &nb);
#else
    if (timeout > 0) { struct timeval t = {(long)timeout, 0}; setsockopt(s, SOL_SOCKET, SO_SNDTIMEO, &t, sizeof t); }
    int c = connect(s, a->ai_addr, a->ai_addrlen);
#endif
    if (c == 0) break; closesocket(s); s = BAD; }
  freeaddrinfo(r); if (s == BAD) mc_fail_kind("network", NULL, "cannot connect to %.*s:%lld", host.n, host.p, port);
  int one = 1; setsockopt(s, IPPROTO_TCP, TCP_NODELAY, (char*)&one, sizeof one); return mk(s);
}
void *net_listen(mc_text host, i64 port) {
  struct addrinfo *r = look(host, port, SOCK_STREAM, true); sock s = socket(r->ai_family, r->ai_socktype, r->ai_protocol); int one = 1;
#ifdef _WIN32
  setsockopt(s, SOL_SOCKET, SO_EXCLUSIVEADDRUSE, (char*)&one, sizeof one);
#else
  setsockopt(s, SOL_SOCKET, SO_REUSEADDR, &one, sizeof one);
#endif
  if (bind(s, r->ai_addr, (int)r->ai_addrlen) || listen(s, 512)) { closesocket(s); freeaddrinfo(r); mc_fail_kind("network", NULL, "port %lld is not available (is another program using it?)", port); }
  freeaddrinfo(r); return mk(s);
}
i64 net_port(void *x) { struct sockaddr_storage a; socklen_t n = sizeof a; if (getsockname(((Sock*)x)->s, (void*)&a, &n)) return 0; return ntohs(a.ss_family == AF_INET6 ? ((struct sockaddr_in6*)&a)->sin6_port : ((struct sockaddr_in*)&a)->sin_port); }
void *net_accept(void *x) {
  mc_flush(); Sock *l = x; sock s; do s = accept(l->s, NULL, NULL); while (s == BAD && l->open && again());
  if (s == BAD) mc_fail_kind("network", NULL, "the server socket was closed"); int one = 1; setsockopt(s, IPPROTO_TCP, TCP_NODELAY, (char*)&one, sizeof one); return mk(s);
}
mc_text net_peer(void *x) { struct sockaddr_storage a; socklen_t n = sizeof a; char h[64] = ""; if (getpeername(((Sock*)x)->s, (void*)&a, &n) == 0) getnameinfo((void*)&a, n, h, sizeof h, NULL, 0, NI_NUMERICHOST); return mc_cs(h); }
void net_timeout(void *x, f64 sec) {
#ifdef _WIN32
  DWORD t = (DWORD)(sec * 1000);
#else
  struct timeval t = {(long)sec, (long)((sec - (long)sec) * 1e6)};
#endif
  setsockopt(((Sock*)x)->s, SOL_SOCKET, SO_RCVTIMEO, (char*)&t, sizeof t); setsockopt(((Sock*)x)->s, SOL_SOCKET, SO_SNDTIMEO, (char*)&t, sizeof t);
}
/* returns false when the connection is gone */
static bool send_all(Sock *k, const char *p, i64 n) { while (n > 0) { int c = send(k->s, p, n > 1 << 20 ? 1 << 20 : (int)n, MSG_NOSIGNAL); if (c < 0 && again()) continue; if (c <= 0) return false; p += c; n -= c; } return true; }
bool net_send(void *x, mc_bytes *b) { return send_all(x, (char*)b->data, b->len); }
bool net_send_text(void *x, mc_text t) { return send_all(x, t.p, t.n); }
/* up to max bytes; empty means closed. Fails with kind "timeout". */
mc_bytes *net_receive(void *x, i64 max) {
  Sock *k = x; if (max < 1) max = 1; if (max > 1 << 20) max = 1 << 20; mc_bytes *b = mc_bytes_new(max); int c;
  do c = recv(k->s, (char*)b->data, (int)max, 0); while (c < 0 && again());
  if (c < 0 && timed_out()) mc_fail_kind("timeout", NULL, "the network did not answer in time"); b->len = c > 0 ? c : 0; return b;
}
void net_close(void *x) { Sock *k = x; if (k->open) { k->open = false; shutdown(k->s, SHUT_RDWR); closesocket(k->s); } }
void *net_udp(i64 port) { init(); sock s = socket(AF_INET, SOCK_DGRAM, 0); struct sockaddr_in a; memset(&a, 0, sizeof a); a.sin_family = AF_INET; a.sin_port = htons((u16)port); if (bind(s, (void*)&a, sizeof a)) mc_fail_kind("network", NULL, "port %lld is not available", port); int one = 1; setsockopt(s, SOL_SOCKET, SO_BROADCAST, (char*)&one, sizeof one); return mk(s); }
void net_udp_send(void *x, mc_text host, i64 port, mc_bytes *b) { struct addrinfo h, *r = NULL; memset(&h, 0, sizeof h); h.ai_family = AF_INET; h.ai_socktype = SOCK_DGRAM; char p[16]; sprintf(p, "%d", (int)port); if (getaddrinfo(mc_cstr(host), p, &h, &r) || !r) mc_fail_kind("network", NULL, "cannot find the address '%.*s'", host.n, host.p); sendto(((Sock*)x)->s, (char*)b->data, (int)b->len, 0, r->ai_addr, (int)r->ai_addrlen); freeaddrinfo(r); }
/* returns [data, sender address, sender port] */
L_any *net_udp_receive(void *x) { struct sockaddr_in a; socklen_t n = sizeof a; mc_bytes *b = mc_bytes_new(65536); int c; do c = recvfrom(((Sock*)x)->s, (char*)b->data, 65536, 0, (void*)&a, &n); while (c < 0 && again()); if (c < 0) mc_fail_kind("timeout", NULL, "no message arrived"); b->len = c; char h[64]; inet_ntop(AF_INET, &a.sin_addr, h, sizeof h); L_any *l = L_any_new(3); L_any_add(l, mc_any_bytes(b)); L_any_add(l, mc_any_text(mc_cs(h))); L_any_add(l, mc_any_int(ntohs(a.sin_port))); return l; }

/* ------------------------------------------------------------ HTTP client */
static mc_any result(i64 status, mc_text head, mc_bytes *body) {
  M_text_any *m = M_text_any_new(4); M_text_any_put(m, MC_LIT("status"), mc_any_int(status)); M_text_any_put(m, MC_LIT("headers"), mc_any_text(head)); M_text_any_put(m, MC_LIT("body"), mc_any_bytes(body)); return mc_any_map(m);
}
#ifdef _WIN32
static MC_NORET void http_bad(mc_text url) {
  DWORD e = GetLastError(); const char *w = "the connection failed";
  switch (e) { case ERROR_WINHTTP_NAME_NOT_RESOLVED: w = "the address was not found (are you online?)"; break; case ERROR_WINHTTP_CANNOT_CONNECT: w = "the server did not accept the connection"; break; case ERROR_WINHTTP_TIMEOUT: w = "the server did not answer in time"; break; case ERROR_WINHTTP_SECURE_FAILURE: w = "the secure connection could not be verified"; break; case ERROR_WINHTTP_INVALID_URL: case ERROR_WINHTTP_UNRECOGNIZED_SCHEME: w = "this is not a valid web address"; break; case ERROR_WINHTTP_CONNECTION_ERROR: w = "the connection was closed"; break; }
  mc_fail_kind("network", NULL, "cannot open %.*s: %s", url.n, url.p, w);
}
mc_any net_http(mc_text method, mc_text url, mc_text headers, mc_bytes *body, f64 timeout, bool follow) {
  static HINTERNET ses; const wchar_t *u = mc_wide(url); URL_COMPONENTS c; memset(&c, 0, sizeof c); c.dwStructSize = sizeof c; wchar_t host[512]; c.lpszHostName = host; c.dwHostNameLength = 512; c.dwUrlPathLength = (DWORD)-1; c.dwExtraInfoLength = (DWORD)-1;
  if (!WinHttpCrackUrl(u, 0, 0, &c)) http_bad(url);
  if (!ses) { ses = WinHttpOpen(L"Mcode/1.0", WINHTTP_ACCESS_TYPE_AUTOMATIC_PROXY, NULL, NULL, 0); if (!ses) ses = WinHttpOpen(L"Mcode/1.0", WINHTTP_ACCESS_TYPE_DEFAULT_PROXY, NULL, NULL, 0); DWORD z = WINHTTP_DECOMPRESSION_FLAG_ALL; WinHttpSetOption(ses, WINHTTP_OPTION_DECOMPRESSION, &z, sizeof z); }
  HINTERNET con = WinHttpConnect(ses, host, c.nPort, 0); if (!con) http_bad(url);
  wchar_t *path = c.dwUrlPathLength + c.dwExtraInfoLength ? c.lpszUrlPath : L"/"; wchar_t *hash = wcschr(path, L'#'); if (hash) *hash = 0;
  HINTERNET rq = WinHttpOpenRequest(con, mc_wide(method), path, NULL, NULL, NULL, c.nScheme == INTERNET_SCHEME_HTTPS ? WINHTTP_FLAG_SECURE : 0); if (!rq) { WinHttpCloseHandle(con); http_bad(url); }
  int ms = timeout > 0 ? (int)(timeout * 1000) : 0; WinHttpSetTimeouts(rq, ms, ms, ms, ms); if (!follow) { DWORD d = WINHTTP_DISABLE_REDIRECTS; WinHttpSetOption(rq, WINHTTP_OPTION_DISABLE_FEATURE, &d, sizeof d); }
  if (headers.n) WinHttpAddRequestHeaders(rq, mc_wide(headers), (DWORD)-1, WINHTTP_ADDREQ_FLAG_ADD | WINHTTP_ADDREQ_FLAG_REPLACE);
  if (!WinHttpSendRequest(rq, NULL, 0, body->len ? body->data : NULL, (DWORD)body->len, (DWORD)body->len, 0) || !WinHttpReceiveResponse(rq, NULL)) { DWORD e = GetLastError(); WinHttpCloseHandle(rq); WinHttpCloseHandle(con); SetLastError(e); http_bad(url); }
  DWORD st = 0, n = sizeof st; WinHttpQueryHeaders(rq, WINHTTP_QUERY_STATUS_CODE | WINHTTP_QUERY_FLAG_NUMBER, NULL, &st, &n, NULL);
  n = 0; WinHttpQueryHeaders(rq, WINHTTP_QUERY_RAW_HEADERS_CRLF, NULL, NULL, &n, NULL); wchar_t *hb = mc_alloc_atomic(n + 4); WinHttpQueryHeaders(rq, WINHTTP_QUERY_RAW_HEADERS_CRLF, NULL, hb, &n, NULL); mc_text head = mc_from_wide(hb, n / 2);
  mc_buf b = {0}; for (;;) { char t[16384]; DWORD g = 0; if (!WinHttpReadData(rq, t, sizeof t, &g) || !g) break; mc_buf_raw(&b, t, g); }
  WinHttpCloseHandle(rq); WinHttpCloseHandle(con); mc_bytes *out = mc_bytes_new(0); if (b.n) { out->data = (u8*)b.p; out->len = out->cap = b.n; } return result(st, head, out);
}
#else
L_text *sys_run(mc_text cmd, mc_text input, mc_text dir); mc_bytes *fs_read(mc_text path); void fs_write(mc_text path, mc_bytes *b, bool app);
static void q(mc_buf *b, mc_text t) { mc_buf_ch(b, ' '); mc_buf_ch(b, '\''); for (i64 i = 0; i < t.n; i++) if (t.p[i] == '\'') mc_buf_raw(b, "'\\''", 4); else mc_buf_ch(b, t.p[i]); mc_buf_ch(b, '\''); }
/* outside Windows the curl program does the work */
mc_any net_http(mc_text method, mc_text url, mc_text headers, mc_bytes *body, f64 timeout, bool follow) {
  char d[] = "/tmp/mchttpXXXXXX"; if (!mkdtemp(d)) mc_fail(NULL, "no temporary folder"); mc_text dir = mc_cs(d); mc_text fb = mc_concat2(dir, MC_LIT("/b")), fh = mc_concat2(dir, MC_LIT("/h")), fi = mc_concat2(dir, MC_LIT("/i"));
  mc_buf c = {0}; mc_buf_raw(&c, "curl -sS -A Mcode/1.0 --compressed -w '%{http_code}'", 52); char t[64]; mc_buf_raw(&c, t, sprintf(t, " -m %.1f", timeout > 0 ? timeout : 3600)); if (follow) mc_buf_raw(&c, " -L", 3); if (mc_text_eq(method, MC_LIT("HEAD"))) mc_buf_raw(&c, " -I", 3); else { mc_buf_raw(&c, " -X", 3); q(&c, method); }
  L_text *hl = mc_split(headers, MC_LIT("\r\n"), -1); for (i64 i = 0; i < hl->len; i++) if (hl->data[i].n) { mc_buf_raw(&c, " -H", 3); q(&c, hl->data[i]); }
  if (body->len) { fs_write(fi, body, false); mc_buf_raw(&c, " --data-binary", 14); q(&c, mc_concat2(MC_LIT("@"), fi)); } mc_buf_raw(&c, " -D", 3); q(&c, fh); mc_buf_raw(&c, " -o", 3); q(&c, fb); mc_buf_raw(&c, " --", 3); q(&c, url);
  L_text *r = sys_run(mc_buf_done(&c), MC_LIT(""), MC_LIT("")); bool ok = r->data[0].n == 1 && r->data[0].p[0] == '0'; mc_bytes *b = mc_bytes_new(0); mc_text h = MC_LIT(""); if (ok) { if (access(mc_cstr(fb), 0) == 0) b = fs_read(fb); h = mc_bytes2text(fs_read(fh)); }
  unlink(mc_cstr(fb)); unlink(mc_cstr(fh)); unlink(mc_cstr(fi)); rmdir(d); if (!ok) mc_fail_kind("network", NULL, "cannot open %.*s: %.*s", url.n, url.p, r->data[2].n, r->data[2].p); return result(atoi(mc_cstr(r->data[1])), h, b);
}
#endif
