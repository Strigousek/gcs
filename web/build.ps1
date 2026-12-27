# Builds the web version of GCS, client included, into gcsweb.exe at the root of the source tree.
#
#   web\build.ps1        builds it
#   web\build.ps1 -Run   builds it and starts the server
#
# The file has to keep its byte order mark, without which Windows PowerShell misreads the Czech texts.
param([switch]$Run)

$ErrorActionPreference = 'Stop'

# Runs a program and stops the script if it fails, which PowerShell does not do by itself.
function Invoke-Step([string]$Title, [scriptblock]$Command) {
    Write-Host "`n== $Title" -ForegroundColor Cyan
    & $Command
    if ($LASTEXITCODE -ne 0) { throw "$Title – nepovedlo se (kód $LASTEXITCODE). Podrobnosti jsou ve výpisu výše." }
}

$root = Split-Path -Parent $PSScriptRoot
$oldExperiment = $env:GOEXPERIMENT
$oldCgo = $env:CGO_ENABLED
Push-Location $root
try {
    foreach ($tool in 'go', 'node', 'npm') {
        if (-not (Get-Command $tool -ErrorAction SilentlyContinue)) {
            throw "Chybí program $tool. Nainstaluj Go (go.dev) a Node.js 22 nebo novější (nodejs.org) a otevři nové okno PowerShellu."
        }
    }
    # npm.cmd, as the execution policy may refuse npm.ps1, which plain npm would be.
    $npm = if (Get-Command 'npm.cmd' -ErrorAction SilentlyContinue) { 'npm.cmd' } else { 'npm' }

    $program = Join-Path $root "gcsweb$(go env GOEXE)"
    if (Test-Path $program) {
        # Windows does not let a running program be replaced. Better to find out before the long part.
        try { [IO.File]::Open($program, 'Open', 'ReadWrite', 'None').Dispose() }
        catch { throw "Soubor $program nejde přepsat. Nejspíš server ještě běží, zastav ho (Ctrl+C) a spusť skript znovu." }
    }

    Set-Location (Join-Path $root 'web/ui')
    Invoke-Step 'Balíčky pro webovou část' { & $npm ci --no-fund --no-audit }
    Invoke-Step 'Webová část' { & $npm run build }
    Set-Location $root
    $env:GOEXPERIMENT = 'simd'
    $env:CGO_ENABLED = '0'
    Invoke-Step 'Server' { go build -trimpath -ldflags '-s -w' -o $program ./cmd/gcsweb }
    Write-Host "`nHotovo: $program" -ForegroundColor Green

    if ($Run) {
        Write-Host 'Spouštím server, zastavíš ho přes Ctrl+C.'
        & $program
    }
}
catch {
    Write-Host "`n$($_.Exception.Message)" -ForegroundColor Red
    exit 1
}
finally {
    $env:GOEXPERIMENT = $oldExperiment
    $env:CGO_ENABLED = $oldCgo
    Pop-Location
}
