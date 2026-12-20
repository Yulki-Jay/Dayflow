Unicode True
!ifndef NSIS_WIN32_MAKENSIS
Target amd64-unicode
!endif
RequestExecutionLevel user
!include "MUI2.nsh"
!include "x64.nsh"
!include "WinVer.nsh"

Name "Dayflow"
OutFile "..\release\Dayflow-${VERSION}-windows-x64-setup.exe"
InstallDir "$LOCALAPPDATA\Programs\Dayflow"
SetCompressor /SOLID lzma
Icon "dayflow.ico"
UninstallIcon "dayflow.ico"
VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "Dayflow"
VIAddVersionKey "FileDescription" "Dayflow for Windows Setup"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "Copyright (c) 2025 Jerry Liu and contributors"
!define UNKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Dayflow"
!define MUI_ABORTWARNING
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "..\LICENSE"
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN "$INSTDIR\Dayflow.exe"
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"
!insertmacro MUI_LANGUAGE "English"

Function .onInit
  ${IfNot} ${RunningX64}
  ${OrIfNot} ${AtLeastWin10}
    MessageBox MB_ICONSTOP "Dayflow requires Windows 10/11 x64." /SD IDOK
    Abort
  ${EndIf}
FunctionEnd

Section "Dayflow"
  SetOutPath "$INSTDIR"
  File "..\release\Dayflow.exe"
  File "..\release\THIRD-PARTY-NOTICES.txt"
  File "..\release\WebView2RuntimeInstallerX64.exe"
  SetOutPath "$INSTDIR\tools"
  File /r "..\release\tools\*.*"
  SetOutPath "$INSTDIR"
  File /oname=LICENSE.txt "..\LICENSE"
  ExecWait '"$INSTDIR\WebView2RuntimeInstallerX64.exe" /silent /install' $0
  Delete "$INSTDIR\WebView2RuntimeInstallerX64.exe"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateShortcut "$SMPROGRAMS\Dayflow.lnk" "$INSTDIR\Dayflow.exe"
  CreateShortcut "$DESKTOP\Dayflow.lnk" "$INSTDIR\Dayflow.exe"
  WriteRegStr HKCU "${UNKEY}" "DisplayName" "Dayflow"
  WriteRegStr HKCU "${UNKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNKEY}" "DisplayIcon" "$INSTDIR\Dayflow.exe"
  WriteRegStr HKCU "${UNKEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegDWORD HKCU "${UNKEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNKEY}" "NoRepair" 1
SectionEnd

Section "Uninstall"
  ClearErrors
  Delete "$INSTDIR\Dayflow.exe"
  IfErrors 0 +3
    MessageBox MB_ICONSTOP "Please exit Dayflow from the system tray first." /SD IDOK
    Abort
  Delete "$INSTDIR\THIRD-PARTY-NOTICES.txt"
  Delete "$INSTDIR\LICENSE.txt"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir /r "$INSTDIR\tools"
  Delete "$SMPROGRAMS\Dayflow.lnk"
  Delete "$DESKTOP\Dayflow.lnk"
  DeleteRegKey HKCU "${UNKEY}"
  DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "Dayflow"
  RMDir "$INSTDIR"
SectionEnd
