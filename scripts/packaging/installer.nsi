; Windows installer. Built by scripts/build.sh:
; makensis -DARCH=x64 -DVERSION=0.1.0-beta.1 -DVERSION4=0.1.0.0 -DSRC=folder -DOUT=file.exe installer.nsi
; ARCH is x64 or arm64.
Unicode true
SetCompressor /SOLID lzma
!include MUI2.nsh
!include x64.nsh
!include LogicLib.nsh
!include FileFunc.nsh

!define APP "Wolmuti Network Scan"
!define OLDAPP "Universal Network Scan" ; name up to 0.1.0-beta.5
!define EXE "WolmutiNetworkScan.exe"
!define CLI "wns-cli.exe"
!define OLDEXE "UniversalNetworkScan.exe" ; names up to 0.1.0-beta.6
!define OLDCLI "uns-cli.exe"
!define UNINST "Software\Microsoft\Windows\CurrentVersion\Uninstall\UniversalNetworkScan"

Name "${APP} BETA"
OutFile "${OUT}"
InstallDir "$PROGRAMFILES64\${APP}"
RequestExecutionLevel admin
ManifestDPIAware true
BrandingText "${APP} BETA ${VERSION} ${ARCH}"

VIProductVersion "${VERSION4}"
VIAddVersionKey ProductName "${APP}"
VIAddVersionKey CompanyName "wolmuti"
VIAddVersionKey FileDescription "${APP} BETA setup"
VIAddVersionKey FileVersion "${VERSION}"
VIAddVersionKey ProductVersion "${VERSION}"
VIAddVersionKey LegalCopyright "© 2026 Fly System di Toto Alex – wolmuti"

!define MUI_ICON "..\..\assets\icon.ico"
!define MUI_UNICON "..\..\assets\icon.ico"
!define MUI_ABORTWARNING
!define MUI_LANGDLL_REGISTRY_ROOT HKLM
!define MUI_LANGDLL_REGISTRY_KEY "${UNINST}"
!define MUI_LANGDLL_REGISTRY_VALUENAME InstallerLanguage
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "$(terms)"
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_FUNCTION launch
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "Italian"
!insertmacro MUI_LANGUAGE "French"
!insertmacro MUI_LANGUAGE "Portuguese"
!insertmacro MUI_LANGUAGE "Spanish"
!insertmacro MUI_RESERVEFILE_LANGDLL

; The licence in the language of the setup, then the text used by each language.
LicenseLangString terms ${LANG_ENGLISH} "..\..\legal\en.txt"
LicenseLangString terms ${LANG_ITALIAN} "..\..\legal\it.txt"
LicenseLangString terms ${LANG_FRENCH} "..\..\legal\fr.txt"
LicenseLangString terms ${LANG_PORTUGUESE} "..\..\legal\pt.txt"
LicenseLangString terms ${LANG_SPANISH} "..\..\legal\es.txt"

LangString running ${LANG_ENGLISH} "${APP} is running: nothing has been changed. Close its window, wait 15 seconds and try again."
LangString running ${LANG_ITALIAN} "${APP} è in esecuzione: non è stato cambiato nulla. Chiudi la sua finestra, attendi 15 secondi e riprova."
LangString running ${LANG_FRENCH} "${APP} est en cours d'exécution : rien n'a été modifié. Ferme sa fenêtre, attends 15 secondes et réessaie."
LangString running ${LANG_PORTUGUESE} "${APP} está em execução: nada foi alterado. Fecha a janela, espera 15 segundos e tenta de novo."
LangString running ${LANG_SPANISH} "${APP} se está ejecutando: no se ha cambiado nada. Cierra su ventana, espera 15 segundos e inténtalo de nuevo."
LangString only64 ${LANG_ENGLISH} "${APP} needs 64-bit Windows 10 or 11."
LangString only64 ${LANG_ITALIAN} "${APP} richiede Windows 10 o 11 a 64 bit."
LangString only64 ${LANG_FRENCH} "${APP} demande Windows 10 ou 11 en 64 bits."
LangString only64 ${LANG_PORTUGUESE} "${APP} requer o Windows 10 ou 11 de 64 bits."
LangString only64 ${LANG_SPANISH} "${APP} requiere Windows 10 u 11 de 64 bits."
LangString onlyarm ${LANG_ENGLISH} "This version is for computers with an ARM processor, and this computer does not have one. Download the x64 version from wolmuti.com."
LangString onlyarm ${LANG_ITALIAN} "Questa versione è per i computer con processore ARM, e questo computer non lo ha. Scarica la versione x64 da wolmuti.com."
LangString onlyarm ${LANG_FRENCH} "Cette version est destinée aux ordinateurs avec un processeur ARM, et cet ordinateur n'en a pas. Télécharge la version x64 sur wolmuti.com."
LangString onlyarm ${LANG_PORTUGUESE} "Esta versão é para computadores com processador ARM, e este computador não o tem. Transfere a versão x64 em wolmuti.com."
LangString onlyarm ${LANG_SPANISH} "Esta versión es para ordenadores con procesador ARM, y este ordenador no lo tiene. Descarga la versión x64 de wolmuti.com."
LangString betterarm ${LANG_ENGLISH} "This computer has an ARM processor: the arm64 version on wolmuti.com works better. Install the x64 version anyway?"
LangString betterarm ${LANG_ITALIAN} "Questo computer ha un processore ARM: la versione arm64 su wolmuti.com funziona meglio. Installare comunque la versione x64?"
LangString betterarm ${LANG_FRENCH} "Cet ordinateur a un processeur ARM : la version arm64 sur wolmuti.com fonctionne mieux. Installer quand même la version x64 ?"
LangString betterarm ${LANG_PORTUGUESE} "Este computador tem um processador ARM: a versão arm64 em wolmuti.com funciona melhor. Instalar mesmo assim a versão x64?"
LangString betterarm ${LANG_SPANISH} "Este ordenador tiene un procesador ARM: la versión arm64 de wolmuti.com funciona mejor. ¿Instalar de todos modos la versión x64?"
LangString deldata ${LANG_ENGLISH} "Do you also want to delete your data (clients, devices, notes and settings)? It cannot be recovered.$\r$\n$\r$\nChoose No to keep it for a future installation."
LangString deldata ${LANG_ITALIAN} "Vuoi eliminare anche i tuoi dati (clienti, dispositivi, note e impostazioni)? Non si potranno recuperare.$\r$\n$\r$\nScegli No per conservarli per una futura installazione."
LangString deldata ${LANG_FRENCH} "Veux-tu aussi supprimer tes données (clients, appareils, notes et paramètres) ? Elles seront irrécupérables.$\r$\n$\r$\nChoisis Non pour les garder pour une prochaine installation."
LangString deldata ${LANG_PORTUGUESE} "Queres eliminar também os teus dados (clientes, dispositivos, notas e definições)? Não poderão ser recuperados.$\r$\n$\r$\nEscolhe Não para os guardar para uma futura instalação."
LangString deldata ${LANG_SPANISH} "¿Quieres eliminar también tus datos (clientes, dispositivos, notas y ajustes)? No se podrán recuperar.$\r$\n$\r$\nElige No para conservarlos para una futura instalación."

; With /UPDATE the program itself has started this setup: wait for its end and
; start it again, whatever happens.
Var update
Var old  ; folder of the version already installed
Var done ; the new files are all in place

; A running program cannot be replaced or removed.
!macro INUSE file
  ${If} ${FileExists} "${file}"
    ClearErrors
    FileOpen $0 "${file}" a
    ${If} ${Errors}
      StrCpy $2 1
    ${Else}
      FileClose $0
    ${EndIf}
  ${EndIf}
!macroend
!macro CLOSED un
; Through Explorer, so that the program does not inherit administrator rights.
Function ${un}launch
  ${If} ${FileExists} "$INSTDIR\${EXE}"
    Exec '"$WINDIR\explorer.exe" "$INSTDIR\${EXE}"'
  ${ElseIf} ${FileExists} "$old\${EXE}"
    Exec '"$WINDIR\explorer.exe" "$old\${EXE}"'
  ${ElseIf} ${FileExists} "$old\${OLDEXE}"
    Exec '"$WINDIR\explorer.exe" "$old\${OLDEXE}"'
  ${EndIf}
FunctionEnd
Function ${un}closed
  StrCpy $1 0
  again:
  StrCpy $2 0
  !insertmacro INUSE "$INSTDIR\${EXE}"
  !insertmacro INUSE "$old\${EXE}"
  !insertmacro INUSE "$old\${OLDEXE}"
  ${If} $2 == 1
    IntOp $1 $1 + 1
    ${If} $update == 1
    ${AndIf} $1 < 120
      Sleep 500
      Goto again
    ${EndIf}
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(running)" /SD IDCANCEL IDRETRY again
    SetErrorLevel 2
    ${If} $update == 1
      Call ${un}launch
    ${EndIf}
    Quit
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
  !insertmacro MUI_LANGDLL_DISPLAY
  ${GetParameters} $0
  ClearErrors
  ${GetOptions} $0 "/UPDATE" $1
  ${IfNot} ${Errors}
    StrCpy $update 1
  ${EndIf}
!if ${ARCH} == arm64
  ${IfNot} ${IsNativeARM64}
    MessageBox MB_ICONSTOP "$(onlyarm)" /SD IDOK
    SetErrorLevel 3
    Quit
  ${EndIf}
!else
  ${If} ${IsNativeARM64}
    MessageBox MB_ICONQUESTION|MB_YESNO "$(betterarm)" /SD IDYES IDYES +2
    Quit
  ${EndIf}
!endif
  SetRegView 64
  ReadRegStr $0 HKLM "${UNINST}" InstallLocation ; updates stay where they are
  ${If} $0 != ""
    StrCpy $old $0
    ${If} $0 != "$PROGRAMFILES64\${OLDAPP}" ; only that folder takes the new name
      StrCpy $INSTDIR $0
    ${EndIf}
  ${EndIf}
FunctionEnd

Function un.onInit
  SetRegView 64
  !insertmacro MUI_UNGETLANGUAGE
  StrCpy $old $INSTDIR
FunctionEnd

; Programs that may be open can be renamed, not overwritten.
!macro ASIDE file
  Delete "$INSTDIR\${file}.uns-old"
  ${If} ${FileExists} "$INSTDIR\${file}"
    Rename "$INSTDIR\${file}" "$INSTDIR\${file}.uns-old"
  ${EndIf}
!macroend
!macro BACK file
  ${If} ${FileExists} "$INSTDIR\${file}.uns-old"
    Delete "$INSTDIR\${file}"
    Rename "$INSTDIR\${file}.uns-old" "$INSTDIR\${file}"
  ${EndIf}
!macroend

Function relaunch
  ${If} $update == 1
    Call launch
  ${EndIf}
FunctionEnd
Function .onInstSuccess
  Call relaunch
FunctionEnd
; The previous version goes back to work when the new one cannot be installed.
Function restore
  ${If} $done != 1
    ${If} ${FileExists} "$old\${OLDEXE}"
      Delete "$INSTDIR\${EXE}"
      Delete "$INSTDIR\${CLI}"
    ${EndIf}
    !insertmacro BACK "${EXE}"
    !insertmacro BACK "${CLI}"
    !insertmacro BACK "strumenti-tools\PuTTY\putty.exe"
    !insertmacro BACK "strumenti-tools\WinSCP\WinSCP.exe"
  ${EndIf}
FunctionEnd
Function .onInstFailed
  Call restore
  Call relaunch
FunctionEnd


Section
  Call closed
  !insertmacro ASIDE "${EXE}"
  !insertmacro ASIDE "${CLI}"
  !insertmacro ASIDE "strumenti-tools\PuTTY\putty.exe"
  !insertmacro ASIDE "strumenti-tools\WinSCP\WinSCP.exe"
  SetShellVarContext all
  SetOutPath "$INSTDIR"
  ClearErrors
  File /r "${SRC}\*.*"
  ${If} ${Errors} ; a file has been skipped
    Abort
  ${EndIf}
  StrCpy $done 1
  Delete "$INSTDIR\${EXE}.uns-old"
  Delete "$INSTDIR\${CLI}.uns-old"
  Delete "$INSTDIR\strumenti-tools\PuTTY\putty.exe.uns-old"
  Delete "$INSTDIR\strumenti-tools\WinSCP\WinSCP.exe.uns-old"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  ; What the previous version leaves under other names or in another folder.
  ${If} $old == ""
    StrCpy $old $INSTDIR
  ${EndIf}
  Delete "$old\${OLDEXE}"
  Delete "$old\${OLDCLI}"
  Delete "$old\Manuale-Universal-Network-Scan-BETA-ITA.pdf"
  Delete "$old\User-Guide-Universal-Network-Scan-BETA-ENG.pdf"
  ${If} $old != $INSTDIR
    Delete "$old\${EXE}"
    Delete "$old\${CLI}"
    Delete "$old\LICENZA-LICENSE.txt"
    Delete "$old\THIRD-PARTY.txt"
    Delete "$old\uninstall.exe"
    RMDir /r "$old\strumenti-tools" ; PuTTY and WinSCP
    RMDir "$old"
  ${EndIf}
  Delete "$SMPROGRAMS\${OLDAPP}.lnk"
  ; Only who still has the icon on the desktop gets the new one.
  StrCpy $2 1
  ReadRegStr $0 HKLM "${UNINST}" DisplayName
  ${If} $0 != ""
  ${AndIfNot} ${FileExists} "$DESKTOP\${APP}.lnk"
  ${AndIfNot} ${FileExists} "$DESKTOP\${OLDAPP}.lnk"
    StrCpy $2 0
  ${EndIf}
  Delete "$DESKTOP\${OLDAPP}.lnk"
  CreateShortcut "$SMPROGRAMS\${APP}.lnk" "$INSTDIR\${EXE}"
  ${If} $2 == 1
    CreateShortcut "$DESKTOP\${APP}.lnk" "$INSTDIR\${EXE}"
  ${EndIf}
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
  nsExec::Exec 'netsh advfirewall firewall delete rule name="${OLDAPP}"'
  Pop $0
  nsExec::Exec 'netsh advfirewall firewall delete rule name="${APP}"'
  Pop $0
  nsExec::Exec 'netsh advfirewall firewall add rule name="${APP}" dir=in action=allow program="$INSTDIR\${EXE}" protocol=udp profile=private,domain remoteip=localsubnet,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,169.254.0.0/16'
  Pop $0
SectionEnd

; User data (settings, devices) is deleted only when the user asks for it.
Section Uninstall
  Call un.closed
  SetShellVarContext all
  Delete "$SMPROGRAMS\${APP}.lnk"
  Delete "$DESKTOP\${APP}.lnk"
  Delete "$INSTDIR\${EXE}"
  Delete "$INSTDIR\${CLI}"
  Delete "$INSTDIR\*.uns-old"
  Delete "$INSTDIR\LICENZA-LICENSE.txt"
  Delete "$INSTDIR\THIRD-PARTY.txt"
  Delete "$INSTDIR\*.pdf"
  Delete "$INSTDIR\uninstall.exe"
  RMDir /r "$INSTDIR\strumenti-tools" ; PuTTY and WinSCP
  RMDir "$INSTDIR"
  DeleteRegKey HKLM "${UNINST}"
  SetShellVarContext current
  ${If} ${FileExists} "$APPDATA\UniversalNetworkScan\*.*"
    MessageBox MB_ICONQUESTION|MB_YESNO|MB_DEFBUTTON2 "$(deldata)" /SD IDNO IDNO +2
    RMDir /r "$APPDATA\UniversalNetworkScan"
  ${EndIf}
  nsExec::Exec 'netsh advfirewall firewall delete rule name="${OLDAPP}"'
  Pop $0
  nsExec::Exec 'netsh advfirewall firewall delete rule name="${APP}"'
  Pop $0
SectionEnd
