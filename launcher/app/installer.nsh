; Tauri includes this file in the installer it makes. src/setup.rs shows the window that people see.
; Without WebView2 there can be none; then the pages of NSIS follow, where the rules have a box to tick as well.

!define MUI_CUSTOMFUNCTION_GUIINIT ShowSetup
!define MUI_LICENSEPAGE_CHECKBOX

; Here, because only now it is known where the program is.
!macro NSIS_HOOK_PREFINISHPAGE
  Function ShowSetup
    ; Updates show their progress and ask nothing.
    ${If} $PassiveMode = 1
    ${OrIf} $UpdateMode = 1
      Return
    ${EndIf}
    ReadRegStr $0 HKLM "SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
    ${If} $0 == ""
      ReadRegStr $0 HKCU "SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
    ${EndIf}
    ${If} $0 == ""
      Return
    ${EndIf}
    InitPluginsDir
    ; Called differently, or the installer would close it like a launcher that is open.
    File "/oname=$PLUGINSDIR\ModKitsu-Setup.exe" "${MAINBINARYSRCPATH}"
    ; Builds made with MinGW do not start without this file; those of Visual Studio have it inside.
    !searchreplace LOADER "${MAINBINARYSRCPATH}" "modkitsu-launcher.exe" "WebView2Loader.dll"
    !if /FileExists "${LOADER}"
      File "/oname=$PLUGINSDIR\WebView2Loader.dll" "${LOADER}"
    !endif
    ClearErrors
    ExecWait '"$PLUGINSDIR\ModKitsu-Setup.exe" --setup "$EXEPATH" "$INSTDIR"' $0
    ${IfNot} ${Errors}
    ${AndIf} $0 = 0
      Quit
    ${EndIf}
  FunctionEnd
!macroend
