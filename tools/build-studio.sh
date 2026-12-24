#!/bin/bash
# Bundles the Studio interface (needs /home/user/build/web with the npm packages).
set -e
cd "$(dirname "$0")/.."; W=/home/user/build/web; F=$W/node_modules/@fontsource-variable
rsync -a --delete studio/src/ $W/src/ 2>/dev/null || { rm -rf $W/src; cp -r studio/src $W/src; }
cp $F/vazirmatn/files/vazirmatn-arabic-wght-normal.woff2 studio/web/vazir-ar.woff2; cp $F/vazirmatn/files/vazirmatn-latin-wght-normal.woff2 studio/web/vazir-la.woff2; cp $F/jetbrains-mono/files/jetbrains-mono-latin-wght-normal.woff2 studio/web/mono.woff2
(cd $W && npx esbuild src/app.js --bundle --minify --format=iife --target=chrome110 --outfile=/home/user/mcode/studio/web/app.js --log-level=warning && npx esbuild src/app.css --minify --loader:.css=css --external:*.woff2 --bundle --outfile=/home/user/mcode/studio/web/app.css --log-level=warning)
ls -la studio/web | awk '{print $5,$9}'
