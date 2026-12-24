Mcode itself is under the MIT License (see LICENSE.txt in the main folder).
Programs that you build with Mcode belong to you; you may sell them and keep
their source private.

Mcode comes with these programs and libraries of other people:

In your programs
  Boehm-Demers-Weiser GC 8.2.8   own permissive licence   bdwgc.txt
  libatomic_ops 7.8.2            MIT                      https://github.com/ivmai/libatomic_ops
  SQLite 3.47.2                  public domain            https://sqlite.org (only with the library 'database')
  stb_image, stb_image_write,
  stb_truetype                   public domain / MIT      https://github.com/nothings/stb
  mingw-w64 runtime 11.0.1       permissive               mingw-w64.txt
  GCC runtime (libgcc) 13.2.0    GPL 3 with the runtime exception, which allows
                                 programs under any licence
                                                          GCC-runtime-exception.txt

Tools in the folder 'toolchain' (separate programs that Mcode starts)
  GCC 13.2.0                     GPL 3                    GPL-3.0.txt
  GNU binutils 2.42              GPL 3                    GPL-3.0.txt
  GMP 6.3.0, MPFR 4.2.1, MPC 1.3.1 (inside GCC)
                                 LGPL 3                   LGPL-3.0.txt
  They were built without changes from the official sources:
    https://ftp.gnu.org/gnu/gcc/gcc-13.2.0/gcc-13.2.0.tar.xz
    https://ftp.gnu.org/gnu/binutils/binutils-2.42.tar.xz
    https://ftp.gnu.org/gnu/gmp/gmp-6.3.0.tar.xz
    https://ftp.gnu.org/gnu/mpfr/mpfr-4.2.1.tar.xz
    https://ftp.gnu.org/gnu/mpc/mpc-1.3.1.tar.gz
  The script that builds them is toolchain-build.sh in this folder.

In the compiler and in Mcode Studio
  Go 1.27                        BSD                      Go.txt
  CodeMirror 6 and Lezer         MIT                      CodeMirror.txt
  Vazirmatn, JetBrains Mono      SIL Open Font License    font-*.txt

In Mcode OS (folder os, and every disk that is built from it)
  Inter, JetBrains Mono, Vazirmatn
                                 SIL Open Font License    font-*.txt (smaller: rare letters were left out)
  Lucide icons                   ISC                      icons-Lucide.txt
  Certificate authorities        MPL 2.0                  the list of Mozilla, https://wiki.mozilla.org/CA
  Boehm-Demers-Weiser GC, stb_truetype, mingw-w64 and GCC runtimes: as above
