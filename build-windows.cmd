@echo off
rem Builds mpc_editor.exe in this folder. Double-click this file, or run it in a terminal.
cd /d "%~dp0"
set "GO=go"
where go >nul 2>nul || set "GO=C:\Program Files\Go\bin\go.exe"
set CGO_ENABLED=0
echo Building mpc_editor.exe ...
"%GO%" build -o mpc_editor.exe ./cmd/mpc_editor
if errorlevel 1 (
  echo.
  echo BUILD FAILED. Close the MPC Editor window if it is open, then try again.
) else (
  echo.
  echo Done: mpc_editor.exe is ready.
)
if "%~1"=="" pause
