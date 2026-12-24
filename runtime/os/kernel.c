/* The part of the kernel that has to be C: processor tables, clock, log, and the last message. */
#include "os.h"
#include "font8.h"
#include <stdarg.h>
extern u8 tss[]; void cpu_segments(void *gdtr); extern volatile u32 *lapic; extern int x2apic, ps2_on; extern void *GC_stackbottom; int main(int, char**);
int __mingw_vsnprintf(char*, __SIZE_TYPE__, const char*, va_list);
static u64 gdt[7]; static struct __attribute__((packed)) { u16 n; u64 p; } gdtr, idtr; static u64 idt[512] __attribute__((aligned(16))); static u8 fault_stack[16384] __attribute__((aligned(16))), first_stack[4096] __attribute__((aligned(16)));

/* ------------------------------------------------------------ log */
static char logbuf[1 << 16]; static u64 logn; static bool ser;
void serial(const char *p, i64 n) { if (!ser) return; for (i64 i = 0; i < n; i++) { for (int k = 0; k < 100000 && !(inb(0x3FD) & 0x20); k++); outb(0x3F8, p[i]); } }
void klog(const char *p, i64 n) { serial(p, n); for (i64 i = 0; i < n; i++) logbuf[logn++ & (sizeof logbuf - 1)] = p[i]; }
mc_text hw_log(void) { u64 s = logn > sizeof logbuf ? logn - sizeof logbuf : 0; char *b = mc_alloc_atomic(logn - s + 1); for (u64 i = s; i < logn; i++) b[i - s] = logbuf[i & (sizeof logbuf - 1)]; return mc_mk(b, logn - s); }

/* ------------------------------------------------------------ the last message */
static void chr8(u32 x, u32 y, char c, u32 col, u32 k) { if (c < 32 || c > 126) c = ' '; u32 *fb = P2V(boot.fb); for (u32 j = 0; j < 16 * k; j++) for (u32 i = 0; i < 8 * k; i++) if (font8[c - 32][j / k] >> (7 - i / k) & 1 && x + i < boot.w && y + j < boot.h) fb[(y + j) * boot.stride + x + i] = col; }
static u32 str8(u32 x, u32 y, const char *s, u32 col, u32 k) { u32 x0 = x; for (; *s; s++) { if (*s == '\n' || x + 8 * k > boot.w - 40) { x = x0; y += 18 * k; if (*s == '\n') continue; } chr8(x, y, *s, col, k); x += 8 * k; } return y + 18 * k; }
void panic(const char *title, const char *text) {
  __asm__ volatile("cli"); static int again; if (again++) for (;;) __asm__ volatile("hlt");
  serial("\r\nPANIC ", 8); serial(title, strlen(title)); serial("\r\n", 2); serial(text, strlen(text)); serial("\r\n", 2);
  if (boot.fb) { u32 *fb = P2V(boot.fb); bool bgr = boot.format == 1; u32 bg = bgr ? 0x0b2f3a : 0x3a2f0b; for (u32 y = 0; y < boot.h; y++) for (u32 x = 0; x < boot.w; x++) fb[y * boot.stride + x] = bg;
    u32 y = str8(60, 70, "Mcode OS stopped", 0xffffff, 3); y = str8(60, y + 20, title, bgr ? 0xf2a93b : 0x3ba9f2, 2); y = str8(60, y + 10, text, 0xdce4f0, 1); y = str8(60, y + 24, "Your files are safe on the disk. Hold the power button, or press Ctrl+Alt+Del in a virtual machine, to start again.", 0x9fb6c4, 1);
    str8(60, y + 20, "Last messages:", 0x9fb6c4, 1); y += 44; char line[200]; u64 a = logn > 1400 ? logn - 1400 : 0; int n = 0; for (u64 i = a; i < logn && y < boot.h - 30; i++) { char c = logbuf[i & (sizeof logbuf - 1)]; if (c == '\n' || n == 198) { line[n] = 0; y = str8(60, y, line, 0x7f98a8, 1); n = 0; } else if (c >= 32) line[n++] = c; } }
  for (;;) __asm__ volatile("cli; hlt");
}
typedef struct { u64 r15, r14, r13, r12, r11, r10, r9, r8, rdi, rsi, rbp, rbx, rdx, rcx, rax, vec, err, rip, cs, rflags, rsp, ss; } Frame;
static const char *trap_name(u64 v) { static const char *n[] = {"division by zero", "debug", "NMI", "breakpoint", "overflow", "bounds", "invalid instruction", "no FPU", "double fault", "", "bad TSS", "segment missing", "stack fault", "protection fault", "page fault", "", "floating point error", "alignment", "machine check", "SIMD error"}; return v < 20 ? n[v] : "unknown"; }
void fatal_trap(Frame *f, u64 cr2) { char b[600]; va_list no; (void)no; extern int mc_snprintf(char*, __SIZE_TYPE__, const char*, ...);
  mc_snprintf(b, sizeof b, "%s at %llx (kernel image starts at %llx, offset %llx)\naddress %llx  error %llx\nrax %llx rbx %llx rcx %llx rdx %llx\nrsi %llx rdi %llx rbp %llx rsp %llx\nr8 %llx r9 %llx r10 %llx r11 %llx\n%s", trap_name(f->vec), f->rip, boot.image + KBASE, f->rip - boot.image - KBASE, cr2, f->err, f->rax, f->rbx, f->rcx, f->rdx, f->rsi, f->rdi, f->rbp, f->rsp, f->r8, f->r9, f->r10, f->r11, mc_here ? mc_here : "");
  panic("The kernel made a mistake", b); }
int mc_snprintf(char *b, __SIZE_TYPE__ n, const char *f, ...) { va_list ap; va_start(ap, f); int r = __mingw_vsnprintf(b, n, f, ap); va_end(ap); return r; }
void raise_overflow(void) { mc_fail_kind("stack", NULL, "too much stack was used (endless recursion?)"); }

/* ------------------------------------------------------------ processor */
static void gate(int v, u64 f, int ist) { idt[v * 2] = (f & 0xffff) | 8ull << 16 | (u64)ist << 32 | 0x8Eull << 40 | (f >> 16 & 0xffff) << 48; idt[v * 2 + 1] = f >> 32; }
static void lw(u32 r, u32 v) { if (x2apic) wrmsr(0x800 + (r >> 4), v); else lapic[r / 4] = v; }
static u32 lr(u32 r) { return x2apic ? (u32)rdmsr(0x800 + (r >> 4)) : lapic[r / 4]; }
void cpu_init(void) {
  u64 t = (u64)tss; *(u64*)(tss + 4) = (u64)first_stack + sizeof first_stack; *(u64*)(tss + 36) = (u64)fault_stack + sizeof fault_stack; *(u16*)(tss + 102) = 104;
  gdt[1] = 0x00209A0000000000ull; gdt[2] = 0x0000920000000000ull; gdt[3] = 0x0000F20000000000ull; gdt[4] = 0x0020FA0000000000ull;
  gdt[5] = 103 | (t & 0xffffff) << 16 | 0x89ull << 40 | (t >> 24 & 0xff) << 56; gdt[6] = t >> 32;
  gdtr.n = sizeof gdt - 1; gdtr.p = (u64)gdt; cpu_segments(&gdtr); __asm__ volatile("ltr %w0" : : "r"(0x28));
  for (int i = 0; i < 256; i++) gate(i, isr_table[i < 40 ? i : 39], i == 2 || i == 8 || i == 18); idtr.n = sizeof idt / 16 * 0 + 4095; idtr.p = (u64)idt; __asm__ volatile("lidt %0" : : "m"(idtr));
  u64 v; __asm__ volatile("mov %%cr0,%0" : "=r"(v)); v = (v & ~0xCull) | 0x10022; __asm__ volatile("mov %0,%%cr0" : : "r"(v)); /* FPU on, write protection for the kernel too */
  __asm__ volatile("mov %%cr4,%0" : "=r"(v)); v = (v & ~(1ull << 18)) | 0x600; __asm__ volatile("mov %0,%%cr4" : : "r"(v)); __asm__ volatile("fninit"); { u32 mx = 0x1F80; __asm__ volatile("ldmxcsr %0" : : "m"(mx)); }
  wrmsr(0x277, 0x0007040600070106ull); /* page attribute 1 = write combining */
  wrmsr(0xC0000080, rdmsr(0xC0000080) | 0x801); wrmsr(0xC0000081, 8ull << 32); wrmsr(0xC0000082, (u64)sys_entry); wrmsr(0xC0000084, 0x47700);
  outb(0x21, 0xff); outb(0xA1, 0xff); /* the old interrupt controller stays silent; devices are polled */
  outb(0x3F9, 0); outb(0x3FB, 0x80); outb(0x3F8, 1); outb(0x3F9, 0); outb(0x3FB, 3); outb(0x3FA, 0xC7); outb(0x3FC, 0x0B); outb(0x3FF, 0x5A); ser = inb(0x3FF) == 0x5A;
  u64 b = rdmsr(0x1B); x2apic = b >> 10 & 1; if (!x2apic) { wrmsr(0x1B, b | 0x800); lapic = P2V(b & 0xffffff000ull); io_map(b & 0xffffff000ull, 4096); }
  /* the timer: 1000 ticks a second, measured with the time stamp counter */
  lw(0xF0, 0x127); lw(0x80, 0); lw(0x3E0, 3); lw(0x320, 0x10020); lw(0x380, 0xffffffff); u64 s = rdtsc(); while (rdtsc() - s < boot.tsc_hz / 100) __asm__ volatile("pause"); u32 n = (0xffffffff - lr(0x390)) / 10; lw(0x320, 0x20020); lw(0x380, n ? n : 1);
}
void kernel_main(void) {
  cpu_init(); screen_map(); GC_stackbottom = (void*)(KSTACK + KSTACK_SIZE - 64); __asm__ volatile("sti");
  static char *a[] = {"kernel", NULL}; main(1, a);
}
void __main(void) {}
