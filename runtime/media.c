/* images, fonts and deflate, built on the public domain stb libraries */
#include <stdlib.h>
#include <string.h>
#include <math.h>
#include "mcrt.h"
#define STBI_NO_STDIO
#define STBI_NO_THREAD_LOCALS
#define STBI_ASSERT(x)
#define STB_IMAGE_IMPLEMENTATION
#define STB_IMAGE_STATIC
#define STBIW_ASSERT(x)
#include "stb/stb_image.h"
#define STBI_WRITE_NO_STDIO
#define STB_IMAGE_WRITE_IMPLEMENTATION
#define STB_IMAGE_WRITE_STATIC
#include "stb/stb_image_write.h"
#define STBTT_assert(x)
#define STB_TRUETYPE_IMPLEMENTATION
#define STBTT_STATIC
#include "stb/stb_truetype.h"
/* returns width and height in front of the RGBA pixels as [w, h, bytes] */
L_any *im_decode(mc_bytes *b) { int w, h, c; u8 *p = stbi_load_from_memory(b->data, (int)b->len, &w, &h, &c, 4); if (!p) mc_fail_kind("image", NULL, "this is not an image Mcode can read (%s)", stbi_failure_reason()); mc_bytes *o = mc_bytes_new((i64)w * h * 4); memcpy(o->data, p, o->len); stbi_image_free(p); L_any *l = L_any_new(3); L_any_add(l, mc_any_int(w)); L_any_add(l, mc_any_int(h)); L_any_add(l, mc_any_bytes(o)); return l; }
static void sink(void *c, void *d, int n) { mc_buf_raw(c, d, n); }
mc_bytes *im_encode(mc_bytes *px, i64 w, i64 h, i64 kind, i64 quality) { mc_buf b = {0}; if (px->len < w * h * 4) mc_fail(NULL, "the image data is too short"); int ok = kind == 0 ? stbi_write_png_to_func(sink, &b, (int)w, (int)h, 4, px->data, (int)w * 4) : kind == 1 ? stbi_write_jpg_to_func(sink, &b, (int)w, (int)h, 4, px->data, (int)quality) : stbi_write_bmp_to_func(sink, &b, (int)w, (int)h, 4, px->data); if (!ok) mc_fail(NULL, "the image could not be encoded"); mc_bytes *o = mc_bytes_new(0); o->data = (u8*)b.p; o->len = o->cap = b.n; return o; }
mc_bytes *zl_compress(mc_bytes *b, i64 level) { int n = 0; if (!b->len) { mc_bytes *z = mc_bytes_new(8); memcpy(z->data, "\x78\x9c\x03\x00\x00\x00\x00\x01", 8); return z; } u8 *p = stbi_zlib_compress(b->data, (int)b->len, &n, (int)level); if (!p) mc_fail(NULL, "compression failed"); mc_bytes *o = mc_bytes_new(n); memcpy(o->data, p, n); free(p); return o; }
/* raw = without the zlib header */
mc_bytes *zl_expand(mc_bytes *b, bool raw) { int n = 0; if (raw) { /* the reader looks a little past the end */ mc_bytes *z = mc_bytes_new(b->len + 8); memcpy(z->data, b->data, b->len); memset(z->data + b->len, 0, 8); b = z; } char *p = raw ? stbi_zlib_decode_noheader_malloc((char*)b->data, (int)b->len, &n) : stbi_zlib_decode_malloc((char*)b->data, (int)b->len, &n); if (!p) mc_fail_kind("compress", NULL, "the compressed data is damaged"); mc_bytes *o = mc_bytes_new(n); memcpy(o->data, p, n); free(p); return o; }
/* fonts */
typedef struct { stbtt_fontinfo f; mc_bytes *d; } Font;
void *ft_load(mc_bytes *b) { Font *f = MC_NEW(Font); f->d = b; int o = stbtt_GetFontOffsetForIndex(b->data, 0); if (o < 0 || !stbtt_InitFont(&f->f, b->data, o)) mc_fail_kind("font", NULL, "this is not a TrueType font"); return f; }
static u32 rd(const char *s, i32 *k) { const u8 *p = (const u8*)s; i32 n = mc_chlen(s); *k = n; return n == 1 ? p[0] : n == 2 ? (p[0] & 31u) << 6 | (p[1] & 63) : n == 3 ? (p[0] & 15u) << 12 | (p[1] & 63u) << 6 | (p[2] & 63) : (p[0] & 7u) << 18 | (p[1] & 63u) << 12 | (p[2] & 63u) << 6 | (p[3] & 63); }
f64 ft_width(void *x, mc_text t, f64 size) { Font *f = x; f64 s = stbtt_ScaleForPixelHeight(&f->f, (float)size), w = 0; int pg = 0; for (i64 i = 0; i < t.n;) { i32 k; int g = stbtt_FindGlyphIndex(&f->f, rd(t.p + i, &k)), a, b; i += k; stbtt_GetGlyphHMetrics(&f->f, g, &a, &b); if (pg) w += stbtt_GetGlyphKernAdvance(&f->f, pg, g) * s; w += a * s; pg = g; } return w; }
/* draws text; (x, y) is the top left corner */
i64 ft_glyph(void *x, i64 code) { return stbtt_FindGlyphIndex(&((Font*)x)->f, (int)code); }
i64 ft_advance(void *x, i64 glyph) { int a, b; stbtt_GetGlyphHMetrics(&((Font*)x)->f, (int)glyph, &a, &b); return a; }
f64 ft_units(void *x) { return 1 / stbtt_ScaleForMappingEmToPixels(&((Font*)x)->f, 1); }
L_int *ft_metrics(void *x) { L_int *l = L_int_new(3); int a, d, g; stbtt_GetFontVMetrics(&((Font*)x)->f, &a, &d, &g); L_int_add(l, a); L_int_add(l, d); L_int_add(l, g); return l; }
void ft_draw(void *x, mc_bytes *px, i64 W, i64 H, f64 X, f64 Y, mc_text t, f64 size, i64 rgb, i64 alpha) {
  Font *f = x; float s = stbtt_ScaleForPixelHeight(&f->f, (float)size); int asc, d, lg; stbtt_GetFontVMetrics(&f->f, &asc, &d, &lg); f64 base = Y + asc * s, at = X; int pg = 0;
  for (i64 i = 0; i < t.n;) { i32 k; int g = stbtt_FindGlyphIndex(&f->f, rd(t.p + i, &k)), a, b, w, h, ox, oy; i += k; stbtt_GetGlyphHMetrics(&f->f, g, &a, &b); if (pg) at += stbtt_GetGlyphKernAdvance(&f->f, pg, g) * s; u8 *m = stbtt_GetGlyphBitmapSubpixel(&f->f, s, s, (float)(at - floor(at)), 0, g, &w, &h, &ox, &oy);
    if (m) { for (int v = 0; v < h; v++) for (int u = 0; u < w; u++) { i64 qx = (i64)floor(at) + ox + u, qy = (i64)floor(base) + oy + v; if (qx < 0 || qy < 0 || qx >= W || qy >= H) continue; int c = m[v * w + u] * alpha / 255; if (!c) continue; u8 *q = px->data + (qy * W + qx) * 4; for (int j = 0; j < 3; j++) { int cv = rgb >> (16 - j * 8) & 255; q[j] = (cv * c + q[j] * (255 - c)) / 255; } q[3] = c + q[3] * (255 - c) / 255; } stbtt_FreeBitmap(m, NULL); } at += a * s; pg = g; }
}
