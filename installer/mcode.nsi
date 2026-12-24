; The Mcode installer: for one account, without administrator rights.
Target amd64-unicode
!include MUI2.nsh
!include x64.nsh
!include WinVer.nsh
!include FileFunc.nsh
!include LogicLib.nsh
!include nsDialogs.nsh

!define VERSION "1.0.0"
!define KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Mcode"
!define STUDIO "Mcode Studio.exe"

Name "Mcode"
OutFile "${OUT}"
InstallDir "$LOCALAPPDATA\Programs\Mcode"
InstallDirRegKey HKCU "Software\Mcode" "Folder"
RequestExecutionLevel user
SetCompressor /SOLID lzma
SetCompressorDictSize 64
ManifestDPIAware true
ManifestSupportedOS all
BrandingText "Mcode ${VERSION}"
VIProductVersion "${VERSION}.0"
VIAddVersionKey /LANG=1033 ProductName "Mcode"
VIAddVersionKey /LANG=1033 FileDescription "Mcode Setup"
VIAddVersionKey /LANG=1033 FileVersion "${VERSION}"
VIAddVersionKey /LANG=1033 ProductVersion "${VERSION}"
VIAddVersionKey /LANG=1033 LegalCopyright "MIT License"

!define MUI_ICON "mcode.ico"
!define MUI_UNICON "mcode.ico"
!define MUI_WELCOMEFINISHPAGE_BITMAP "side.bmp"
!define MUI_UNWELCOMEFINISHPAGE_BITMAP "side.bmp"
!define MUI_WELCOMEFINISHPAGE_BITMAP_NOSTRETCH
!define MUI_ABORTWARNING
!define MUI_WELCOMEPAGE_TITLE "$(WelcomeTitle)"
!define MUI_WELCOMEPAGE_TEXT "$(WelcomeText)"
!define MUI_FINISHPAGE_TITLE "$(DoneTitle)"
!define MUI_FINISHPAGE_TEXT "$(DoneText)"
!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_TEXT "$(StartStudio)"
!define MUI_FINISHPAGE_RUN_FUNCTION StartStudio
!define MUI_FINISHPAGE_NOREBOOTSUPPORT
!define MUI_LANGDLL_REGISTRY_ROOT HKCU
!define MUI_LANGDLL_REGISTRY_KEY "Software\Mcode"
!define MUI_LANGDLL_REGISTRY_VALUENAME "Language"
!define MUI_LANGDLL_ALLLANGUAGES
!define MUI_COMPONENTSPAGE_SMALLDESC

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "Farsi"
!insertmacro MUI_RESERVEFILE_LANGDLL

LangString WelcomeTitle ${LANG_ENGLISH} "Welcome to Mcode"
LangString WelcomeTitle ${LANG_FARSI} "‫به Mcode خوش آمدی‬"
LangString WelcomeText ${LANG_ENGLISH} "This installs the Mcode compiler, its 62 libraries and Mcode Studio, the editor made for it.$\r$\n$\r$\nNo administrator rights are needed, and nothing else has to be installed.$\r$\n$\r$\nClick Next to continue."
LangString WelcomeText ${LANG_FARSI} "‫این برنامه کامپایلر Mcode، ۶۲ کتابخانه‌ی آن‬$\r$\n‫و ادیتور مخصوصش Mcode Studio را نصب می‌کند.‬$\r$\n$\r$\n‫نه دسترسی مدیر لازم است و نه برنامه‌ی دیگری.‬$\r$\n$\r$\n‫برای ادامه «بعد» را بزن.‬"
LangString DoneTitle ${LANG_ENGLISH} "Mcode is ready"
LangString DoneTitle ${LANG_FARSI} "‫Mcode آماده است‬"
LangString DoneText ${LANG_ENGLISH} "Mcode Studio is in the Start menu.$\r$\n$\r$\nIn a new terminal you can also type: mcode help"
LangString DoneText ${LANG_FARSI} "‫برنامه‌ی Mcode Studio در منوی استارت است.‬$\r$\n$\r$\n‫در یک ترمینال جدید هم می‌توانی بنویسی:‬$\r$\n‫mcode help‬"
LangString StartStudio ${LANG_ENGLISH} "Start Mcode Studio"
LangString StartStudio ${LANG_FARSI} "‫اجرای Mcode Studio‬"
LangString Need64 ${LANG_ENGLISH} "Mcode needs 64-bit Windows 10 or newer."
LangString Need64 ${LANG_FARSI} "‫برای Mcode ویندوز ۱۰ یا جدیدتر و ۶۴ بیتی لازم است.‬"
LangString InUse ${LANG_ENGLISH} "Mcode is open. Please close Mcode Studio and programs that use Mcode, then click Retry."
LangString InUse ${LANG_FARSI} "‫Mcode باز است. لطفاً Mcode Studio و برنامه‌های وابسته را ببند و دوباره امتحان کن.‬"
LangString PathFailed ${LANG_ENGLISH} "The command 'mcode' could not be added to PATH. Everything else works."
LangString PathFailed ${LANG_FARSI} "‫دستور mcode به PATH اضافه نشد، ولی بقیه‌ی چیزها کار می‌کند.‬"
LangString SecMain ${LANG_ENGLISH} "Mcode (compiler, libraries, Studio)"
LangString SecMain ${LANG_FARSI} "‫Mcode (کامپایلر، کتابخانه‌ها، Studio)‬"
LangString SecPath ${LANG_ENGLISH} "Command 'mcode' in every terminal"
LangString SecPath ${LANG_FARSI} "‫دستور mcode در همه‌ی ترمینال‌ها‬"
LangString SecFiles ${LANG_ENGLISH} "Open .mcode files with Studio"
LangString SecFiles ${LANG_FARSI} "‫باز شدن فایل‌های ‎.mcode با Studio‬"
LangString SecDesk ${LANG_ENGLISH} "Icon on the desktop"
LangString SecDesk ${LANG_FARSI} "‫آیکون روی دسکتاپ‬"
LangString SecCode ${LANG_ENGLISH} "Extension for VS Code"
LangString SecCode ${LANG_FARSI} "‫افزونه برای VS Code‬"
LangString DescMain ${LANG_ENGLISH} "Everything that is needed to write programs and build .exe files."
LangString DescMain ${LANG_FARSI} "‫هر چیزی که برای نوشتن برنامه و ساختن فایل exe لازم است.‬"
LangString DescPath ${LANG_ENGLISH} "Adds the folder of mcode.exe to the PATH of your account."
LangString DescPath ${LANG_FARSI} "‫پوشه‌ی mcode.exe را به PATH حساب کاربری‌ات اضافه می‌کند.‬"
LangString DescFiles ${LANG_ENGLISH} "A double click on a program opens it in the editor."
LangString DescFiles ${LANG_FARSI} "‫با دو بار کلیک روی فایل، در ادیتور باز می‌شود.‬"
LangString DescDesk ${LANG_ENGLISH} "Starts Mcode Studio from the desktop."
LangString DescDesk ${LANG_FARSI} "‫اجرای Mcode Studio از روی دسکتاپ.‬"
LangString DescCode ${LANG_ENGLISH} "Colours, errors, completion and F5 in Visual Studio Code, if it is on this computer."
LangString DescCode ${LANG_FARSI} "‫رنگ‌ها، خطاها، تکمیل کد و F5 در VS Code، اگر روی این سیستم نصب باشد.‬"
LangString Run ${LANG_ENGLISH} "Run with Mcode"
LangString Run ${LANG_FARSI} "‫اجرا با Mcode‬"

Var Code

!macro CLOSED un
Function ${un}CheckClosed
  again:
  ${IfNot} ${FileExists} "$INSTDIR\bin\mcode.exe"
    Return
  ${EndIf}
  ClearErrors
  FileOpen $0 "$INSTDIR\bin\mcode.exe" a
  ${If} ${Errors}
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(InUse)" /SD IDCANCEL IDRETRY again
    SetErrorLevel 3
    Quit
  ${EndIf}
  FileClose $0
FunctionEnd
!macroend
!insertmacro CLOSED ""
!insertmacro CLOSED "un."

; only the folders that this installer makes, never the whole target folder
!macro REMOVE
  RMDir /r "$INSTDIR\bin"
  RMDir /r "$INSTDIR\runtime"
  RMDir /r "$INSTDIR\toolchain"
  RMDir /r "$INSTDIR\examples"
  RMDir /r "$INSTDIR\tmp"
  RMDir /r "$INSTDIR\docs"
  RMDir /r "$INSTDIR\licenses"
  RMDir /r "$INSTDIR\vscode"
  Delete "$INSTDIR\${STUDIO}"
  Delete "$INSTDIR\file.ico"
  Delete "$INSTDIR\LICENSE.txt"
!macroend

Section "$(SecMain)" MAIN
  SectionIn RO
  Call CheckClosed
  !insertmacro REMOVE
  SetOutPath "$INSTDIR"
  File /r "${HOME_DIR}/*"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateDirectory "$SMPROGRAMS"
  CreateShortcut "$SMPROGRAMS\Mcode Studio.lnk" "$INSTDIR\${STUDIO}"
  WriteRegStr HKCU "Software\Mcode" "Folder" "$INSTDIR"
  WriteRegStr HKCU "${KEY}" "DisplayName" "Mcode ${VERSION}"
  WriteRegStr HKCU "${KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${KEY}" "DisplayIcon" "$INSTDIR\${STUDIO}"
  WriteRegStr HKCU "${KEY}" "Publisher" "Mcode"
  WriteRegStr HKCU "${KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${KEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "${KEY}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegDWORD HKCU "${KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${KEY}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  IntFmt $0 "0x%08X" $0
  WriteRegDWORD HKCU "${KEY}" "EstimatedSize" "$0"
SectionEnd

Section "$(SecPath)" PATHSEC
  nsExec::Exec '"$INSTDIR\bin\mcode.exe" __path add "$INSTDIR\bin"'
  Pop $0
  ${If} $0 != 0
    DetailPrint "$(PathFailed)"
    MessageBox MB_OK|MB_ICONINFORMATION "$(PathFailed)" /SD IDOK
  ${EndIf}
SectionEnd

Section "$(SecFiles)" FILESSEC
  WriteRegStr HKCU "Software\Classes\.mcode" "" "Mcode.File"
  WriteRegStr HKCU "Software\Classes\.mcode" "PerceivedType" "text"
  WriteRegStr HKCU "Software\Classes\.mcode" "Content Type" "text/plain"
  WriteRegStr HKCU "Software\Classes\Mcode.File" "" "Mcode program"
  WriteRegStr HKCU "Software\Classes\Mcode.File\DefaultIcon" "" "$INSTDIR\file.ico"
  WriteRegStr HKCU "Software\Classes\Mcode.File\shell\open\command" "" '"$INSTDIR\${STUDIO}" "%1"'
  WriteRegStr HKCU "Software\Classes\Mcode.File\shell\run" "" "$(Run)"
  WriteRegStr HKCU "Software\Classes\Mcode.File\shell\run\command" "" '"$INSTDIR\bin\mcode.exe" run --pause "%1"'
  ${RefreshShellIcons}
SectionEnd

Section "$(SecDesk)" DESKSEC
  CreateShortcut "$DESKTOP\Mcode Studio.lnk" "$INSTDIR\${STUDIO}"
SectionEnd

Section /o "$(SecCode)" CODESEC
  ${If} $Code != ""
    DetailPrint "VS Code..."
    nsExec::Exec '"$SYSDIR\cmd.exe" /S /C ""$Code" --install-extension "$INSTDIR\vscode\mcode.vsix" --force"'
    Pop $0
  ${EndIf}
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${MAIN} "$(DescMain)"
  !insertmacro MUI_DESCRIPTION_TEXT ${PATHSEC} "$(DescPath)"
  !insertmacro MUI_DESCRIPTION_TEXT ${FILESSEC} "$(DescFiles)"
  !insertmacro MUI_DESCRIPTION_TEXT ${DESKSEC} "$(DescDesk)"
  !insertmacro MUI_DESCRIPTION_TEXT ${CODESEC} "$(DescCode)"
!insertmacro MUI_FUNCTION_DESCRIPTION_END

Function .onInit
  !insertmacro MUI_LANGDLL_DISPLAY
  ${IfNot} ${RunningX64}
  ${OrIfNot} ${AtLeastWin10}
    MessageBox MB_OK|MB_ICONSTOP "$(Need64)" /SD IDOK
    SetErrorLevel 2
    Quit
  ${EndIf}
  StrCpy $Code ""
  ${If} ${FileExists} "$LOCALAPPDATA\Programs\Microsoft VS Code\bin\code.cmd"
    StrCpy $Code "$LOCALAPPDATA\Programs\Microsoft VS Code\bin\code.cmd"
  ${ElseIf} ${FileExists} "$PROGRAMFILES64\Microsoft VS Code\bin\code.cmd"
    StrCpy $Code "$PROGRAMFILES64\Microsoft VS Code\bin\code.cmd"
  ${EndIf}
  ${If} $Code != ""
    SectionSetFlags ${CODESEC} ${SF_SELECTED}
  ${Else}
    SectionSetFlags ${CODESEC} ${SF_RO}
  ${EndIf}
FunctionEnd

Function StartStudio
  Exec '"$INSTDIR\${STUDIO}"'
FunctionEnd

Function un.onInit
  !insertmacro MUI_UNGETLANGUAGE
FunctionEnd

Section "Uninstall"
  Call un.CheckClosed
  nsExec::Exec '"$INSTDIR\bin\mcode.exe" __path remove "$INSTDIR\bin"'
  Pop $0
  !insertmacro REMOVE
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\Mcode Studio.lnk"
  Delete "$DESKTOP\Mcode Studio.lnk"
  ReadRegStr $0 HKCU "Software\Classes\.mcode" ""
  ${If} $0 == "Mcode.File"
    DeleteRegKey HKCU "Software\Classes\.mcode"
  ${EndIf}
  DeleteRegKey HKCU "Software\Classes\Mcode.File"
  DeleteRegKey HKCU "${KEY}"
  DeleteRegKey HKCU "Software\Mcode"
  ${un.RefreshShellIcons}
SectionEnd
