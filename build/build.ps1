<#
.SYNOPSIS
    Builds ContainerOS from source and outputs out/containeros.iso.
.PARAMETER UpdateVersions
    Refreshes build/versions.env with the latest stable upstream releases before building.
#>
param(
    [switch]$UpdateVersions
)

$ErrorActionPreference = "Stop"

$RepoRoot = Resolve-Path (Join-Path $PSScriptRoot "..")
$VersionsFile = Join-Path $PSScriptRoot "versions.env"
$OutDir = Join-Path $RepoRoot "out"
$TerminalTar = Join-Path $PSScriptRoot "terminal-image.tar"

if ($UpdateVersions) {
    & (Join-Path $PSScriptRoot "update-versions.ps1")
}

if (-not (Test-Path $OutDir)) {
    New-Item -ItemType Directory -Path $OutDir | Out-Null
}

$BuildArgs = @()
Get-Content $VersionsFile | ForEach-Object {
    $line = $_.Trim()
    if ($line -and -not $line.StartsWith("#")) {
        $BuildArgs += "--build-arg"
        $BuildArgs += $line
    }
}

$env:DOCKER_BUILDKIT = "1"

Push-Location $RepoRoot
try {
    Write-Host "Prebuilding offline containeros-terminal:prebuilt image..." -ForegroundColor Cyan
    & docker build --platform linux/amd64 -t containeros-terminal:prebuilt -f internal/workload/Dockerfile @BuildArgs internal/workload
    if ($LASTEXITCODE -ne 0) {
        throw "Failed to build containeros-terminal image (exit code $LASTEXITCODE)"
    }
    & docker save containeros-terminal:prebuilt -o $TerminalTar
    if ($LASTEXITCODE -ne 0) {
        throw "Failed to save containeros-terminal image tar (exit code $LASTEXITCODE)"
    }

    Write-Host "Building ContainerOS ISO from source..." -ForegroundColor Cyan
    & docker build `
        --target export `
        --output "type=local,dest=$OutDir" `
        -f build/Dockerfile `
        @BuildArgs `
        .
    if ($LASTEXITCODE -ne 0) {
        throw "Docker build failed with exit code $LASTEXITCODE"
    }
    $IsoPath = Join-Path $OutDir "containeros.iso"
    Write-Host "Build complete: $IsoPath" -ForegroundColor Green
    Get-Item $IsoPath | Select-Object Name, Length, LastWriteTime
}
finally {
    if (Test-Path $TerminalTar) {
        Remove-Item -Force $TerminalTar -ErrorAction SilentlyContinue
    }
    Pop-Location
}
