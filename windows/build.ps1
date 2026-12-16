$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath (Split-Path -Parent $PSScriptRoot)
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
New-Item -ItemType Directory -Force -Path windows/.build | Out-Null
go build -trimpath -ldflags '-s -w -H=windowsgui' -o windows/.build/PhoneMic.exe .
if ($LASTEXITCODE -ne 0) { throw 'Windows build failed' }
python scripts/package.py windows
if ($LASTEXITCODE -ne 0) { throw 'Windows packaging failed' }
