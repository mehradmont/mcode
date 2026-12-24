/* SQLite binding */
#include <string.h>
#include <stdlib.h>
#include "sqlite3.h"
#include "mcrt.h"
typedef struct { sqlite3 *db; } Db;
static MC_NORET void bad(sqlite3 *d, mc_text sql) { const char *m = d ? sqlite3_errmsg(d) : "out of memory"; if (sql.n) mc_fail_kind("database", NULL, "%s\n   in: %.*s", m, sql.n > 300 ? 300 : sql.n, sql.p); mc_fail_kind("database", NULL, "%s", m); }
void *db_open(mc_text path) { Db *d = MC_NEW(Db); if (sqlite3_open(mc_cstr(path), &d->db)) { mc_text m = mc_cs(sqlite3_errmsg(d->db)); sqlite3_close(d->db); mc_fail_kind("database", NULL, "cannot open the database '%.*s': %.*s", path.n, path.p, m.n, m.p); } sqlite3_busy_timeout(d->db, 10000); sqlite3_exec(d->db, "PRAGMA foreign_keys=ON", 0, 0, 0); return d; }
static sqlite3 *use(void *x) { Db *d = x; if (!d->db) mc_fail_kind("database", NULL, "the database is closed"); return d->db; }
void db_close(void *x) { Db *d = x; if (d->db) { sqlite3_close_v2(d->db); d->db = NULL; } }
mc_text js_write(mc_any a, i64 ind);
/* runs all statements of sql; parameters go to the last one; returns its rows */
L_any *db_query(void *x, mc_text sql, mc_any ps) {
  sqlite3 *d = use(x); L_any *rows = L_any_new(0); char *z = mc_cstr(sql); const char *p = z;
  for (;;) {
    sqlite3_stmt *s = NULL; const char *tail = NULL; if (sqlite3_prepare_v2(d, p, -1, &s, &tail)) bad(d, sql); if (!s) { if (!*tail) break; p = tail; if (!*p) break; continue; }
    int n = sqlite3_bind_parameter_count(s);
    for (int i = 1; i <= n; i++) { const char *nm = sqlite3_bind_parameter_name(s, i); mc_any v = mc_any_none(); bool f = false;
      if (nm && nm[0] != '?' && ps.tag == MC_MAP) { i64 k = M_text_any_find(ps.p, mc_cs(nm + 1)); if (k >= 0) { v = ((M_text_any*)ps.p)->e[k].v; f = true; } } else if (ps.tag == MC_LIST && i <= ((L_any*)ps.p)->len) { v = ((L_any*)ps.p)->data[i - 1]; f = true; }
      if (!f) { sqlite3_finalize(s); if (nm && nm[0] != '?') mc_fail_kind("database", NULL, "the query needs a value for '%s'", nm); mc_fail_kind("database", NULL, "the query needs %d value(s)", n); }
      switch (v.tag) { case MC_NONE: sqlite3_bind_null(s, i); break; case MC_BOOL: case MC_INT: sqlite3_bind_int64(s, i, v.i); break; case MC_FLOAT: sqlite3_bind_double(s, i, v.f); break; case MC_TEXT: sqlite3_bind_text(s, i, v.t.p, v.t.n, SQLITE_TRANSIENT); break; case MC_BYTES: { mc_bytes *b = v.p; sqlite3_bind_blob(s, i, b->data, (int)b->len, SQLITE_TRANSIENT); break; } default: { mc_text t = js_write(v, 0); sqlite3_bind_text(s, i, t.p, t.n, SQLITE_TRANSIENT); } } }
    int c = sqlite3_column_count(s), rc; mc_text *nm = mc_alloc((c + 1) * sizeof(mc_text)); for (int i = 0; i < c; i++) nm[i] = mc_cs(sqlite3_column_name(s, i)); rows = L_any_new(0);
    while ((rc = sqlite3_step(s)) == SQLITE_ROW) { M_text_any *m = M_text_any_new(c); for (int i = 0; i < c; i++) { mc_any v = mc_any_none(); switch (sqlite3_column_type(s, i)) { case SQLITE_INTEGER: v = mc_any_int(sqlite3_column_int64(s, i)); break; case SQLITE_FLOAT: v = mc_any_float(sqlite3_column_double(s, i)); break; case SQLITE_TEXT: v = mc_any_text(mc_mk((char*)sqlite3_column_text(s, i), sqlite3_column_bytes(s, i))); break; case SQLITE_BLOB: { mc_bytes *b = mc_bytes_new(sqlite3_column_bytes(s, i)); if (b->len) memcpy(b->data, sqlite3_column_blob(s, i), b->len); v = mc_any_bytes(b); break; } } M_text_any_put(m, nm[i], v); } L_any_add(rows, mc_any_map(m)); }
    if (rc != SQLITE_DONE) { mc_text m = mc_cs(sqlite3_errmsg(d)); int ec = sqlite3_extended_errcode(d); sqlite3_finalize(s); mc_fail_kind((ec & 255) == SQLITE_CONSTRAINT ? "constraint" : "database", NULL, "%.*s\n   in: %.*s", m.n, m.p, sql.n > 300 ? 300 : sql.n, sql.p); }
    sqlite3_finalize(s); p = tail; while (*p == ' ' || *p == '\n' || *p == '\r' || *p == '\t' || *p == ';') p++; if (!*p) break;
  }
  return rows;
}
i64 db_last_id(void *x) { return sqlite3_last_insert_rowid(use(x)); }
i64 db_changes(void *x) { return sqlite3_changes64(use(x)); }
