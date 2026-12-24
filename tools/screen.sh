#!/bin/bash
# Runs a Windows program on a virtual screen: screen.sh <exe> <shot.png> [xdotool commands, one per argument]
export DISPLAY=:77
xdpyinfo >/dev/null 2>&1 || { setsid Xvfb :77 -screen 0 1100x800x24 >/dev/null 2>&1 < /dev/null & for i in 1 2 3 4 5 6 7 8 9 10; do sleep 0.4; xdpyinfo >/dev/null 2>&1 && break; done; }
# a Wine desktop that was started without a screen cannot show windows
WINEPREFIX=/home/user/build/wine wineserver -k 2>/dev/null; sleep 0.5
exe=$1; shot=$2; shift 2
w64 $exe > /tmp/mcode-screen.log 2>&1 & p=$!
sleep ${WAIT:-3}
for c in "$@"; do if [[ $c == shot* ]]; then import -window root ${c#shot }; else xdotool $c; fi; sleep ${STEP:-0.4}; done
import -window root $shot
if [ -z "$KEEP" ]; then kill $p 2>/dev/null; fi; cat /tmp/mcode-screen.log
