#!/bin/bash
# quick developer build: compiler + Linux runtime
cd "$(dirname "$0")/.." && gofmt -l . ; go build -o /home/user/build/home/mcode . || exit 1
tools/build-runtime.sh linux || exit 1
tools/build-runtime.sh os || exit 1
cp /home/user/build/rt/os/libmcos.a /home/user/build/home/runtime/
cp runtime/mcrt.h /home/user/build/rt/linux/libmcrt.a /home/user/build/home/runtime/
rm -rf /home/user/build/home/examples && cp -r /home/user/mcode/examples /home/user/build/home/examples
