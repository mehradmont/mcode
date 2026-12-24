@echo off
rem Makes a virtual computer for Mcode OS in VirtualBox and starts it.
setlocal
cd /d "%~dp0"
set "VB=%VBOX_MSI_INSTALL_PATH%VBoxManage.exe"
if not exist "%VB%" set "VB=%ProgramFiles%\Oracle\VirtualBox\VBoxManage.exe"
if not exist "%VB%" (
  echo VirtualBox is not installed. Get it from https://www.virtualbox.org and start this file again.
  pause
  exit /b 1
)
if not exist "McodeOS.vdi" (
  echo McodeOS.vdi must be in the same folder as this file. Unpack the zip file first.
  pause
  exit /b 1
)
"%VB%" showvminfo "Mcode OS" >nul 2>nul
if not errorlevel 1 goto start
"%VB%" createvm --name "Mcode OS" --ostype Other_64 --register
if errorlevel 1 goto failed
"%VB%" modifyvm "Mcode OS" --firmware efi64 --memory 1024 --vram 64 --cpus 1 --ioapic on --mouse ps2 --keyboard ps2 --rtcuseutc on --nic1 nat --nictype1 82540EM --graphicscontroller vboxvga
if errorlevel 1 goto failed
rem there is no sound; the name of this option depends on the version
"%VB%" modifyvm "Mcode OS" --audio-driver none >nul 2>nul
"%VB%" storagectl "Mcode OS" --name SATA --add sata --controller IntelAhci --portcount 1
if errorlevel 1 goto failed
"%VB%" storageattach "Mcode OS" --storagectl SATA --port 0 --device 0 --type hdd --medium "%~dp0McodeOS.vdi"
if errorlevel 1 goto failed
:start
"%VB%" startvm "Mcode OS"
if errorlevel 1 goto failed
exit /b 0
:failed
echo.
echo VirtualBox reported a problem, see above.
pause
exit /b 1
