# Gets the latest changes and builds the web version of GCS, client included, at the root of the source tree: GCS.exe is
# the application with a window of its own, gcsweb.exe just the server.
#
#   web\build.ps1           gets the changes and builds it
#   web\build.ps1 -Run      also starts the application
#   web\build.ps1 -NoPull   builds what is there, without getting the changes
#
# The file has to keep its byte order mark, without which Windows PowerShell misreads the Czech texts.
param([switch]$Run, [switch]$NoPull)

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
    $tools = @('go', 'node', 'npm')
    if (-not $NoPull) { $tools += 'git' }
    foreach ($tool in $tools) {
        if (-not (Get-Command $tool -ErrorAction SilentlyContinue)) {
            throw "Chybí program $tool. Nainstaluj Go (go.dev), Node.js 22 nebo novější (nodejs.org) a Git (git-scm.com) a otevři nové okno PowerShellu."
        }
    }
    # npm.cmd, as the execution policy may refuse npm.ps1, which plain npm would be.
    $npm = if (Get-Command 'npm.cmd' -ErrorAction SilentlyContinue) { 'npm.cmd' } else { 'npm' }

    $onWindows = (go env GOOS) -eq 'windows'
    $server = Join-Path $root "gcsweb$(go env GOEXE)"
    $app = Join-Path $root 'GCS.exe'
    # The desktop version is built under the same name, as Windows does not tell gcs.exe and GCS.exe apart.
    if ($onWindows -and (Test-Path $app) -and (Get-Item $app).VersionInfo.ProductName -ne 'GCS Web') {
        throw "Soubor $app není webová verze, nejspíš je to desktopové GCS. Přejmenuj ho nebo přesuň a spusť skript znovu."
    }
    foreach ($program in $server, $app) {
        if (Test-Path $program) {
            # Windows does not let a running program be replaced. Better to find out before the long part.
            try { [IO.File]::Open($program, 'Open', 'ReadWrite', 'None').Dispose() }
            catch { throw "Soubor $program nejde přepsat. Nejspíš ještě běží (GCS najdeš i u hodin), ukonči ho a spusť skript znovu." }
        }
    }

    # Only moves forward, so that it never merges or touches changes made here.
    if (-not $NoPull) { Invoke-Step 'Nové změny z GitHubu' { git pull --ff-only } }

    Set-Location (Join-Path $root 'web/ui')
    Invoke-Step 'Balíčky pro webovou část' { & $npm ci --no-fund --no-audit }
    Invoke-Step 'Webová část' { & $npm run build }
    Set-Location $root
    $env:GOEXPERIMENT = 'simd'
    $env:CGO_ENABLED = '0'
    Invoke-Step 'Server' { go build -trimpath -ldflags '-s -w' -o $server ./cmd/gcsweb }
    if ($onWindows) {
        # Without windowsgui, a console would open along with the window.
        Invoke-Step 'Aplikace s oknem' { go build -trimpath -ldflags '-s -w -H windowsgui' -o $app ./cmd/gcsapp }
        Write-Host "`nHotovo: $app" -ForegroundColor Green
        if ($Run) { Start-Process $app }
    }
    else {
        Write-Host "`nHotovo: $server" -ForegroundColor Green
        if ($Run) { & $server }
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
