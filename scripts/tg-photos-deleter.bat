@echo off
setlocal
pushd "%~dp0" || exit /b 1
"%~dp0tg-photos-deleter.exe" %*
set "result=%errorlevel%"
popd
exit /b %result%
