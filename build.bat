@echo off
setlocal

echo Building Windows executable (main.exe)...
go build -o main.exe
if %ERRORLEVEL% NEQ 0 (
  echo Windows build failed with exit code %ERRORLEVEL%
  endlocal
  exit /b %ERRORLEVEL%
)

echo Building Linux executable (main-linux) via cross-compile...
set GOOS=linux
set GOARCH=amd64
set CGO_ENABLED=0
go build -o main-linux
if %ERRORLEVEL% NEQ 0 (
  echo Linux build failed with exit code %ERRORLEVEL%
  endlocal
  exit /b %ERRORLEVEL%
)

echo Build completed: main.exe and main-linux
endlocal
exit /b 0
