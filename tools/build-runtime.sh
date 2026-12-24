#!/bin/bash
# Builds libmcrt.a (and the garbage collector) for Linux and Windows.
set -e
cd "$(dirname "$0")/.."
SRC=/home/user/build/src; OUT=/home/user/build/rt
mkdir -p $OUT/linux $OUT/win
if [ ! -d $SRC/bdwgc-8.2.8 ]; then (cd $SRC && tar xf bdwgc.tar.gz && tar xf libatomic_ops.tar.gz && unzip -qo sqlite-amalgamation-3470200.zip); fi
GCD="-I$SRC/bdwgc-8.2.8/include -I$SRC/libatomic_ops-7.8.2/src"
GCF="-DGC_THREADS -DTHREAD_LOCAL_ALLOC -DALL_INTERIOR_POINTERS -DNO_EXECUTE_PERMISSION -DGC_BUILTIN_ATOMIC -DNO_DEBUGGING -DGC_NOT_DLL -DDONT_USE_ATEXIT"
CF="-O2 -ffunction-sections -fdata-sections -fno-ident -fwrapv -fno-strict-aliasing -std=gnu11 -Werror=implicit-function-declaration -Werror=int-conversion -Werror=incompatible-pointer-types -Werror=return-type -Iruntime $GCD -DGC_THREADS -DGC_NOT_DLL -DGC_NO_THREAD_REDIRECTS"
build() { # name cc ar extra
  local d=$OUT/$1 cc=$2 ar=$3 x=$4
  if [ ! -f $d/gc.o ]; then $cc -O2 -fno-ident -fno-strict-aliasing -ffunction-sections -fdata-sections -w $GCD $GCF $x -c $SRC/bdwgc-8.2.8/extra/gc.c -o $d/gc.o & fi
  if [ ! -f $d/sqlite3.o ]; then $cc -O2 -fno-ident -w $x -DSQLITE_THREADSAFE=1 -DSQLITE_OMIT_LOAD_EXTENSION -DSQLITE_DQS=0 -DSQLITE_ENABLE_FTS5 -DSQLITE_ENABLE_MATH_FUNCTIONS -DSQLITE_DEFAULT_WAL_SYNCHRONOUS=1 -c $SRC/sqlite-amalgamation-3470200/sqlite3.c -o $d/sqlite3.o & fi
  for f in runtime/*.c; do o=$d/$(basename $f .c).o; if [ $f -nt $o ] || [ runtime/mcrt.h -nt $o ]; then rm -f $o; $cc $CF $x -I$SRC/sqlite-amalgamation-3470200 -c $f -o $o || exit 1; fi & done
  wait
  for f in runtime/*.c; do [ -f $d/$(basename $f .c).o ] || { echo "missing $f"; exit 1; }; done
  rm -f $d/libmcrt.a; $ar rcs $d/libmcrt.a $d/*.o
}
case "${1:-all}" in
  linux) build linux gcc ar "-pthread" ;;
  win) build win x86_64-w64-mingw32-gcc x86_64-w64-mingw32-ar "-DWINVER=0x0A00 -D_WIN32_WINNT=0x0A00 -DUNICODE -D_UNICODE -fno-data-sections" ;;
  all) build linux gcc ar "-pthread"; build win x86_64-w64-mingw32-gcc x86_64-w64-mingw32-ar "-DWINVER=0x0A00 -D_WIN32_WINNT=0x0A00 -DUNICODE -D_UNICODE -fno-data-sections" ;;
esac
