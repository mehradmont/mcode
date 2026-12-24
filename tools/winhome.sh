#!/bin/bash
# Assembles a Windows installation folder: compiler, runtime, toolchain.
set -e
cd "$(dirname "$0")/.."
W=/home/user/build/winhome; mkdir -p $W/bin $W/runtime $W/toolchain
res() { sed "s/@DESC@/$1/; s/@FILE@/$2/" installer/version.rc.in > installer/version.rc; (cd installer && x86_64-w64-mingw32-windres version.rc -O coff -o "$3"); rm installer/version.rc; }
res "Mcode compiler" mcode.exe ../rsrc_windows_amd64.syso
res "Mcode Studio" "Mcode Studio.exe" /home/user/build/launcher.o
x86_64-w64-mingw32-gcc -Os -s -municode -mwindows installer/launcher.c /home/user/build/launcher.o -o "$W/Mcode Studio.exe"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o $W/bin/mcode.exe .
cp -u /home/user/build/rt/win/libmcrt.a /home/user/build/rt/os/libmcos.a runtime/mcrt.h $W/runtime/
for l in winhttp crypt32 bcrypt msimg32 comdlg32 comctl32 winmm ole32 uuid iphlpapi secur32 oleaut32 shlwapi version psapi setupapi opengl32 dwmapi uxtheme gdiplus windowscodecs; do cp -u /usr/x86_64-w64-mingw32/lib/lib$l.a /home/user/build/tc/lib/ 2>/dev/null || echo "no $l"; done
rsync -a --delete /home/user/build/tc/ $W/toolchain/ 2>/dev/null || cp -ru /home/user/build/tc/. $W/toolchain/
rm -rf $W/examples; cp -r examples $W/examples
rm -rf $W/os; cp -r os $W/os; rm -rf $W/os/compat # the complete source of Mcode OS
du -sh $W | cat
