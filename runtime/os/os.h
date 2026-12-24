/* The lowest layer of programs that run without an operating system (mcode build --os).
   Everything above it - drivers, files, windows, programs - is written in Mcode. */
#ifndef MC_OS_H
#define MC_OS_H
#include "../mcrt.h"
#define KBASE 0xFFFF800000000000ull /* all physical memory is visible from here on */
#define KSTACK 0xFFFFC00000000000ull /* the kernel stack, with a guard page below */
#define KSTACK_SIZE (16ull << 20)
#define PAGE 4096ull
#define P2V(p) ((void*)((u64)(p) + KBASE))
#define V2P(v) ((u64)(v) - KBASE)
#define USER_CS 0x23
#define USER_SS 0x1b
/* the saved state of a running program; cpu.s knows this layout */
typedef struct __attribute__((aligned(16))) Ctx { u64 r15, r14, r13, r12, r11, r10, r9, r8, rdi, rsi, rbp, rbx, rdx, rcx, rax, vec, err, rip, cs, rflags, rsp, ss; u8 fx[512]; u64 gs, cr3, cr2; } Ctx;
typedef struct { u64 fb; u32 w, h, stride, format; u32 serial; u32 pad; u64 rsdp, tsc_hz, ram, image, image_size; void *runtime; u64 boot_lba; } BootInfo;
extern BootInfo boot;
extern u64 kernel_cr3;
__SIZE_TYPE__ strlen(const char*); int strcmp(const char*, const char*);
/* memory */
void pm_init(u64 bitmap, u64 top); void pm_free(u64 p, u64 pages); u64 pm_alloc(u64 pages); extern u64 pm_total, pm_used, pm_top;
bool vm_map(u64 cr3, u64 v, u64 p, u64 flags); u64 vm_walk(u64 cr3, u64 v, u64 *flags);
void io_map(u64 p, u64 n); void screen_map(void);
/* cpu.s */
void cpu_enter(Ctx *c); void cpu_start(u64 cr3, u64 stack, void (*f)(void)); extern u64 isr_table[]; void sys_entry(void);
/* machine */
void cpu_init(void); extern volatile u64 ticks; void kernel_main(void);
MC_NORET void panic(const char *title, const char *text);
void serial(const char *p, i64 n); void klog(const char *p, i64 n);
static inline void outb(u16 p, u8 v) { __asm__ volatile("outb %0,%1" : : "a"(v), "Nd"(p)); }
static inline u8 inb(u16 p) { u8 v; __asm__ volatile("inb %1,%0" : "=a"(v) : "Nd"(p)); return v; }
static inline u64 rdtsc(void) { u32 a, d; __asm__ volatile("rdtsc" : "=a"(a), "=d"(d)); return (u64)d << 32 | a; }
static inline void wrmsr(u32 m, u64 v) { __asm__ volatile("wrmsr" : : "c"(m), "a"((u32)v), "d"((u32)(v >> 32))); }
static inline u64 rdmsr(u32 m) { u32 a, d; __asm__ volatile("rdmsr" : "=a"(a), "=d"(d) : "c"(m)); return (u64)d << 32 | a; }
static inline void cpuid(u32 l, u32 s, u32 *r) { __asm__ volatile("cpuid" : "=a"(r[0]), "=b"(r[1]), "=c"(r[2]), "=d"(r[3]) : "a"(l), "c"(s)); }
static inline u64 get_cr3(void) { u64 v; __asm__ volatile("mov %%cr3,%0" : "=r"(v)); return v; }
static inline void set_cr3(u64 v) { __asm__ volatile("mov %0,%%cr3" : : "r"(v) : "memory"); }
#endif
