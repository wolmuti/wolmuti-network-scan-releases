; Windows installer. Built by scripts/build.sh:
; makensis -DVERSION=0.1.0-beta.1 -DVERSION4=0.1.0.0 -DSRC=folder -DOUT=file.exe installer.nsi
Unicode true
SetCompressor /SOLID lzma
!include MUI2.nsh
!include x64.nsh
!include LogicLib.nsh

!define APP "Universal Network Scan"
!define EXE "UniversalNetworkScan.exe"
!define UNINST "Software\Microsoft\Windows\CurrentVersion\Uninstall\UniversalNetworkScan"

Name "${APP} BETA"
OutFile "${OUT}"
InstallDir "$PROGRAMFILES64\${APP}"
RequestExecutionLevel admin
ManifestDPIAware true
BrandingText "${APP} BETA ${VERSION} - by wolmuti"

VIProductVersion "${VERSION4}"
VIAddVersionKey ProductName "${APP}"
VIAddVersionKey CompanyName "wolmuti"
VIAddVersionKey FileDescription "${APP} BETA setup"
VIAddVersionKey FileVersion "${VERSION}"
VIAddVersionKey ProductVersion "${VERSION}"
VIAddVersionKey LegalCopyright "(c) 2026 wolmuti"

!define MUI_ICON "..\..\assets\icon.ico"
!define MUI_UNICON "..\..\assets\icon.ico"
!define MUI_ABORTWARNING
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "..\..\legal\LICENZA-LICENSE.txt"
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_FUNCTION launch
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "Italian"

LangString running ${LANG_ENGLISH} "${APP} is running. Close its window, wait 15 seconds and try again."
LangString running ${LANG_ITALIAN} "${APP} è in esecuzione. Chiudi la sua finestra, attendi 15 secondi e riprova."
LangString only64 ${LANG_ENGLISH} "${APP} needs 64-bit Windows 10 or 11."
LangString only64 ${LANG_ITALIAN} "${APP} richiede Windows 10 o 11 a 64 bit."

; A running program cannot be replaced or removed.
!macro CLOSED un
Function ${un}closed
  again:
  ${If} ${FileExists} "$INSTDIR\${EXE}"
    ClearErrors
    FileOpen $0 "$INSTDIR\${EXE}" a
    ${If} ${Errors}
      MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(running)" /SD IDCANCEL IDRETRY again
      SetErrorLevel 2
      Quit
    ${EndIf}
    FileClose $0
  ${EndIf}
FunctionEnd
!macroend
!insertmacro CLOSED ""
!insertmacro CLOSED "un."

Function .onInit
  ${IfNot} ${RunningX64}
    MessageBox MB_ICONSTOP "$(only64)" /SD IDOK
    Quit
  ${EndIf}
  SetRegView 64
  ReadRegStr $0 HKLM "${UNINST}" InstallLocation ; updates stay where they are
  ${If} $0 != ""
    StrCpy $INSTDIR $0
  ${EndIf}
FunctionEnd

Function un.onInit
  SetRegView 64
FunctionEnd

; Through Explorer, so that the program does not inherit administrator rights.
Function launch
  Exec '"$WINDIR\explorer.exe" "$INSTDIR\${EXE}"'
FunctionEnd

Section
  Call closed
  SetShellVarContext all
  SetOutPath "$INSTDIR"
  File /r "${SRC}\*.*"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  CreateShortcut "$SMPROGRAMS\${APP}.lnk" "$INSTDIR\${EXE}"
  CreateShortcut "$DESKTOP\${APP}.lnk" "$INSTDIR\${EXE}"
  WriteRegStr HKLM "${UNINST}" DisplayName "${APP} BETA"
  WriteRegStr HKLM "${UNINST}" DisplayVersion "${VERSION}"
  WriteRegStr HKLM "${UNINST}" Publisher "wolmuti"
  WriteRegStr HKLM "${UNINST}" URLInfoAbout "https://wolmuti.com"
  WriteRegStr HKLM "${UNINST}" DisplayIcon "$INSTDIR\${EXE}"
  WriteRegStr HKLM "${UNINST}" InstallLocation "$INSTDIR"
  WriteRegStr HKLM "${UNINST}" UninstallString '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKLM "${UNINST}" QuietUninstallString '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKLM "${UNINST}" NoModify 1
  WriteRegDWORD HKLM "${UNINST}" NoRepair 1
  SectionGetSize 0 $0
  WriteRegDWORD HKLM "${UNINST}" EstimatedSize $0
  ; Devices answer discovery requests with packets that the firewall would block, also from
  ; private addresses that belong to another network.
  nsExec::Exec 'netsh advfirewall firewall delete rule name="${APP}"'
  Pop $0
  nsExec::Exec 'netsh advfirewall firewall add rule name="${APP}" dir=in action=allow program="$INSTDIR\${EXE}" protocol=udp profile=private,domain remoteip=localsubnet,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,169.254.0.0/16'
  Pop $0
SectionEnd

; User data (settings, devices) is kept on purpose.
Section Uninstall
  Call un.closed
  SetShellVarContext all
  Delete "$SMPROGRAMS\${APP}.lnk"
  Delete "$DESKTOP\${APP}.lnk"
  Delete "$INSTDIR\${EXE}"
  Delete "$INSTDIR\uns-cli.exe"
  Delete "$INSTDIR\LICENZA-LICENSE.txt"
  Delete "$INSTDIR\THIRD-PARTY.txt"
  Delete "$INSTDIR\*.pdf"
  Delete "$INSTDIR\uninstall.exe"
  RMDir /r "$INSTDIR\strumenti-tools" ; PuTTY and WinSCP
  RMDir "$INSTDIR"
  DeleteRegKey HKLM "${UNINST}"
  nsExec::Exec 'netsh advfirewall firewall delete rule name="${APP}"'
  Pop $0
SectionEnd
