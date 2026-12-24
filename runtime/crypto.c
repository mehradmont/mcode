/* hashes, random bytes, AES */
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <bcrypt.h>
#else
#include <sys/random.h>
#endif
#include <string.h>
#include <math.h>
#include "mcrt.h"

static u32 rol(u32 x, int n) { return x << n | x >> (32 - n); }
static u32 ror(u32 x, int n) { return x >> n | x << (32 - n); }
static u64 ror64(u64 x, int n) { return x >> n | x << (64 - n); }
static u32 be32(const u8 *p) { return (u32)p[0] << 24 | p[1] << 16 | p[2] << 8 | p[3]; }
static void pb32(u8 *p, u32 v) { p[0] = v >> 24; p[1] = v >> 16; p[2] = v >> 8; p[3] = v; }

static const u32 K2[64] = {0x428a2f98,0x71374491,0xb5c0fbcf,0xe9b5dba5,0x3956c25b,0x59f111f1,0x923f82a4,0xab1c5ed5,0xd807aa98,0x12835b01,0x243185be,0x550c7dc3,0x72be5d74,0x80deb1fe,0x9bdc06a7,0xc19bf174,0xe49b69c1,0xefbe4786,0x0fc19dc6,0x240ca1cc,0x2de92c6f,0x4a7484aa,0x5cb0a9dc,0x76f988da,0x983e5152,0xa831c66d,0xb00327c8,0xbf597fc7,0xc6e00bf3,0xd5a79147,0x06ca6351,0x14292967,0x27b70a85,0x2e1b2138,0x4d2c6dfc,0x53380d13,0x650a7354,0x766a0abb,0x81c2c92e,0x92722c85,0xa2bfe8a1,0xa81a664b,0xc24b8b70,0xc76c51a3,0xd192e819,0xd6990624,0xf40e3585,0x106aa070,0x19a4c116,0x1e376c08,0x2748774c,0x34b0bcb5,0x391c0cb3,0x4ed8aa4a,0x5b9cca4f,0x682e6ff3,0x748f82ee,0x78a5636f,0x84c87814,0x8cc70208,0x90befffa,0xa4506ceb,0xbef9a3f7,0xc67178f2};
static void s256(u32 *h, const u8 *p) { u32 w[64], v[8]; for (int i = 0; i < 16; i++) w[i] = be32(p + i * 4); for (int i = 16; i < 64; i++) w[i] = w[i - 16] + (ror(w[i - 15], 7) ^ ror(w[i - 15], 18) ^ w[i - 15] >> 3) + w[i - 7] + (ror(w[i - 2], 17) ^ ror(w[i - 2], 19) ^ w[i - 2] >> 10); memcpy(v, h, 32);
  for (int i = 0; i < 64; i++) { u32 a = v[7] + (ror(v[4], 6) ^ ror(v[4], 11) ^ ror(v[4], 25)) + ((v[4] & v[5]) ^ (~v[4] & v[6])) + K2[i] + w[i], b = (ror(v[0], 2) ^ ror(v[0], 13) ^ ror(v[0], 22)) + ((v[0] & v[1]) ^ (v[0] & v[2]) ^ (v[1] & v[2])); v[7] = v[6]; v[6] = v[5]; v[5] = v[4]; v[4] = v[3] + a; v[3] = v[2]; v[2] = v[1]; v[1] = v[0]; v[0] = a + b; } for (int i = 0; i < 8; i++) h[i] += v[i]; }
static void s1(u32 *h, const u8 *p) { u32 w[80]; for (int i = 0; i < 16; i++) w[i] = be32(p + i * 4); for (int i = 16; i < 80; i++) w[i] = rol(w[i - 3] ^ w[i - 8] ^ w[i - 14] ^ w[i - 16], 1); u32 a = h[0], b = h[1], c = h[2], d = h[3], e = h[4];
  for (int i = 0; i < 80; i++) { u32 f, k; if (i < 20) { f = (b & c) | (~b & d); k = 0x5a827999; } else if (i < 40) { f = b ^ c ^ d; k = 0x6ed9eba1; } else if (i < 60) { f = (b & c) | (b & d) | (c & d); k = 0x8f1bbcdc; } else { f = b ^ c ^ d; k = 0xca62c1d6; } u32 t = rol(a, 5) + f + e + k + w[i]; e = d; d = c; c = rol(b, 30); b = a; a = t; } h[0] += a; h[1] += b; h[2] += c; h[3] += d; h[4] += e; }
static void m5(u32 *h, const u8 *p) { static const int S[16] = {7,12,17,22,5,9,14,20,4,11,16,23,6,10,15,21}; static u32 K[64]; if (!K[63]) for (int i = 0; i < 64; i++) K[i] = (u32)(i64)floor(fabs(sin(i + 1)) * 4294967296.0); u32 w[16]; memcpy(w, p, 64); u32 a = h[0], b = h[1], c = h[2], d = h[3];
  for (int i = 0; i < 64; i++) { u32 f; int g; if (i < 16) { f = (b & c) | (~b & d); g = i; } else if (i < 32) { f = (d & b) | (~d & c); g = (5 * i + 1) & 15; } else if (i < 48) { f = b ^ c ^ d; g = (3 * i + 5) & 15; } else { f = c ^ (b | ~d); g = (7 * i) & 15; } f += a + K[i] + w[g]; a = d; d = c; c = b; b += rol(f, S[(i / 16) * 4 + (i & 3)]); } h[0] += a; h[1] += b; h[2] += c; h[3] += d; }
static const u64 K5[80] = {0x428a2f98d728ae22ull,0x7137449123ef65cdull,0xb5c0fbcfec4d3b2full,0xe9b5dba58189dbbcull,0x3956c25bf348b538ull,0x59f111f1b605d019ull,0x923f82a4af194f9bull,0xab1c5ed5da6d8118ull,0xd807aa98a3030242ull,0x12835b0145706fbeull,0x243185be4ee4b28cull,0x550c7dc3d5ffb4e2ull,0x72be5d74f27b896full,0x80deb1fe3b1696b1ull,0x9bdc06a725c71235ull,0xc19bf174cf692694ull,0xe49b69c19ef14ad2ull,0xefbe4786384f25e3ull,0x0fc19dc68b8cd5b5ull,0x240ca1cc77ac9c65ull,0x2de92c6f592b0275ull,0x4a7484aa6ea6e483ull,0x5cb0a9dcbd41fbd4ull,0x76f988da831153b5ull,0x983e5152ee66dfabull,0xa831c66d2db43210ull,0xb00327c898fb213full,0xbf597fc7beef0ee4ull,0xc6e00bf33da88fc2ull,0xd5a79147930aa725ull,0x06ca6351e003826full,0x142929670a0e6e70ull,0x27b70a8546d22ffcull,0x2e1b21385c26c926ull,0x4d2c6dfc5ac42aedull,0x53380d139d95b3dfull,0x650a73548baf63deull,0x766a0abb3c77b2a8ull,0x81c2c92e47edaee6ull,0x92722c851482353bull,0xa2bfe8a14cf10364ull,0xa81a664bbc423001ull,0xc24b8b70d0f89791ull,0xc76c51a30654be30ull,0xd192e819d6ef5218ull,0xd69906245565a910ull,0xf40e35855771202aull,0x106aa07032bbd1b8ull,0x19a4c116b8d2d0c8ull,0x1e376c085141ab53ull,0x2748774cdf8eeb99ull,0x34b0bcb5e19b48a8ull,0x391c0cb3c5c95a63ull,0x4ed8aa4ae3418acbull,0x5b9cca4f7763e373ull,0x682e6ff3d6b2b8a3ull,0x748f82ee5defb2fcull,0x78a5636f43172f60ull,0x84c87814a1f0ab72ull,0x8cc702081a6439ecull,0x90befffa23631e28ull,0xa4506cebde82bde9ull,0xbef9a3f7b2c67915ull,0xc67178f2e372532bull,0xca273eceea26619cull,0xd186b8c721c0c207ull,0xeada7dd6cde0eb1eull,0xf57d4f7fee6ed178ull,0x06f067aa72176fbaull,0x0a637dc5a2c898a6ull,0x113f9804bef90daeull,0x1b710b35131c471bull,0x28db77f523047d84ull,0x32caab7b40c72493ull,0x3c9ebe0a15c9bebcull,0x431d67c49c100d4cull,0x4cc5d4becb3e42b6ull,0x597f299cfc657e2aull,0x5fcb6fab3ad6faecull,0x6c44198c4a475817ull};
static void s512(u64 *h, const u8 *p) { u64 w[80], v[8]; for (int i = 0; i < 16; i++) w[i] = (u64)be32(p + i * 8) << 32 | be32(p + i * 8 + 4); for (int i = 16; i < 80; i++) w[i] = w[i - 16] + (ror64(w[i - 15], 1) ^ ror64(w[i - 15], 8) ^ w[i - 15] >> 7) + w[i - 7] + (ror64(w[i - 2], 19) ^ ror64(w[i - 2], 61) ^ w[i - 2] >> 6); memcpy(v, h, 64);
  for (int i = 0; i < 80; i++) { u64 a = v[7] + (ror64(v[4], 14) ^ ror64(v[4], 18) ^ ror64(v[4], 41)) + ((v[4] & v[5]) ^ (~v[4] & v[6])) + K5[i] + w[i], b = (ror64(v[0], 28) ^ ror64(v[0], 34) ^ ror64(v[0], 39)) + ((v[0] & v[1]) ^ (v[0] & v[2]) ^ (v[1] & v[2])); v[7] = v[6]; v[6] = v[5]; v[5] = v[4]; v[4] = v[3] + a; v[3] = v[2]; v[2] = v[1]; v[1] = v[0]; v[0] = a + b; } for (int i = 0; i < 8; i++) h[i] += v[i]; }

/* kinds: 0 md5, 1 sha1, 2 sha256, 3 sha512, 4 sha384 */
static int hash(int kind, const u8 *d, i64 n, u8 *out) {
  u32 h[8]; u64 q[8]; int blk = kind >= 3 ? 128 : 64, i;
  static const u32 I2[8] = {0x6a09e667,0xbb67ae85,0x3c6ef372,0xa54ff53a,0x510e527f,0x9b05688c,0x1f83d9ab,0x5be0cd19}, I1[5] = {0x67452301,0xefcdab89,0x98badcfe,0x10325476,0xc3d2e1f0};
  static const u64 I5[8] = {0x6a09e667f3bcc908ull,0xbb67ae8584caa73bull,0x3c6ef372fe94f82bull,0xa54ff53a5f1d36f1ull,0x510e527fade682d1ull,0x9b05688c2b3e6c1full,0x1f83d9abfb41bd6bull,0x5be0cd19137e2179ull};
  if (kind == 2) memcpy(h, I2, 32); else if (kind == 3) memcpy(q, I5, 64); else if (kind == 4) { static const u64 I3[8] = {0xcbbb9d5dc1059ed8ull,0x629a292a367cd507ull,0x9159015a3070dd17ull,0x152fecd8f70e5939ull,0x67332667ffc00b31ull,0x8eb44a8768581511ull,0xdb0c2e0d64f98fa7ull,0x47b5481dbefa4fa4ull}; memcpy(q, I3, 64); } else memcpy(h, I1, 20);
#define STEP(p) (kind == 0 ? m5(h, p) : kind == 1 ? s1(h, p) : kind == 2 ? s256(h, p) : s512(q, p))
  i64 at = 0; for (; at + blk <= n; at += blk) STEP(d + at);
  u8 t[256]; memset(t, 0, sizeof t); i64 r = n - at; if (r) memcpy(t, d + at, r); t[r] = 0x80; int len = r + (kind >= 3 ? 17 : 9) > blk ? blk * 2 : blk; u64 bits = (u64)n * 8;
  if (kind == 0) memcpy(t + len - 8, &bits, 8); else { pb32(t + len - 8, bits >> 32); pb32(t + len - 4, (u32)bits); }
  STEP(t); if (len > blk) STEP(t + blk);
  if (kind == 0) { memcpy(out, h, 16); return 16; } if (kind >= 3) { for (i = 0; i < 8; i++) { pb32(out + i * 8, q[i] >> 32); pb32(out + i * 8 + 4, (u32)q[i]); } return kind == 4 ? 48 : 64; }
  int w = kind == 1 ? 5 : 8; for (i = 0; i < w; i++) pb32(out + i * 4, h[i]); return w * 4;
}
mc_bytes *cr_hash(i64 kind, mc_bytes *b) { mc_bytes *r = mc_bytes_new(64); r->len = hash((int)kind, b->data, b->len, r->data); return r; }
static int hmac(int kind, const u8 *k, i64 kn, const u8 *d, i64 n, u8 *out) {
  int blk = kind >= 3 ? 128 : 64; u8 kb[128]; memset(kb, 0, 128); if (kn > blk) hash(kind, k, kn, kb); else if (kn) memcpy(kb, k, kn); u8 *t = mc_alloc_atomic(blk + n + 1); for (int i = 0; i < blk; i++) t[i] = kb[i] ^ 0x36; if (n) memcpy(t + blk, d, n); u8 in[64]; int hl = hash(kind, t, blk + n, in); u8 o[256]; for (int i = 0; i < blk; i++) o[i] = kb[i] ^ 0x5c; memcpy(o + blk, in, hl); return hash(kind, o, blk + hl, out);
}
mc_bytes *cr_hmac(i64 kind, mc_bytes *k, mc_bytes *d) { mc_bytes *r = mc_bytes_new(64); r->len = hmac((int)kind, k->data, k->len, d->data, d->len, r->data); return r; }
/* PBKDF2-HMAC-SHA256 with precomputed pads */
mc_bytes *cr_pbkdf2(mc_bytes *pw, mc_bytes *salt, i64 iter, i64 len) {
  mc_bytes *r = mc_bytes_new(len); u8 kb[64]; memset(kb, 0, 64); if (pw->len > 64) hash(2, pw->data, pw->len, kb); else if (pw->len) memcpy(kb, pw->data, pw->len);
  static const u32 I[8] = {0x6a09e667,0xbb67ae85,0x3c6ef372,0xa54ff53a,0x510e527f,0x9b05688c,0x1f83d9ab,0x5be0cd19}; u32 hi[8], ho[8]; u8 x[64]; memcpy(hi, I, 32); memcpy(ho, I, 32); for (int i = 0; i < 64; i++) x[i] = kb[i] ^ 0x36; s256(hi, x); for (int i = 0; i < 64; i++) x[i] = kb[i] ^ 0x5c; s256(ho, x);
  for (i64 blk = 1, at = 0; at < len; blk++) { u8 *s = mc_alloc_atomic(salt->len + 4); memcpy(s, salt->data, salt->len); pb32(s + salt->len, (u32)blk); u8 u[32], t[32]; hmac(2, pw->data, pw->len, s, salt->len + 4, u); memcpy(t, u, 32);
    u8 b[64]; memset(b, 0, 64); b[32] = 0x80; pb32(b + 60, (64 + 32) * 8); for (i64 i = 1; i < iter; i++) { u32 h[8]; memcpy(b, u, 32); memcpy(h, hi, 32); s256(h, b); for (int j = 0; j < 8; j++) pb32(b + j * 4, h[j]); memcpy(h, ho, 32); s256(h, b); for (int j = 0; j < 8; j++) pb32(u + j * 4, h[j]); for (int j = 0; j < 32; j++) t[j] ^= u[j]; }
    for (int i = 0; i < 32 && at < len; i++) r->data[at++] = t[i]; } return r;
}
mc_bytes *cr_random(i64 n) {
  mc_bytes *b = mc_bytes_new(n);
#ifdef _WIN32
  if (BCryptGenRandom(NULL, b->data, (ULONG)n, BCRYPT_USE_SYSTEM_PREFERRED_RNG)) mc_fail(NULL, "no secure random numbers available");
#else
  for (i64 at = 0; at < n;) { ssize_t k = getrandom(b->data + at, n - at, 0); if (k > 0) at += k; }
#endif
  return b;
}
bool cr_same(mc_bytes *a, mc_bytes *b) { if (a->len != b->len) return false; u8 d = 0; for (i64 i = 0; i < a->len; i++) d |= a->data[i] ^ b->data[i]; return d == 0; }
/* AES-256 in counter mode; encryption and decryption are the same */
static u8 SB[256]; static u8 xt(u8 x) { return x << 1 ^ (x >> 7) * 0x1b; }
static void sbox(void) { if (SB[0]) return; u8 p = 1, q = 1; do { p = p ^ xt(p); q ^= q << 1; q ^= q << 2; q ^= q << 4; if (q & 0x80) q ^= 9; u8 x = q ^ (u8)(q << 1 | q >> 7) ^ (u8)(q << 2 | q >> 6) ^ (u8)(q << 3 | q >> 5) ^ (u8)(q << 4 | q >> 4); SB[p] = x ^ 0x63; } while (p != 1); SB[0] = 0x63; }
mc_bytes *cr_aes_ctr(mc_bytes *key, mc_bytes *iv, mc_bytes *d) {
  int nk = (int)key->len, rounds = nk == 16 ? 10 : 14; if ((nk != 32 && nk != 16) || iv->len != 16) mc_fail(NULL, "AES needs a key of 16 or 32 bytes and a nonce of 16 bytes"); sbox(); u8 k[240]; memcpy(k, key->data, nk); u8 rc = 1;
  for (int i = nk; i < 16 * (rounds + 1); i += 4) { u8 t[4]; memcpy(t, k + i - 4, 4); if (i % nk == 0) { u8 a = t[0]; t[0] = SB[t[1]] ^ rc; t[1] = SB[t[2]]; t[2] = SB[t[3]]; t[3] = SB[a]; rc = xt(rc); } else if (nk == 32 && i % 32 == 16) for (int j = 0; j < 4; j++) t[j] = SB[t[j]]; for (int j = 0; j < 4; j++) k[i + j] = k[i - nk + j] ^ t[j]; }
  mc_bytes *r = mc_bytes_new(d->len); u8 c[16]; memcpy(c, iv->data, 16);
  for (i64 at = 0; at < d->len; at += 16) { u8 s[16], t[16]; for (int i = 0; i < 16; i++) s[i] = c[i] ^ k[i]; for (int rd = 1; rd <= rounds; rd++) { for (int i = 0; i < 16; i++) t[i] = SB[s[(i + (i & 3) * 4) & 15]]; if (rd < rounds) for (int i = 0; i < 16; i += 4) { u8 a = t[i], b = t[i + 1], e = t[i + 2], f = t[i + 3], x = a ^ b ^ e ^ f; s[i] = a ^ x ^ xt(a ^ b); s[i + 1] = b ^ x ^ xt(b ^ e); s[i + 2] = e ^ x ^ xt(e ^ f); s[i + 3] = f ^ x ^ xt(f ^ a); } else memcpy(s, t, 16); for (int i = 0; i < 16; i++) s[i] ^= k[rd * 16 + i]; }
    for (int i = 0; i < 16 && at + i < d->len; i++) r->data[at + i] = d->data[at + i] ^ s[i]; for (int i = 15; i >= 0 && !++c[i]; i--) {} }
  return r;
}
