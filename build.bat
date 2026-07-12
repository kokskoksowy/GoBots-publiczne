@echo off
setlocal

echo Building Windows binary...
go build -o main.exe .\main.go
if errorlevel 1 goto :error

echo Building Linux binary...
set "GOOS=linux"
set "GOARCH=amd64"
go build -o main-linux .\main.go
if errorlevel 1 goto :error

echo Build complete.
exit /b 0

:error
echo Build failed.
exit /b 1
