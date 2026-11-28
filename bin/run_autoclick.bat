@echo off
rem === Run Autoclick with systray (no console window) ===
pushd "%~dp0"
start "" "%~dp0autoclick.exe"
popd
exit
