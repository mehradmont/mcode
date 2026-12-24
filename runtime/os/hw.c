/* The functions behind the Mcode library 'hardware'. Addresses are physical addresses. */
#include "os.h"
extern volatile u16 in_ring[1024]; extern volatile u32 in_head, in_tail; extern int ps2_on; int mc_snprintf(char*, __SIZE_TYPE__, const char*, ...);
/* ports and device memory */
i64 hw_in(i64 port, i64 size) { u32 v = 0; if (size == 1) v = inb((u16)port); else if (size == 2) { u16 w; __asm__ volatile("inw %1,%0" : "=a"(w) : "Nd"((u16)port)); v = w; } else __asm__ volatile("inl %1,%0" : "=a"(v) : "Nd"((u16)port)); return v; }
void hw_out(i64 port, i64 v, i64 size) { if (size == 1) outb((u16)port, (u8)v); else if (size == 2) __asm__ volatile("outw %0,%1" : : "a"((u16)v), "Nd"((u16)port)); else __asm__ volatile("outl %0,%1" : : "a"((u32)v), "Nd"((u16)port)); }
void hw_map(i64 p, i64 n) { io_map((u64)p, (u64)n); }
i64 hw_get(i64 p, i64 size) { void *a = P2V(p); __asm__ volatile("" : : : "memory"); return size == 1 ? *(volatile u8*)a : size == 2 ? *(volatile u16*)a : size == 4 ? *(volatile u32*)a : *(volatile i64*)a; }
void hw_put(i64 p, i64 v, i64 size) { void *a = P2V(p); if (size == 1) *(volatile u8*)a = (u8)v; else if (size == 2) *(volatile u16*)a = (u16)v; else if (size == 4) *(volatile u32*)a = (u32)v; else *(volatile i64*)a = v; __asm__ volatile("" : : : "memory"); }
i64 hw_alloc(i64 n) { u64 k = ((u64)n + PAGE - 1) / PAGE, p = pm_alloc(k); if (!p) mc_fail_kind("memory", NULL, "there is not enough memory for %lld bytes", n); memset(P2V(p), 0, k * PAGE); return (i64)p; }
void hw_free(i64 p, i64 n) { pm_free((u64)p, ((u64)n + PAGE - 1) / PAGE); }
static void span(mc_bytes *b, i64 at, i64 n) { if (at < 0 || n < 0 || at + n > b->len) mc_fail_kind("index", NULL, "%lld bytes at position %lld do not fit into %lld bytes", n, at, b->len); }
void hw_load(i64 p, mc_bytes *b, i64 at, i64 n) { span(b, at, n); memcpy(b->data + at, P2V(p), n); }
void hw_store(i64 p, mc_bytes *b, i64 at, i64 n) { span(b, at, n); memcpy(P2V(p), b->data + at, n); }
/* time, processor, memory */
i64 hw_ticks(void) { return (i64)ticks; }
i64 hw_micros(void) { return (i64)(rdtsc() / (boot.tsc_hz / 1000000 ? boot.tsc_hz / 1000000 : 1)); }
static u64 idle_sum; void hw_wait(void) { u64 a = rdtsc(); __asm__ volatile("sti; hlt"); idle_sum += rdtsc() - a; }
i64 hw_idle(void) { return (i64)(idle_sum / (boot.tsc_hz / 1000000 ? boot.tsc_hz / 1000000 : 1)); }
extern __SIZE_TYPE__ GC_get_heap_size(void), GC_get_free_bytes(void);
i64 hw_info(i64 k) { switch (k) { case 0: return boot.w; case 1: return boot.h; case 2: return (i64)(pm_total * PAGE); case 3: return (i64)(pm_used * PAGE); case 4: return boot.serial; case 5: return (i64)boot.rsdp; case 6: return (i64)boot.tsc_hz; case 7: return (i64)GC_get_heap_size(); case 8: return (i64)GC_get_free_bytes(); case 9: return (i64)boot.image_size; } return 0; }
mc_text hw_cpu(void) { u32 r[13]; cpuid(0x80000000, 0, r); if (r[0] < 0x80000004) return MC_LIT("x86-64 processor"); for (int i = 0; i < 3; i++) cpuid(0x80000002 + i, 0, r + i * 4); r[12] = 0; char *s = (char*)r; while (*s == ' ') s++; return mc_cs(s); }
/* the first keyboard and mouse controller: a byte, +256 when it came from the mouse, or -1 */
i64 hw_input(void) { if (in_tail == in_head) return -1; i64 v = in_ring[in_tail]; in_tail = (in_tail + 1) & 1023; return v; }
void hw_input_on(bool on) { ps2_on = on; }
void hw_power(i64 kind) { /* 0 off, 1 restart: the firmware does it, with its own view of memory */
  __asm__ volatile("cli"); set_cr3(kernel_cr3); ((void __attribute__((ms_abi)) (*)(u32, u64, u64, void*))((void**)boot.runtime)[13])(kind ? 0 : 2, 0, 0, NULL); outb(0x64, 0xFE); panic("It is now safe to turn off your computer", ""); }
void hw_panic(mc_text title, mc_text t) { panic(mc_cstr(title), mc_cstr(t)); }
/* the screen: pixels are 0xAARRGGBB */
void hw_show(mc_bytes *px, i64 W, i64 H, i64 x, i64 y, i64 w, i64 h) {
  if (px->len < W * H * 4) return; if (x < 0) { w += x; x = 0; } if (y < 0) { h += y; y = 0; } if (x + w > W) w = W - x; if (y + h > H) h = H - y; if (x + w > boot.w) w = boot.w - x; if (y + h > boot.h) h = boot.h - y; if (w <= 0 || h <= 0) return;
  u32 *fb = P2V(boot.fb), *s = (u32*)px->data; for (i64 j = y; j < y + h; j++) { u32 *d = fb + j * boot.stride + x, *q = s + j * W + x; if (boot.format == 1) memcpy(d, q, w * 4); else for (i64 i = 0; i < w; i++) { u32 c = q[i]; d[i] = (c & 0xff00ff00) | (c >> 16 & 0xff) | (c & 0xff) << 16; } } }

/* ------------------------------------------------------------ programs */
/* a space is the memory that one program sees; its lower half is its own, the upper half belongs to the kernel */
#define UTOP 0x7FFFFFFF0000ull
i64 pr_space(void) { u64 p = pm_alloc(1); if (!p) mc_fail_kind("memory", NULL, "there is not enough memory for another program"); u64 *t = P2V(p), *k = P2V(kernel_cr3); memset(t, 0, 2048); memcpy(t + 256, k + 256, 2048); return (i64)p; }
static u64 pf(i64 prot) { return 4 | (prot & 2 ? 2 : 0) | (prot & 4 ? 0 : 1ull << 63); } /* 1 read, 2 write, 4 run */
bool pr_map(i64 cr3, i64 v, i64 n, i64 prot) { if (v < 0x10000 || n <= 0 || (u64)v + n > UTOP) return false; u64 a = (u64)v & ~4095ull, e = ((u64)v + n + 4095) & ~4095ull; for (; a < e; a += PAGE) { if (vm_walk((u64)cr3, a, NULL) != ~0ull) continue; u64 p = pm_alloc(1); if (!p) return false; memset(P2V(p), 0, PAGE); if (!vm_map((u64)cr3, a, p, pf(prot))) return false; } return true; }
static u64 *slot(u64 cr3, u64 v) { u64 *t = P2V(cr3); for (int s = 39; s > 12; s -= 9) { u64 e = t[v >> s & 511]; if (!(e & 1)) return NULL; t = P2V(e & 0x000ffffffffff000ull); } return &t[v >> 12 & 511]; }
void pr_protect(i64 cr3, i64 v, i64 n, i64 prot) { if (v < 0 || (u64)v + n > UTOP) return; for (u64 a = (u64)v & ~4095ull; a < (u64)v + n; a += PAGE) { u64 *e = slot((u64)cr3, a); if (e && *e & 1) { *e = (*e & 0x000ffffffffff000ull) | pf(prot) | 1; __asm__ volatile("invlpg (%0)" : : "r"(a)); } } }
void pr_unmap(i64 cr3, i64 v, i64 n) { if (v < 0 || (u64)v + n > UTOP) return; for (u64 a = (u64)v & ~4095ull; a < (u64)v + n; a += PAGE) { u64 *e = slot((u64)cr3, a); if (e && *e & 1) { pm_free(*e & 0x000ffffffffff000ull, 1); *e = 0; __asm__ volatile("invlpg (%0)" : : "r"(a)); } } }
static void drop(u64 p, int level) { u64 *t = P2V(p); for (int i = 0; i < (level == 4 ? 256 : 512); i++) if (t[i] & 1) { u64 q = t[i] & 0x000ffffffffff000ull; if (level > 1) drop(q, level - 1); else pm_free(q, 1); } pm_free(p, 1); }
void pr_drop(i64 cr3) { if (get_cr3() == (u64)cr3) set_cr3(kernel_cr3); drop((u64)cr3, 4); }
static bool each(i64 cr3, i64 v, u8 *b, i64 n, bool write) { if (n < 0 || v < 0 || (u64)v + n > UTOP) return false; while (n > 0) { u64 f = 0, p = vm_walk((u64)cr3, (u64)v, &f); if (p == ~0ull || !(f & 4)) return false; i64 k = PAGE - ((u64)v & 4095); if (k > n) k = n; if (write) memcpy(P2V(p), b, k); else memcpy(b, P2V(p), k); b += k; v += k; n -= k; } return true; }
bool pr_read(i64 cr3, i64 v, mc_bytes *b, i64 at, i64 n) { span(b, at, n); return each(cr3, v, b->data + at, n, false); }
bool pr_write(i64 cr3, i64 v, mc_bytes *b, i64 at, i64 n) { span(b, at, n); return each(cr3, v, b->data + at, n, true); }
i64 pr_get(i64 cr3, i64 v, i64 size) { u64 x = 0; each(cr3, v, (u8*)&x, size, false); return (i64)x; }
bool pr_put(i64 cr3, i64 v, i64 x, i64 size) { return each(cr3, v, (u8*)&x, size, true); }
mc_text pr_text(i64 cr3, i64 v, i64 max) { mc_buf b = {0}; char c; while (max-- > 0 && each(cr3, v++, (u8*)&c, 1, false) && c) mc_buf_ch(&b, c); return b.n ? mc_mk(b.p, b.n) : MC_LIT(""); }
mc_text mc_from_wide(const u16 *w, i64 n);
mc_text pr_wide(i64 cr3, i64 v, i64 max) { u16 w[1024]; i64 n = 0; if (max > 1024) max = 1024; while (n < max && each(cr3, v, (u8*)&w[n], 2, false) && w[n]) { n++; v += 2; } return mc_from_wide(w, n); }
/* a thread: the saved state of the processor */
void *pr_thread(i64 cr3, i64 rip, i64 rsp, i64 gs) { Ctx *c = P2V(hw_alloc(sizeof(Ctx))); c->cr3 = (u64)cr3; c->rip = (u64)rip; c->rsp = (u64)rsp; c->gs = (u64)gs; c->cs = USER_CS; c->ss = USER_SS; c->rflags = 0x202; *(u16*)c->fx = 0x37f; *(u32*)(c->fx + 24) = 0x1f80; return c; }
void pr_end(void *c) { pm_free(V2P(c), 1); }
/* registers: 0 rax 1 rcx 2 rdx 3 r8 4 r9 5 rsp 6 rip 7 vec 8 err 9 cr2 10 rbx 11 r10 */
static u64 *reg(Ctx *c, i64 r) { switch (r) { case 0: return &c->rax; case 1: return &c->rcx; case 2: return &c->rdx; case 3: return &c->r8; case 4: return &c->r9; case 5: return &c->rsp; case 6: return &c->rip; case 7: return &c->vec; case 8: return &c->err; case 9: return &c->cr2; case 10: return &c->rbx; case 11: return &c->r10; } mc_fail(NULL, "there is no register %lld", r); }
i64 pr_reg(void *c, i64 r) { return (i64)*reg(c, r); }
void pr_set(void *c, i64 r, i64 v) { *reg(c, r) = (u64)v; }
/* the whole state in the form that Windows programs know (CONTEXT, 1232 bytes) */
void pr_context(void *v, mc_bytes *b, bool set) { Ctx *c = v; if (b->len < 1232) mc_fail(NULL, "the context needs 1232 bytes"); u8 *d = b->data; u64 *q = (u64*)(d + 0x78), *r[17] = {&c->rax, &c->rcx, &c->rdx, &c->rbx, &c->rsp, &c->rbp, &c->rsi, &c->rdi, &c->r8, &c->r9, &c->r10, &c->r11, &c->r12, &c->r13, &c->r14, &c->r15, &c->rip};
  if (!set) { memset(d, 0, 1232); for (int i = 0; i < 17; i++) q[i] = *r[i]; *(u32*)(d + 0x30) = 0x10001f; *(u32*)(d + 0x34) = *(u32*)(c->fx + 24); *(u16*)(d + 0x38) = 0x33; *(u16*)(d + 0x42) = 0x2b; *(u32*)(d + 0x44) = (u32)c->rflags; memcpy(d + 0x100, c->fx, 512); return; }
  u32 fl = *(u32*)(d + 0x30); if (fl & 1) { c->rip = q[16]; c->rsp = q[4]; c->rflags = (*(u32*)(d + 0x44) & 0xCD5) | 0x202; } if (fl & 2) for (int i = 0; i < 16; i++) if (i != 4) *r[i] = q[i]; if (fl & 8) { memcpy(c->fx, d + 0x100, 512); *(u32*)(c->fx + 24) = *(u32*)(d + 0x34) & 0xffbf; } }
/* runs a thread until something happens; 256 = system call, 32 = its time slice is over, below 32 = it failed */
i64 pr_run(void *c) { cpu_enter(c); return (i64)((Ctx*)c)->vec; }

/* ------------------------------------------------------------ for the library 'time' */
static f64 time_base; void hw_set_time(f64 s) { time_base = s - ticks / 1000.0; }
f64 sys_now(void) { return time_base + ticks / 1000.0; } f64 sys_clock(void) { return ticks / 1000.0; } void sys_sleep(f64 s) { u64 e = ticks + (u64)(s * 1000); while (ticks < e) hw_wait(); }
i64 sys_utc_offset(f64 at) { (void)at; return 0; }
mc_text sys_info(i64 k) { return k == 0 ? MC_LIT("mcode") : MC_LIT(""); }
