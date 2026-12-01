!macro customUnInstall
  ReadRegStr $0 HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "app.selgo.desktop"
  ; Leave a portable copy's login item registered if it points elsewhere.
  ${If} $0 == '$\"$INSTDIR\selgo.exe$\" --mygo-opened-at-login'
    DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "app.selgo.desktop"
    DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run" "app.selgo.desktop"
  ${EndIf}
!macroend
