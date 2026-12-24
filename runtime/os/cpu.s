# Interrupts, system calls and the switch between the kernel and programs.
.text
.macro ISR n
.if (\n == 8) || ((\n >= 10) && (\n <= 14)) || (\n == 17) || (\n == 21) || (\n == 29) || (\n == 30)
isr_\n: pushq $\n
.else
isr_\n: pushq $0
 pushq $\n
.endif
 jmp isr_common
.endm
.macro SAVE
 push %rax
 push %rcx
 push %rdx
 push %rbx
 push %rbp
 push %rsi
 push %rdi
 push %r8
 push %r9
 push %r10
 push %r11
 push %r12
 push %r13
 push %r14
 push %r15
.endm
.macro RESTORE
 pop %r15
 pop %r14
 pop %r13
 pop %r12
 pop %r11
 pop %r10
 pop %r9
 pop %r8
 pop %rdi
 pop %rsi
 pop %rbp
 pop %rbx
 pop %rdx
 pop %rcx
 pop %rax
.endm
.altmacro
.set i, 0
.rept 40
 ISR %i
.set i, i+1
.endr
# the frame: 15 registers, vector, error, rip, cs, rflags, rsp, ss
# the error code comes first on the stack for some vectors, so vector and error are swapped here
isr_common:
 SAVE
 cld
 testb $3, 144(%rsp)
 jnz from_user
 mov %rsp, %rcx
 mov %rsp, %rbx
 and $-16, %rsp
 sub $32, %rsp
 call kernel_trap
 mov %rbx, %rsp
 RESTORE
 add $16, %rsp
 iretq
# a program was interrupted: its state was pushed straight into its Ctx
from_user:
 fxsave 176(%rsp)
 mov %rsp, %rcx
 mov kernel_rsp(%rip), %rsp
 sub $32, %rsp
 call kernel_trap
 add $32, %rsp
leave_user:
 movaps 0(%rsp), %xmm6
 movaps 16(%rsp), %xmm7
 movaps 32(%rsp), %xmm8
 movaps 48(%rsp), %xmm9
 movaps 64(%rsp), %xmm10
 movaps 80(%rsp), %xmm11
 movaps 96(%rsp), %xmm12
 movaps 112(%rsp), %xmm13
 movaps 128(%rsp), %xmm14
 movaps 144(%rsp), %xmm15
 add $168, %rsp
 pop %r15
 pop %r14
 pop %r13
 pop %r12
 pop %rdi
 pop %rsi
 pop %rbp
 pop %rbx
 sti
 ret

.globl sys_entry
sys_entry:
 mov %rsp, sc_rsp(%rip)
 mov current(%rip), %rsp
 add $176, %rsp
 pushq $0x1b
 pushq sc_rsp(%rip)
 push %r11
 pushq $0x23
 push %rcx
 pushq $0
 pushq $256
 SAVE
 fxsave 176(%rsp)
 mov kernel_rsp(%rip), %rsp
 cld
 jmp leave_user

# void cpu_enter(Ctx*): runs a program until it calls the system, fails or its time is over
.globl cpu_enter
cpu_enter:
 push %rbx
 push %rbp
 push %rsi
 push %rdi
 push %r12
 push %r13
 push %r14
 push %r15
 sub $168, %rsp
 movaps %xmm6, 0(%rsp)
 movaps %xmm7, 16(%rsp)
 movaps %xmm8, 32(%rsp)
 movaps %xmm9, 48(%rsp)
 movaps %xmm10, 64(%rsp)
 movaps %xmm11, 80(%rsp)
 movaps %xmm12, 96(%rsp)
 movaps %xmm13, 112(%rsp)
 movaps %xmm14, 128(%rsp)
 movaps %xmm15, 144(%rsp)
 cli
 mov %rsp, kernel_rsp(%rip)
 mov %rcx, current(%rip)
 lea 176(%rcx), %rax
 mov %rax, tss+4(%rip)
 mov %rcx, %rbx
 mov 688(%rbx), %rax
 mov %rax, %rdx
 shr $32, %rdx
 mov $0xC0000101, %ecx
 wrmsr
 mov 696(%rbx), %rax
 mov %cr3, %rdx
 cmp %rax, %rdx
 je 1f
 mov %rax, %cr3
1: fxrstor 176(%rbx)
 mov %rbx, %rsp
 RESTORE
 add $16, %rsp
 iretq

# void cpu_start(cr3, stack, f): the first step into the kernel's own memory
.globl cpu_start
cpu_start:
 mov %rcx, %cr3
 mov %rdx, %rsp
 xor %ebp, %ebp
 sub $40, %rsp
 jmp *%r8

.globl cpu_segments
cpu_segments: # rcx = gdt pointer
 lgdt (%rcx)
 mov $0x10, %eax
 mov %eax, %ds
 mov %eax, %es
 mov %eax, %ss
 xor %eax, %eax
 mov %eax, %fs
 mov %eax, %gs
 pop %rax
 pushq $8
 push %rax
 lretq

.section .rdata,"dr"
.globl isr_table
.balign 8
.macro PTR n
 .quad isr_\n
.endm
isr_table:
.set i, 0
.rept 40
 PTR %i
.set i, i+1
.endr
.data
.balign 16
.globl tss
tss: .fill 104, 1, 0
 .quad 0
.balign 8
current: .quad 0
kernel_rsp: .quad 0
sc_rsp: .quad 0
