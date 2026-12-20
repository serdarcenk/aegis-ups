# AEGIS Windows derleme betiği
$ErrorActionPreference = "Stop"
go mod tidy
$env:GOOS = "windows"; $env:GOARCH = "amd64"
go build -trimpath -ldflags "-s -w -H=windowsgui" -o AEGIS.exe .
Write-Host "AEGIS.exe hazır."
