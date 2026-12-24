#!/bin/bash
# Builds a Windows-hosted (x86_64) GCC C compiler + binutils, statically linked.
set -e
S=/home/user/build/src; B=/home/user/build/obj; D=/home/user/build/deps; O=/home/user/build/toolchain
H=x86_64-w64-mingw32
mkdir -p $B $D $O; cd $S
for f in gcc-13.2.0.tar.xz binutils-2.42.tar.xz gmp-6.3.0.tar.xz mpfr-4.2.1.tar.xz mpc-1.3.1.tar.gz; do tar xf $f & done; wait
COMMON="--host=$H --build=x86_64-pc-linux-gnu"
export CFLAGS="-O2 -s" CXXFLAGS="-O2 -s" LDFLAGS="-s -static -static-libgcc -static-libstdc++"
(
 mkdir -p $B/binutils && cd $B/binutils
 $S/binutils-2.42/configure $COMMON --target=$H --prefix=$O --with-sysroot=/nonexist --disable-nls --disable-gdb --disable-gprof --disable-gprofng --disable-werror --disable-shared --enable-static --disable-plugins --without-zstd --disable-multilib MAKEINFO=true
 make -j2 MAKEINFO=true LDFLAGS="-s -all-static" || make -j2 MAKEINFO=true
 echo BINUTILS_DONE
) > /home/user/build/binutils.log 2>&1 &
(
 mkdir -p $B/gmp && cd $B/gmp && $S/gmp-6.3.0/configure $COMMON --prefix=$D --disable-shared --enable-static --disable-assembly CC_FOR_BUILD=gcc && make -j4 && make install
 mkdir -p $B/mpfr && cd $B/mpfr && $S/mpfr-4.2.1/configure $COMMON --prefix=$D --with-gmp=$D --disable-shared --enable-static && make -j4 && make install
 mkdir -p $B/mpc && cd $B/mpc && $S/mpc-1.3.1/configure $COMMON --prefix=$D --with-gmp=$D --with-mpfr=$D --disable-shared --enable-static && make -j4 && make install
 echo DEPS_DONE
 mkdir -p $B/gcc && cd $B/gcc
 $S/gcc-13.2.0/configure $COMMON --target=$H --prefix=$O --with-gmp=$D --with-mpfr=$D --with-mpc=$D --enable-languages=c --disable-nls --disable-lto --disable-plugin --disable-shared --enable-static --disable-multilib --disable-libssp --disable-libgomp --disable-libquadmath --disable-libatomic --disable-werror --disable-bootstrap --disable-libsanitizer --disable-win32-registry --enable-threads=win32 --without-zstd --without-isl --with-native-system-header-dir=/include --with-sysroot=/nonexist --with-pkgversion="Mcode toolchain" MAKEINFO=true
 make -j4 all-gcc MAKEINFO=true
 echo GCC_DONE
) > /home/user/build/gcc.log 2>&1 &
wait
