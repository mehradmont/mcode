#!/bin/bash
# Runs test files on Linux in parallel: tools/test.sh [files...]
cd "$(dirname "$0")/.."; export MCODE_HOME=/home/user/build/home; tools/dev.sh >/tmp/mcode-dev.log 2>&1 || { cat /tmp/mcode-dev.log; echo 'the build failed, nothing was tested'; exit 1; }
O=$(mktemp -d); [ $# = 0 ] && set -- tests/*.mcode tests/lib/*.mcode
for t in "$@"; do while [ $(jobs -r | wc -l) -ge 4 ]; do sleep 0.1; done; (timeout 170 mcode test $t > $O/$(basename $t).out 2>&1; echo "exit $?" >> $O/$(basename $t).out) & done; wait
cat $O/*.out | grep -v "^  ok\|^exit 0"; rm -r $O
