# Read-only environment diagnostics. Does not install or modify software.
$ErrorActionPreference = 'Continue'
Write-Host "Awesome Memories workstation check" -ForegroundColor Cyan
Write-Host "Workspace: $((Get-Location).Path)"

function Test-CommandVersion([string]$Name, [string[]]$Arguments) {
    $cmd = Get-Command $Name -ErrorAction SilentlyContinue
    if (-not $cmd) { Write-Warning "$Name not found"; return }
    Write-Host "`n[$Name] $($cmd.Source)" -ForegroundColor Green
    & $Name @Arguments
    if ($LASTEXITCODE -ne 0) { Write-Warning "$Name returned exit code $LASTEXITCODE" }
}

Test-CommandVersion 'git' @('--version')
Test-CommandVersion 'docker' @('version')
Test-CommandVersion 'docker' @('compose','version')
Test-CommandVersion 'wsl' @('--status')
Test-CommandVersion 'wsl' @('--list','--verbose')

Write-Host "`n[Workspace]" -ForegroundColor Green
$expected = 'C:\projects\Awesome Memories'
if (Test-Path -LiteralPath $expected) {
    Write-Host "Found: $expected"
} else {
    Write-Warning "Workspace directory not found: $expected"
}

Write-Host "`nDiagnostics complete. No software was installed and no configuration was changed." -ForegroundColor Cyan
