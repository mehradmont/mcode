// "Mcode Studio.exe": starts "mcode.exe studio" without a console window.
#include <windows.h>
#include <shellapi.h>
#include <wchar.h>
int WINAPI wWinMain(HINSTANCE i, HINSTANCE p, PWSTR args, int show) {
  (void)i; (void)p; (void)show;
  static WCHAR dir[32768], exe[32768], cmd[65536];
  GetModuleFileNameW(NULL, dir, 32000);
  WCHAR *cut = wcsrchr(dir, L'\\'); if (cut) *cut = 0;
  wcscpy(exe, dir); wcscat(exe, L"\\bin\\mcode.exe");
  if (wcslen(args) > 30000) return 1;
  wcscpy(cmd, L"\""); wcscat(cmd, exe); wcscat(cmd, L"\" studio "); wcscat(cmd, args);
  STARTUPINFOW si = { .cb = sizeof si }; PROCESS_INFORMATION pi;
  if (!CreateProcessW(exe, cmd, NULL, NULL, FALSE, CREATE_NO_WINDOW | CREATE_UNICODE_ENVIRONMENT, NULL, NULL, &si, &pi)) {
    MessageBoxW(NULL, L"bin\\mcode.exe was not found. Please install Mcode again.", L"Mcode Studio", MB_ICONERROR); return 1;
  }
  AllowSetForegroundWindow(pi.dwProcessId);
  // a problem at the start would otherwise stay invisible
  if (WaitForSingleObject(pi.hProcess, 4000) == WAIT_OBJECT_0) { DWORD code = 0; GetExitCodeProcess(pi.hProcess, &code); if (code) MessageBoxW(NULL, L"Mcode Studio could not start.\nTo see the reason, open a terminal and type:  mcode studio", L"Mcode Studio", MB_ICONERROR); }
  CloseHandle(pi.hThread); CloseHandle(pi.hProcess); return 0;
}
