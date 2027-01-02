@echo off
setlocal
cd /d "%~dp0"
go test ./... || goto failed
go build -trimpath -ldflags="-s -w" -o wapi-web.exe ./cmd/wapi || goto failed
echo Open http://127.0.0.1:8080 in Chrome and in a private window.
echo Only use disposable test accounts. Ctrl+C stops the workspace. Test data remains in local\web.db.
wapi-web.exe web
if errorlevel 1 goto failed
exit /b 0
:failed
echo Check Go 1.24+ is installed and the test port is free.
pause
exit /b 1
