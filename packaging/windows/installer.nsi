Unicode true
!include "MUI2.nsh"
!include "x64.nsh"
!include "WinVer.nsh"
!include "FileFunc.nsh"

!define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Hexolium"
!define WEBVIEW_CLIENT "Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"

Name "Hexolium"
OutFile "${OUTPUT}"
InstallDir "$LOCALAPPDATA\Programs\Hexolium"
InstallDirRegKey HKCU "${UNINSTALL_KEY}" "InstallLocation"
RequestExecutionLevel user
ManifestDPIAware true
SetCompressor /SOLID lzma

VIProductVersion "${VERSION}.0"
VIFileVersion "${VERSION}.0"
VIAddVersionKey "CompanyName" "CheatersUnited"
VIAddVersionKey "FileDescription" "Hexolium Setup"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "GPL-3.0 CheatersUnited"
VIAddVersionKey "ProductName" "Hexolium"
VIAddVersionKey "ProductVersion" "${VERSION}"

!define MUI_ICON "${__FILEDIR__}\icon.ico"
!define MUI_UNICON "${__FILEDIR__}\icon.ico"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\Hexolium.exe"

!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "German"

LangString UNSUPPORTED ${LANG_ENGLISH} "Hexolium needs a 64-bit version of Windows 10 or later."
LangString UNSUPPORTED ${LANG_GERMAN} "Hexolium braucht eine 64-Bit-Version von Windows 10 oder neuer."
LangString WEBVIEW_FAILED ${LANG_ENGLISH} "The Microsoft Edge WebView2 Runtime could not be installed. Hexolium needs it to start. Check your internet connection and run the setup again."
LangString WEBVIEW_FAILED ${LANG_GERMAN} "Die Microsoft Edge WebView2 Runtime konnte nicht installiert werden. Hexolium startet nicht ohne sie. Prüfe deine Internetverbindung und starte das Setup erneut."

Function .onInit
  ${IfNot} ${AtLeastWin10}
  ${OrIfNot} ${RunningX64}
    MessageBox MB_OK|MB_ICONSTOP "$(UNSUPPORTED)" /SD IDOK
    SetErrorLevel 64
    Abort
  ${EndIf}
FunctionEnd

Section "Hexolium"
  SetOutPath "$INSTDIR"
  File "/oname=Hexolium.exe" "${APPLICATION}"
  File "/oname=LICENSE.txt" "${LICENSE}"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  CreateShortcut "$SMPROGRAMS\Hexolium.lnk" "$INSTDIR\Hexolium.exe"
  CreateShortcut "$DESKTOP\Hexolium.lnk" "$INSTDIR\Hexolium.exe"

  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayName" "Hexolium"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayIcon" "$INSTDIR\Hexolium.exe"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "Publisher" "CheatersUnited"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "URLInfoAbout" "https://hexolium.xyz"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKCU "${UNINSTALL_KEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoRepair" 1
  SectionGetSize 0 $0
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "EstimatedSize" $0

  ReadRegStr $0 HKLM "SOFTWARE\WOW6432Node\${WEBVIEW_CLIENT}" "pv"
  ${If} $0 == ""
    ReadRegStr $0 HKCU "Software\${WEBVIEW_CLIENT}" "pv"
  ${EndIf}

  ${If} $0 == ""
    InitPluginsDir
    File "/oname=$PLUGINSDIR\webview2.exe" "${WEBVIEW}"
    DetailPrint "Microsoft Edge WebView2 Runtime"
    ExecWait '"$PLUGINSDIR\webview2.exe" /silent /install' $1
    ${If} $1 != 0
      MessageBox MB_OK|MB_ICONEXCLAMATION "$(WEBVIEW_FAILED)" /SD IDOK
    ${EndIf}
  ${EndIf}
SectionEnd

Section "Uninstall"
  Delete "$INSTDIR\Hexolium.exe"
  Delete "$INSTDIR\Hexolium.exe.bak"
  Delete "$INSTDIR\Hexolium.exe.old.*"
  Delete "$INSTDIR\LICENSE.txt"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\Hexolium.lnk"
  Delete "$DESKTOP\Hexolium.lnk"
  DeleteRegKey HKCU "${UNINSTALL_KEY}"
SectionEnd
