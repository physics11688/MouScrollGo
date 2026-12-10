@echo off
setlocal
set "script=%~dp0uninstall.ps1"
cd /d "%TEMP%"
(
  powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%script%" %*
  if errorlevel 1 (
    pause
    exit /b 1
  )
  pause
  exit /b 0
)
