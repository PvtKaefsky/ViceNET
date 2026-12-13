@echo off
rem ViceNet - install the local Whisper speech-to-text server (whisper.cpp) into ...\plugins\ViceNet\whisper\
rem Usage: install-whisper.bat "D:\Games\MyBuild"    (or run install.bat, which offers it)
rem Same as the "Install local Whisper" button on the dashboard's Whisper page.
rem (2.1) the build folder, its bin folder, a fork folder (vodka\bin...), or the plugins\ViceNet folder itself
setlocal
set "LARP=%~1"
if not defined LARP set /p "LARP= Build folder (drag it here): "
set "LARP=%LARP:"=%"
if "%LARP:~-1%"=="\" set "LARP=%LARP:~0,-1%"
set "VN="
for %%S in ("\bin\plugins\ViceNet" "\plugins\ViceNet" "\vodka\bin\plugins\ViceNet" "\vodka\plugins\ViceNet" "\larp\bin\plugins\ViceNet" "\ViceNet" "") do if not defined VN if exist "%LARP%%%~S\ViceNet.exe" set "VN=%LARP%%%~S"
if not defined VN (echo  No ViceNet install found in "%LARP%": install ViceNet first. & pause & exit /b 1)
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0install-whisper.ps1" -ViceNetDir "%VN%" %2 %3 %4
if errorlevel 1 (echo  Whisper install failed; try the dashboard's Whisper page. & pause & exit /b 1)
if not "%~2"=="/nopause" pause
