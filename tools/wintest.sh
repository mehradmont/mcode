#!/bin/bash
# Runs test files under Wine in parallel: tools/wintest.sh [files...]
cd "$(dirname "$0")/.."; tools/build-runtime.sh win 2>&1 | grep -E "error|missing"; tools/winhome.sh >/dev/null || { echo 'the Windows build failed, nothing was tested'; exit 1; }
O=$(mktemp -d); [ $# = 0 ] && set -- tests/*.mcode tests/lib/*.mcode
for t in "$@"; do while [ $(jobs -r | wc -l) -ge 4 ]; do sleep 0.2; done; (timeout 170 w64 /home/user/build/winhome/bin/mcode.exe test $t > $O/$(basename $t).out 2>&1; echo "exit $?" >> $O/$(basename $t).out) & done; wait
cat $O/*.out | grep -v "^  ok\|^exit 0"; rm -r $O
