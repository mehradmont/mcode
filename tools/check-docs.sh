#!/bin/bash
# Compiles every sample of the guides and runs those that end by themselves.
cd "$(dirname "$0")/.."; export MCODE_HOME=/home/user/build/home; D=$(mktemp -d); R=$PWD
python3 - $D docs/guide.en.md docs/guide.fa.md README.md docs/*.md <<'P'
import re,sys,os
for f in dict.fromkeys(sys.argv[2:]):
    if os.path.exists(f):
        for i,m in enumerate(re.findall(r'```mcode\n(.*?)```',open(f).read(),re.S)): open(f"{sys.argv[1]}/{os.path.basename(f)[:-3].replace('.','_')}_{i:02}.mcode",'w').write(m)
P
cd $D; n=0
for f in *.mcode; do while [ $(jobs -r | wc -l) -ge 4 ]; do sleep 0.05; done; (mcode check $f > $f.log 2>&1 && ! grep -q warning $f.log || { echo "== $f"; cat $f.log; }; if ! grep -q "use gui\|use game\|app.run\|desktop.run\|in \"" $f; then timeout 10 mcode run $f > $f.out 2>&1 </dev/null || { echo "== $f fails"; cat $f.out; }; fi) & done; wait
ls *.mcode | wc -l; [ -n "$SHOW" ] && cat guide_en*.out; rm -rf $D
