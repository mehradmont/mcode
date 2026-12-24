/* From the firmware (UEFI) to a 64-bit kernel with its own memory map, interrupts and clock. */
#include "os.h"
BootInfo boot; u64 kernel_cr3; u64 pm_total, pm_used, pm_top;
typedef struct { u32 a; u16 b, c; u8 d[8]; } Guid;
#define EFI __attribute__((ms_abi))
#define FN(o, i) (((void**)(o))[i])
static const Guid G_GOP = {0x9042a9de, 0x23dc, 0x4a38, {0x96, 0xfb, 0x7a, 0xde, 0xd0, 0x80, 0x51, 0x6a}}, G_IMAGE = {0x5B1B31A1, 0x9562, 0x11d2, {0x8E, 0x3F, 0, 0xA0, 0xC9, 0x69, 0x72, 0x3B}},
  G_FS = {0x964e5b22, 0x6459, 0x11d2, {0x8e, 0x39, 0, 0xa0, 0xc9, 0x69, 0x72, 0x3b}}, G_BLOCK = {0x964e5b21, 0x6459, 0x11d2, {0x8e, 0x39, 0, 0xa0, 0xc9, 0x69, 0x72, 0x3b}},
  G_ACPI = {0x8868e871, 0xe4f1, 0x11d3, {0xbc, 0x22, 0, 0x80, 0xc7, 0x3c, 0x88, 0x81}};
static void *bs, *rt, *con;
static void put(const u16 *s) { if (con) ((void EFI (*)(void*, const u16*))FN(con, 1))(con, s); }
static void stop(const u16 *s) { put(s); for (;;) __asm__ volatile("hlt"); }
static u64 pages(u64 n) { u64 a = 0; if (((u64 EFI (*)(u32, u32, u64, u64*))FN(bs, 5))(0, 2, n, &a)) stop(u"Mcode OS: not enough memory\r\n"); memset((void*)a, 0, n * PAGE); return a; }
static u64 proto(void *h, const Guid *g) { void *p = NULL; return ((u64 EFI (*)(void*, const Guid*, void**))FN(bs, 19))(h, g, &p) ? 0 : (u64)p; }

/* the wish for a screen size is in \System\display.txt, such as 1280x800 */
static void wanted(void *dev, u32 *w, u32 *h) {
  void *fs = (void*)proto(dev, &G_FS), *root = NULL, *f = NULL; char b[32]; u64 n = 31;
  if (!fs || ((u64 EFI (*)(void*, void**))FN(fs, 1))(fs, &root)) return;
  if (((u64 EFI (*)(void*, void**, const u16*, u64, u64))FN(root, 1))(root, &f, u"\\System\\display.txt", 1, 0)) return;
  if (((u64 EFI (*)(void*, u64*, void*))FN(f, 4))(f, &n, b)) return;
  ((u64 EFI (*)(void*))FN(f, 2))(f); b[n] = 0; u32 v[2] = {0, 0}; int k = 0;
  for (char *p = b; *p; p++) { if (*p >= '0' && *p <= '9') v[k] = v[k] * 10 + (*p - '0'); else if (*p == 'x' && !k) k = 1; else break; }
  if (v[0] >= 640 && v[1] >= 480) { *w = v[0]; *h = v[1]; }
}
static void screen(void *dev) {
  void *g = NULL; if (((u64 EFI (*)(const Guid*, void*, void**))FN(bs, 40))(&G_GOP, NULL, &g) || !g) stop(u"Mcode OS needs a graphics screen (UEFI GOP)\r\n");
  u32 w = 1280, h = 800; wanted(dev, &w, &h);
  u32 *mode = FN(g, 3); u32 best = mode[1]; u64 score = ~0ull;
  for (u32 i = 0; i < mode[0]; i++) { u64 sz; u32 *in; if (((u64 EFI (*)(void*, u32, u64*, u32**))FN(g, 0))(g, i, &sz, &in)) continue; if (in[3] > 1 || in[1] < 800 || in[2] < 600) continue;
    u64 d = (in[1] > w ? (in[1] - w) * 3ull : w - in[1]) + (in[2] > h ? (in[2] - h) * 3ull : h - in[2]); if (d < score) { score = d; best = i; } }
  if (best != mode[1]) ((u64 EFI (*)(void*, u32))FN(g, 1))(g, best);
  mode = FN(g, 3); u32 *in = *(u32**)(mode + 2); boot.fb = *(u64*)(mode + 6); boot.w = in[1]; boot.h = in[2]; boot.format = in[3]; boot.stride = in[8];
}

/* page tables: 512 entries on four levels */
static u64 pool, pool_end;
static u64 table(void) { if (pool < pool_end) { u64 p = pool; pool += PAGE; return p; } u64 p = pm_alloc(1); if (p) memset(P2V(p), 0, PAGE); return p; }
static u64 virt_base; /* 0 while the firmware's memory map is active */
static u64 *T(u64 p) { return (u64*)((p & 0x000ffffffffff000ull) + virt_base); }
static u64 *step(u64 *t, u64 i, u64 flags) { if (!(t[i] & 1)) { u64 n = table(); if (!n) return NULL; t[i] = n | 3 | (flags & 4); } else t[i] |= flags & 4; return T(t[i]); }
bool vm_map(u64 cr3, u64 v, u64 p, u64 flags) { u64 *t = T(cr3); for (int s = 39; s > 12; s -= 9) if (!(t = step(t, v >> s & 511, flags))) return false; t[v >> 12 & 511] = p | flags | 1; return true; }
static void map_big(u64 cr3, u64 v, u64 p, u64 flags) { u64 *t = step(step(T(cr3), v >> 39 & 511, 0), v >> 30 & 511, 0); t[v >> 21 & 511] = p | flags | 0x83; }
u64 vm_walk(u64 cr3, u64 v, u64 *flags) { u64 *t = T(cr3); for (int s = 39; s > 12; s -= 9) { u64 e = t[v >> s & 511]; if (!(e & 1)) return ~0ull; t = T(e); } u64 e = t[v >> 12 & 511]; if (!(e & 1)) return ~0ull; if (flags) *flags = e; return (e & 0x000ffffffffff000ull) | (v & 4095); }
/* device memory that lies above the memory that is mapped already */
static u64 io_done;
static void remap(u64 p, u64 n, u64 flags) { for (u64 a = p & ~0x1fffffull; a < p + n; a += 0x200000) { map_big(kernel_cr3, a + KBASE, a, flags); __asm__ volatile("invlpg (%0)" : : "r"(a + KBASE)); } }
void io_map(u64 p, u64 n) { if (p + n > io_done) remap(p, n, 0x18); }
/* writes to the screen may be collected (page attribute 1 = write combining, see cpu_init) */
void screen_map(void) { remap(boot.fb, (u64)boot.stride * boot.h * 4, 0x08); }

/* physical memory: one bit for every page, 1 = in use */
static u64 *bits; static u64 next;
void pm_init(u64 b, u64 top) { bits = (u64*)b; pm_top = top; memset(bits, 0xff, top / PAGE / 8); }
void pm_free(u64 p, u64 n) { u64 i = p / PAGE; for (u64 k = 0; k < n; k++, i++) if (i < pm_top / PAGE && bits[i >> 6] >> (i & 63) & 1) { bits[i >> 6] &= ~(1ull << (i & 63)); pm_used--; } if (p / PAGE < next) next = p / PAGE; }
u64 pm_alloc(u64 n) {
  u64 end = pm_top / PAGE, run = 0, start = 0; if (!n) return 0;
  for (u64 i = n == 1 ? next : 256; i < end; i++) {
    if (!(i & 63) && bits[i >> 6] == ~0ull) { run = 0; i += 63; continue; }
    if (bits[i >> 6] >> (i & 63) & 1) { run = 0; continue; }
    if (!run++) start = i;
    if (run == n) { for (u64 k = start; k < start + n; k++) bits[k >> 6] |= 1ull << (k & 63); pm_used += n; if (n == 1) next = start + 1; return start * PAGE; }
  }
  return 0;
}

static void go(void) { kernel_main(); panic("The kernel has ended", ""); }
/* the image was loaded somewhere in low memory; all addresses in it move up by KBASE */
static void move_image(void) {
  u8 *b = (u8*)boot.image; u8 *pe = b + *(u32*)(b + 60); u32 rva = *(u32*)(pe + 24 + 112 + 5 * 8), sz = *(u32*)(pe + 24 + 112 + 5 * 8 + 4); u8 *p = b + rva, *end = p + sz;
  while (p + 8 <= end) { u32 pg = ((u32*)p)[0], n = ((u32*)p)[1]; if (n < 8) break; u16 *e = (u16*)(p + 8); for (u32 i = 0; i < (n - 8) / 2; i++) if (e[i] >> 12 == 10) *(u64*)(b + pg + (e[i] & 4095)) += KBASE; p += n; }
}
u64 EFI efi_main(void *image, void *st) {
  bs = FN(st, 12); rt = FN(st, 11); con = FN(st, 8);
  ((u64 EFI (*)(u64, u64, u64, void*))FN(bs, 32))(0, 0, 0, NULL); /* no watchdog */
  u64 *li = (u64*)proto(image, &G_IMAGE); void *dev = (void*)li[3]; boot.image = li[8]; boot.image_size = li[9]; boot.runtime = rt;
  /* which disk did we start from? the serial number of its file system tells */
  u64 *bio = (u64*)proto(dev, &G_BLOCK); if (bio) { u8 *m = (u8*)bio[1]; u8 *sec = (u8*)pages(1); if (!((u64 EFI (*)(void*, u32, u64, u64, void*))FN(bio, 3))(bio, *(u32*)m, 0, *(u32*)(m + 12) > PAGE ? PAGE : *(u32*)(m + 12), sec)) memcpy(&boot.serial, sec + 67, 4); }
  u64 n = ((u64*)st)[13]; u8 *ct = (u8*)((u64*)st)[14]; for (u64 i = 0; i < n; i++, ct += 24) if (!memcmp(ct, &G_ACPI, 16)) boot.rsdp = *(u64*)(ct + 16);
  screen(dev);
  u64 a = rdtsc(); ((u64 EFI (*)(u64))FN(bs, 31))(40000); boot.tsc_hz = (rdtsc() - a) * 25;
  /* everything that is needed later comes from the firmware now */
  u64 msz = 0, key, dsz; u32 dv; ((u64 EFI (*)(u64*, void*, u64*, u64*, u32*))FN(bs, 7))(&msz, NULL, &key, &dsz, &dv); u64 mpages = (msz + 16384) / PAGE + 1; u8 *map = (u8*)pages(mpages);
  u64 top = 0; msz = mpages * PAGE; if (((u64 EFI (*)(u64*, void*, u64*, u64*, u32*))FN(bs, 7))(&msz, map, &key, &dsz, &dv)) stop(u"no memory map\r\n");
  for (u8 *d = map; d < map + msz; d += dsz) { u32 t = *(u32*)d; u64 e = *(u64*)(d + 8) + *(u64*)(d + 24) * PAGE; if ((t >= 1 && t <= 7) || t == 9 || t == 10) if (e > top) top = e; }
  u64 cover = (top + 0x3fffffff) & ~0x3fffffffull; if (cover < 1ull << 32) cover = 1ull << 32;
  u64 np = 280 + cover / (1ull << 30) * 2 + (KSTACK_SIZE >> 21) + 8; pool = pages(np); pool_end = pool + np * PAGE;
  u64 bmp = pages(top / PAGE / 8 / PAGE + 1), stack = pages(KSTACK_SIZE / PAGE);
  kernel_cr3 = table();
  for (u64 p = 0; p < cover; p += 0x200000) map_big(kernel_cr3, KBASE + p, p, 0);
  { u64 *t = T(kernel_cr3); for (u64 i = 0; i <= (cover - 1) >> 39; i++) t[i] = t[256 + i]; for (int i = 256; i < 512; i++) if (!(t[i] & 1)) t[i] = table() | 3; } /* the low copy is for the firmware's own code; the upper half never changes again, so programs can share it */
  io_done = cover;
  for (u64 i = 0x10000 / PAGE; i < KSTACK_SIZE / PAGE; i++) vm_map(kernel_cr3, KSTACK + i * PAGE, stack + i * PAGE, 3);
  for (int i = 0; ; i++) { msz = mpages * PAGE; ((u64 EFI (*)(u64*, void*, u64*, u64*, u32*))FN(bs, 7))(&msz, map, &key, &dsz, &dv); if (!((u64 EFI (*)(void*, u64))FN(bs, 29))(image, key)) break; if (i > 8) stop(u"the firmware does not let go\r\n"); }
  __asm__ volatile("cli");
  move_image(); __asm__ volatile("" : : : "memory");
  /* from here on only our own memory is used */
  virt_base = 0; pm_init(bmp, top); pm_used = top / PAGE; boot.ram = 0;
  for (u8 *d = map; d < map + msz; d += dsz) { u32 t = *(u32*)d; u64 s = *(u64*)(d + 8), k = *(u64*)(d + 24); if (t == 1 || t == 2 || t == 3 || t == 4 || t == 7) boot.ram += k * PAGE; if (t == 3 || t == 4 || t == 7) { if (s < 0x100000) { u64 c = (0x100000 - s) / PAGE; if (c >= k) continue; s += c * PAGE; k -= c; } pm_free(s, k); } }
  pm_total = boot.ram / PAGE; bits = P2V(bits); virt_base = KBASE; next = 256; pm_used = 0;
  cpu_start(kernel_cr3, KSTACK + KSTACK_SIZE - 64, (void(*)(void))((u64)go >= KBASE ? (u64)go : (u64)go + KBASE));
  return 0;
}
