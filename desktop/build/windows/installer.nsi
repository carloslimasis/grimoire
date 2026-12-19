; Grimoire Reader - Windows installer (NSIS 3, Modern UI 2).
;
; Built by `desktop/build/package.sh windows`, which passes:
;   /DVERSION=1.2.3        display version
;   /DVIVERSION=1.2.3.0    four-part numeric version for the file properties
;   /DEXE=<path>           the built grimoire-reader.exe
;   /DICON=<path>          the .ico extracted from that exe
;   /DOUTFILE=<path>       the setup .exe to write
;
; Per-user install into %LOCALAPPDATA%\Programs - no administrator prompt,
; the same place browsers and editors install themselves for one user.
;
; The app renders in WebView2, which ships with Windows 11 and current
; Windows 10. Without it the window would just never appear (Wails only logs
; the error, and a GUI exe has no console), so .onInit checks for the runtime
; and offers Microsoft's download page instead of bundling the bootstrapper.

Unicode true
ManifestDPIAware true
RequestExecutionLevel user
SetCompressor /SOLID lzma

!define APPNAME "Grimoire Reader"
!define EXENAME "grimoire-reader.exe"
!define UNINSTKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\io.github.carloslimasis.grimoire.Reader"

Name "${APPNAME}"
OutFile "${OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\${APPNAME}"
InstallDirRegKey HKCU "${UNINSTKEY}" "InstallLocation"
BrandingText "${APPNAME} ${VERSION}"

VIProductVersion "${VIVERSION}"
VIFileVersion "${VIVERSION}"
VIAddVersionKey "ProductName" "${APPNAME}"
VIAddVersionKey "FileDescription" "${APPNAME} Setup"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "Copyright (c) 2026 Carlos Lima"

!include "MUI2.nsh"

!define MUI_ICON "${ICON}"
!define MUI_UNICON "${ICON}"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\${EXENAME}"
!define MUI_FINISHPAGE_RUN_TEXT "Open ${APPNAME}"

!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "PortugueseBR"

; Where the Evergreen WebView2 runtime registers itself (Microsoft's
; "Detect if a WebView2 Runtime is already installed" guidance): the
; per-machine key under WOW6432Node, or the per-user key.
!define WEBVIEW2_KEY "SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"
!define WEBVIEW2_URL "https://go.microsoft.com/fwlink/p/?LinkId=2124703"

Function .onInit
  SetRegView 64
  ReadRegStr $0 HKLM "SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
  StrCmp $0 "" 0 +2
  ReadRegStr $0 HKCU "${WEBVIEW2_KEY}" "pv"
  StrCmp $0 "" webview2_missing
  StrCmp $0 "0.0.0.0" webview2_missing
  Return
webview2_missing:
  MessageBox MB_YESNO|MB_ICONEXCLAMATION "${APPNAME} needs the Microsoft Edge WebView2 Runtime, which isn't installed.$\r$\n$\r$\nOpen Microsoft's download page now? (Setup continues either way.)" IDNO +2
  ExecShell "open" "${WEBVIEW2_URL}"
FunctionEnd

Section "Install"
  SetOutPath "$INSTDIR"
  File "/oname=${EXENAME}" "${EXE}"
  WriteUninstaller "$INSTDIR\Uninstall.exe"

  CreateShortcut "$SMPROGRAMS\${APPNAME}.lnk" "$INSTDIR\${EXENAME}"

  WriteRegStr HKCU "${UNINSTKEY}" "DisplayName" "${APPNAME}"
  WriteRegStr HKCU "${UNINSTKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTKEY}" "Publisher" "grimoire"
  WriteRegStr HKCU "${UNINSTKEY}" "URLInfoAbout" "https://github.com/carloslimasis/grimoire"
  WriteRegStr HKCU "${UNINSTKEY}" "DisplayIcon" "$INSTDIR\${EXENAME}"
  WriteRegStr HKCU "${UNINSTKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTKEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "${UNINSTKEY}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINSTKEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTKEY}" "NoRepair" 1
SectionEnd

; Removes only what the installer put down. The Local Library, config.toml
; and reader-progress.json belong to the grimoire CLI and stay.
Section "Uninstall"
  Delete "$SMPROGRAMS\${APPNAME}.lnk"
  Delete "$INSTDIR\${EXENAME}"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  DeleteRegKey HKCU "${UNINSTKEY}"
SectionEnd
