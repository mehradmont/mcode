# Mcode OS

A small operating system for 64-bit PCs, written in the language Mcode: its own desktop, files, network, browser and apps. It starts by itself (UEFI), needs about 60 MB of memory, and runs simple 64-bit programs for Windows.

## Try it

**In VirtualBox (recommended).** Install [VirtualBox](https://www.virtualbox.org), put `McodeOS.vdi` and `McodeOS-VirtualBox.cmd` into one folder and double click `McodeOS-VirtualBox.cmd`. It makes the virtual computer and starts it.

By hand: New > Type "Other", Version "Other/Unknown (64-bit)", 1024 MB, use the existing disk `McodeOS.vdi`. Then in Settings:

| Where | What |
|---|---|
| System > Motherboard | **Enable EFI** on (without it the disk does not start), Pointing Device "PS/2 Mouse" |
| Display | Video Memory 64 MB |
| Storage | The disk on a SATA controller (AHCI) |
| Network > Advanced | Adapter Type "Intel PRO/1000 MT Desktop" |

**In QEMU:**

```bash
qemu-system-x86_64 -M q35 -m 1024 -bios OVMF.fd -drive file=McodeOS.img,format=raw -nic user,model=e1000
```

**On a real computer (at your own risk, not tested yet).** Write `McodeOS.img` to an empty USB stick with [Rufus](https://rufus.ie) (mode "DD image") or balenaEtcher; **this erases the stick**. Turn Secure Boot off and start from the stick. Wi-Fi, sound and touchpads that are not PS/2 do not work. Other disks can only be read; the system writes nowhere except on its own disk.

## Build it on Windows

After Mcode is installed, its source is in the folder `os` of Mcode. Copy that folder, change what you like, and:

```bash
mcode build main.mcode --os --disk disk -o McodeOS.vdi
```

`.vdi` is for VirtualBox, `.img` for USB sticks and QEMU, `.efi` only the kernel. Everything in the folder `disk` is put on the disk. `--size 1024` makes a disk of 1024 MB.

## What it can do

- **Desktop:** windows with snapping, start menu with search, dark and light look, six wallpapers, screens up to 2560x1440
- **Apps:** Files, Browser, Terminal (35 commands, pipes), Text Editor with colors for Mcode, Paint, Calculator, System Monitor, Settings, picture viewer, three games
- **Browser:** HTTPS (TLS 1.3 with checked certificates), text, links, tables, pictures, forms, tabs, bookmarks, downloads, Persian and Arabic text. **No JavaScript**, so YouTube, Gmail and similar sites do not work; Wikipedia and other text pages do. Sites that only know TLS 1.2 do not open.
- **Disks and files:** SATA, NVMe, IDE and USB disks; FAT32 with long names; files survive a restart
- **Devices:** USB and PS/2 keyboards and mice, USB hubs, network cards of the family Intel PRO/1000
- **Programs for Windows:** 64-bit `.exe` files for the console, windows with the usual controls, and games that draw with GDI. Each runs in its own protected memory; when one fails, the system goes on.

Tested programs for Windows: everything in `tests/os/programs` (C, C++ with threads and exceptions, Go), programs made with Mcode, and the official `sqlite3.exe`. **Not possible:** 32-bit programs, .NET, DirectX and OpenGL, drivers, installers, sound, sockets, and large programs such as Office or Chrome. A program that needs a missing Windows function says which one.

## How it is made

| Folder | What | Language |
|---|---|---|
| `main.mcode`, `drivers`, `system`, `net`, `ui`, `apps`, `programs` | Drivers, files, TCP/IP, TLS, browser, windows, apps, the kernel side of Windows programs | Mcode |
| `../runtime/os` | Start, memory pages, interrupts, fast drawing of pixels | C, Assembly |
| `compat` | The library that Windows programs find inside of them (`assets/windows.dll`) | C |

The kernel also contains the runtime of Mcode with its garbage collector, stb_truetype and the mathematics of mingw-w64 (all C).

Tests: `mcode run tools/test-os.mcode` starts the system in four virtual computers (SATA, NVMe, IDE, USB) and checks files, network and programs; `mcode test tests/os/...` checks the file system against fsck and mtools, the cryptography against official numbers and TLS against OpenSSL.

So far it was only started in QEMU, not in VirtualBox and not on a real computer.
