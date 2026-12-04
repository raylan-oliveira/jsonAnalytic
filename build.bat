@echo off
rem Build jsonAnalytic for Windows, Linux and macOS into .\dist
rem Usage: build.bat          (all platforms)
rem        build.bat local    (only ja.exe in this folder)
setlocal
set FLAGS=-trimpath -ldflags "-s -w"

if "%1"=="local" (
    go build %FLAGS% -o ja.exe . || exit /b 1
    echo built ja.exe
    exit /b 0
)

go vet . || exit /b 1
go test . || exit /b 1

if not exist dist mkdir dist
set CGO_ENABLED=0

set GOOS=windows& set GOARCH=amd64
go build %FLAGS% -o dist\ja-windows-amd64.exe . || exit /b 1
set GOOS=windows& set GOARCH=arm64
go build %FLAGS% -o dist\ja-windows-arm64.exe . || exit /b 1
set GOOS=linux& set GOARCH=amd64
go build %FLAGS% -o dist\ja-linux-amd64 . || exit /b 1
set GOOS=linux& set GOARCH=arm64
go build %FLAGS% -o dist\ja-linux-arm64 . || exit /b 1
set GOOS=darwin& set GOARCH=amd64
go build %FLAGS% -o dist\ja-macos-amd64 . || exit /b 1
set GOOS=darwin& set GOARCH=arm64
go build %FLAGS% -o dist\ja-macos-arm64 . || exit /b 1

copy /y dist\ja-windows-amd64.exe ja.exe >nul
echo.
dir /b dist
