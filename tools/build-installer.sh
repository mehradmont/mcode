#!/bin/bash
# Builds everything for Windows and packs the installer: dist/Mcode-Setup.exe
set -e
cd "$(dirname "$0")/.."; W=/home/user/build/winhome; mkdir -p dist
tools/build-studio.sh > /dev/null; tools/build-runtime.sh win > /dev/null; tools/winhome.sh > /dev/null
(cd editors/vscode && /home/user/build/vscode/node_modules/.bin/vsce package --allow-missing-repository --skip-license -o ../../dist/mcode-vscode.vsix > /dev/null 2>&1)
rm -rf $W/docs $W/licenses $W/vscode; mkdir $W/docs $W/vscode; cp docs/guide.*.md $W/docs/; cp -r licenses $W/licenses; cp LICENSE $W/LICENSE.txt; cp installer/file.ico $W/; cp dist/mcode-vscode.vsix $W/vscode/mcode.vsix
(cd installer && makensis -V2 -DHOME_DIR=$W -DOUT=$PWD/../dist/Mcode-Setup.exe mcode.nsi)
ls -la dist
