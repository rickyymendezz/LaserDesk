@echo off
title Laser Desk - enable iPad access
net session >nul 2>&1
if %errorlevel% neq 0 (
  echo Asking Windows for administrator permission...
  powershell -NoProfile -Command "Start-Process -FilePath '%~f0' -Verb RunAs"
  exit /b
)
echo.
echo  Letting the Laser Desk relay answer on your Wi-Fi (port 8765)...
netsh http delete urlacl url=http://+:8765/ >nul 2>&1
netsh http add urlacl url=http://+:8765/ sddl=D:(A;;GX;;;WD)
netsh advfirewall firewall delete rule name="Laser Desk (iPad)" >nul 2>&1
netsh advfirewall firewall add rule name="Laser Desk (iPad)" dir=in action=allow protocol=TCP localport=8765 profile=private
echo.
echo  Done. Close the black relay window if it is open, then start "Start Color Picker.bat" again.
echo  The relay window will show the address to type into Safari on the iPad.
echo.
echo  Note: your Wi-Fi must be set to a Private network in Windows for the iPad to connect.
echo.
pause
