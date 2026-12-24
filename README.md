# Mcode

A programming language that reads almost like English and compiles to small, fast Windows programs (`.exe`, 64-bit). It comes with 65 libraries and its own editor, Mcode Studio (English and Persian).

```mcode
use json
use files

type Song
    title: text
    year: int
    func is_old() -> bool = my.year < 2000

let songs = [Song("Morning", 1999), Song("Lights", 2015)]
for s in songs
    say "{s.title}: {if s.is_old() then "a classic" else "new"}"

files.write("songs.json", json.pretty(songs))
```

## Install

**[Download Mcode-Setup.exe](https://github.com/mehradmont/mcode/raw/main/download/Mcode-Setup.exe)** (16 MB, Windows 10 or newer, 64-bit). It needs no administrator rights and nothing else has to be installed.

The installer is not signed yet, so Windows may show a blue SmartScreen notice: choose "More info", then "Run anyway".

For VS Code the installer adds the extension by itself. It is also available alone: [mcode-vscode.vsix](https://github.com/mehradmont/mcode/raw/main/download/mcode-vscode.vsix).

<div dir="rtl">

**فارسی:** زبان Mcode ساده و خواناست و برنامه‌های کوچک و سریع ویندوز می‌سازد. [دانلود فایل نصب](https://github.com/mehradmont/mcode/raw/main/download/Mcode-Setup.exe) و بعد از نصب، Mcode Studio را از منوی استارت باز کن. [آموزش فارسی](docs/guide.fa.md)

</div>

## Commands

| Command | Does |
|---|---|
| `mcode studio` | Opens the editor |
| `mcode run app.mcode` | Compiles and runs |
| `mcode build app.mcode` | Makes a standalone `.exe` (`-o name.exe`, `--icon icon.ico`, `--windowed`) |
| `mcode test app.mcode` | Runs the `test` blocks |
| `mcode check app.mcode` | Only looks for mistakes (`--json` for tools) |
| `mcode new gui my_app` | New project: console, gui, game, web, api, desktop |
| `mcode libs`, `mcode libs json` | Lists the libraries, or explains one |
| `mcode build main.mcode --os -o disk.vdi` | Makes a system that starts without Windows |

The tutorial is in Mcode Studio under "Learn", and in `docs/guide.en.md` and `docs/guide.fa.md`.

## Libraries

| Area | Libraries |
|---|---|
| Basics | math, random, time, jalali, uuid, system, process, path, files, parallel, collections, events, schedule, cache, log, config, cli, console |
| Text and data | regex, json, csv, xml, encoding, markdown, template, validate, diff, persian, units, fake |
| Internet and web | http, web, html, live, url, socket, websocket, jwt |
| Security | crypto, password |
| Data and science | database (SQLite), table, stats, matrix, ml, chart, graph, geometry, bigint, decimal |
| Windows programs | gui, game, sound, desktop, clipboard, registry |
| Media and files | image, color, qr, pdf, zip, compress, binary |
| Without an operating system | hardware, canvas |

## Mcode OS

![Mcode OS](os/screenshot.png)

A small operating system for 64-bit PCs, written in Mcode: desktop, files, network, a browser and apps, and it runs simple 64-bit programs for Windows. Download [McodeOS.zip](https://github.com/mehradmont/mcode/raw/main/download/McodeOS.zip) and follow [os/README.md](os/README.md).

## How it works

`lang/` (Go) reads the source, works out all types and turns the program into C. The bundled GCC makes machine code from it, and the runtime in `runtime/` (C, with a garbage collector) is linked in. The libraries in `lib/` are written in Mcode. `studio/` is the editor, `editors/vscode/` the extension for VS Code, `installer/` the setup program.

## Build from source

Needs Linux with Go, mingw-w64, Node (packages in `studio/package.json`) and NSIS. The scripts in `tools/` expect the sources of the C libraries in `/home/user/build/src` (the addresses are in `licenses/README.txt`).

```bash
tools/build-installer.sh
```

Tests: `tools/test.sh` (Linux), `tools/wintest.sh` (Windows programs under Wine), `tools/check-docs.sh` (every sample of the guides).

The finished files are in `download/`, with their checksums in `SHA256SUMS.txt`.

So far the Windows version was tested under Wine, not on a real Windows computer. Please report problems under Issues.

## Licence

MIT, see `LICENSE`. The parts made by others are listed in `licenses/README.txt`.
