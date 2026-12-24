/* What happens on an interrupt. Compiled without floating point registers,
   because it runs in the middle of anything else. */
typedef unsigned long long u64; typedef unsigned int u32; typedef unsigned short u16; typedef unsigned char u8;
typedef struct { u64 r15, r14, r13, r12, r11, r10, r9, r8, rdi, rsi, rbp, rbx, rdx, rcx, rax, vec, err, rip, cs, rflags, rsp, ss; u8 fx[512]; u64 gs, cr3, cr2; } Frame;
#define KSTACK 0xFFFFC00000000000ull
volatile u64 ticks; volatile u32 *lapic; int x2apic;
/* bytes from the old keyboard and mouse controller wait here for the driver (which is written in Mcode) */
volatile u16 in_ring[1024]; volatile u32 in_head, in_tail; int ps2_on;
static inline u8 inb(u16 p) { u8 v; __asm__ volatile("inb %1,%0" : "=a"(v) : "Nd"(p)); return v; }
void raise_overflow(void); void fatal_trap(Frame *f, u64 cr2);
void kernel_trap(Frame *f) {
  if (f->vec == 32) {
    ticks++;
    if (ps2_on) for (int i = 0; i < 16; i++) { u8 s = inb(0x64); if (!(s & 1) || s == 0xff) break; u8 v = inb(0x60); u32 n = (in_head + 1) & 1023; if (n != in_tail) { in_ring[in_head] = (u16)((s & 0x20 ? 256 : 0) | v); in_head = n; } }
    if (x2apic) __asm__ volatile("wrmsr" : : "c"(0x80B), "a"(0), "d"(0)); else lapic[0xB0 / 4] = 0;
    return;
  }
  if (f->vec > 32) return;
  u64 cr2; __asm__ volatile("mov %%cr2,%0" : "=r"(cr2));
  if (f->cs & 3) { f->cr2 = cr2; return; } /* a program failed; the kernel decides what to do */
  if ((f->vec == 8 || f->vec == 14) && cr2 >= KSTACK && cr2 < KSTACK + 0x10000) { /* endless recursion: become a normal Mcode error */
    f->rip = (u64)raise_overflow; f->rsp = KSTACK + 0x10000 + 0x80000 + 8; f->rflags |= 0x200; return;
  }
  fatal_trap(f, cr2);
}
