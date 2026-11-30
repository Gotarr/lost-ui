# Builds a Windows release of Lost UI into dist\.
# Usage: .\scripts\release.ps1 [-Version 1.2.3]   (default: Version from FyneApp.toml)
# Needs Go, a C compiler (WinLibs GCC) and the fyne tool:
#   go install fyne.io/tools/cmd/fyne@v1.7.5
param([string]$Version)

$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)

if (-not $Version) {
    $Version = (Select-String -Path FyneApp.toml -Pattern '^\s*Version\s*=\s*"(.+)"').Matches[0].Groups[1].Value
}
$fyne = (Get-Command fyne -ErrorAction SilentlyContinue).Source
if (-not $fyne) { $fyne = Join-Path (go env GOPATH) 'bin\fyne.exe' }
if (-not (Test-Path $fyne)) { throw 'fyne tool not found: go install fyne.io/tools/cmd/fyne@v1.7.5' }

go vet ./...
if ($LASTEXITCODE) { throw 'go vet failed' }
go test ./...
if ($LASTEXITCODE) { throw 'tests failed' }

& $fyne package --os windows --release --app-version $Version
if ($LASTEXITCODE) { throw 'fyne package failed' }

New-Item -ItemType Directory -Force dist | Out-Null
$out = "dist\LostUI-$Version-windows-amd64.exe"
Move-Item -Force 'Lost UI.exe' $out
Write-Host "Built $out"
