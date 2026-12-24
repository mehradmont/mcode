#!/bin/bash
# Builds os/assets/windows.dll, the library that Windows programs find inside of Mcode OS (needs mingw-w64).
set -e
cd "$(dirname "$0")/../os/compat"; T=$(mktemp -d); CC=x86_64-w64-mingw32-gcc
for f in kernel crt trap desktop more; do $CC -c -O2 -std=gnu11 -fno-builtin -ffreestanding -fno-ident -fno-stack-protector -mno-stack-arg-probe -w $f.c -o $T/$f.o & done; wait
# every function of these files is offered, and the mathematics of the free library
{ echo "LIBRARY windows.dll"; echo EXPORTS; echo mc_start; echo mc_exception
  x86_64-w64-mingw32-nm $T/*.o | awk '$2 ~ /^[TDBR]$/ {print $3}' | grep -v "^mc_\|^__imp_\|^hidden\|^\.\|^DllMain" 
  echo "acosf acosh asinf asinh atan2 atan2f atanf atanh cbrt cbrtf ceil ceilf copysign copysignf cos cosf coshf erf erfc exp exp2 exp2f expf expm1 expm1f fabs fabsf fdim floor floorf fma fmaf fmax fmaxf fmin fminf fmod fmodf hypot hypotf ilogb ldexp ldexpf lgamma llrint llround log log10f log1p log2 log2f logb logf lrint lrintf lround lroundf modf modff nan nearbyint nearbyintf nextafterf pow powf remainder rint rintf round roundf scalbn sin sinf sinhf sqrt sqrtf tanf tanhf tgamma trunc truncf strtold wmemcpy wmemset wmemcmp wmemchr wmemmove" | tr ' ' '\n'
} | awk 'NR<5 || !s[$1]++' > $T/w.def
$CC -shared -nostdlib -s -o ../assets/windows.dll $T/*.o $T/w.def -Wl,--image-base,0x7FF000000000,--dynamicbase,--gc-sections,-e,DllMainCRTStartup,--no-insert-timestamp -lmingwex -lgcc -lmingwex 2>&1 | grep -v "^Creating" | sort | uniq | head -${L:-40}
rm -rf $T; ls -la ../assets/windows.dll | awk '{print $5}'
x86_64-w64-mingw32-objdump -p ../assets/windows.dll | grep -c "^\s*\[ *[0-9]*\] " || true
