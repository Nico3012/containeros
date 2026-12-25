<#
.SYNOPSIS
    Queries official upstream release APIs and updates build/versions.env
    with the latest stable (non-alpha/beta/RC) versions of every component.
#>
$ErrorActionPreference = "Stop"

$VersionsFile = Join-Path $PSScriptRoot "versions.env"
$Headers = @{ "User-Agent" = "ContainerOS-Version-Resolver" }

function Get-GitHubLatestStableTag {
    param(
        [string]$Repo,
        [string]$PrefixPattern = '^v([0-9]+\.[0-9]+\.[0-9]+)$'
    )
    # 1. Prefer GitHub /releases/latest (excludes drafts and prereleases)
    try {
        $rel = Invoke-RestMethod -Uri "https://api.github.com/repos/$Repo/releases/latest" -Headers $Headers
        if ($rel.tag_name -and ($rel.tag_name -notmatch '(?i)(alpha|beta|rc|dev|pre)')) {
            return $rel.tag_name.Trim()
        }
    } catch {
        # Some repos (e.g. docker/cli) publish git tags instead of GitHub Releases
    }

    # 2. Fallback to /tags filtered for strict stable semver tags
    $tags = Invoke-RestMethod -Uri "https://api.github.com/repos/$Repo/tags?per_page=100" -Headers $Headers
    $stable = $tags | Where-Object { $_.name -match $PrefixPattern } | ForEach-Object {
        [PSCustomObject]@{
            Tag     = $_.name
            Version = [version]$Matches[1]
        }
    } | Sort-Object -Property Version -Descending | Select-Object -First 1

    if (-not $stable) {
        throw "Could not resolve a stable tag for $Repo"
    }
    return $stable.Tag
}

Write-Host "Resolving latest stable upstream versions..." -ForegroundColor Cyan

# 1. Linux kernel (latest stable from kernel.org/releases.json)
$kernelReleases = Invoke-RestMethod -Uri "https://www.kernel.org/releases.json" -Headers $Headers
$linuxStable = ($kernelReleases.releases | Where-Object { $_.moniker -eq "stable" } | Select-Object -First 1).version
if (-not $linuxStable) {
    $linuxStable = ($kernelReleases.releases | Where-Object { $_.moniker -eq "longterm" } | Select-Object -First 1).version
}

# 2. Go toolchain (latest stable from go.dev/dl/?mode=json)
$goReleases = Invoke-RestMethod -Uri "https://go.dev/dl/?mode=json" -Headers $Headers
$goVersion = (($goReleases | Where-Object { $_.stable -eq $true } | Select-Object -First 1).version) -replace '^go', ''

# 3. musl-libc (latest stable from Debian upstream pool)
$muslVersion = $null
try {
    $html = (Invoke-WebRequest -Uri "https://deb.debian.org/debian/pool/main/m/musl/" -Headers $Headers -UseBasicParsing).Content
    $matches = [regex]::Matches($html, 'musl_([0-9]+\.[0-9]+\.[0-9]+)\.orig\.tar\.gz')
    $muslVersion = ($matches | ForEach-Object { [version]$_.Groups[1].Value } | Sort-Object -Descending | Select-Object -First 1).ToString()
} catch {
    $muslVersion = "1.2.5"
}

# 3b. iptables (latest stable from netfilter.org)
$iptablesVersion = $null
try {
    $iptHtml = (Invoke-WebRequest -Uri "https://www.netfilter.org/projects/iptables/files/" -Headers $Headers -UseBasicParsing).Content
    $iptMatches = [regex]::Matches($iptHtml, 'iptables-([0-9]+\.[0-9]+\.[0-9]+)\.tar\.xz')
    $iptablesVersion = ($iptMatches | ForEach-Object { [version]$_.Groups[1].Value } | Sort-Object -Descending | Select-Object -First 1).ToString()
} catch {
    $iptablesVersion = "1.8.13"
}

# 4. GitHub latest stable releases / tags (strictly excluding alpha/beta/rc)
$libseccompTag = Get-GitHubLatestStableTag "seccomp/libseccomp"
$libseccompVersion = $libseccompTag -replace '^v', ''
$tiniVersion = Get-GitHubLatestStableTag "krallin/tini"
$runcVersion = Get-GitHubLatestStableTag "opencontainers/runc"
$containerdVersion = Get-GitHubLatestStableTag "containerd/containerd"
$mobyVersion = Get-GitHubLatestStableTag "moby/moby" '^(?:docker-)?v([0-9]+\.[0-9]+\.[0-9]+)$'
$dockerCliVersion = Get-GitHubLatestStableTag "docker/cli"
$dockerComposeVersion = Get-GitHubLatestStableTag "docker/compose"

$timestamp = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
$content = @"
# Auto-resolved latest stable upstream source versions ($timestamp)
# Re-run ./build/update-versions.ps1 (Windows) or ./build/update-versions.sh (Linux/macOS) to refresh.
MUSL_VERSION=$muslVersion
LIBSECCOMP_VERSION=$libseccompVersion
IPTABLES_VERSION=$iptablesVersion
TINI_VERSION=$tiniVersion
LINUX_VERSION=$linuxStable
RUNC_VERSION=$runcVersion
CONTAINERD_VERSION=$containerdVersion
MOBY_VERSION=$mobyVersion
DOCKER_CLI_VERSION=$dockerCliVersion
DOCKER_COMPOSE_VERSION=$dockerComposeVersion
GO_VERSION=$goVersion
"@

Set-Content -Path $VersionsFile -Value $content -Encoding UTF8 -NoNewline
Write-Host "Updated $VersionsFile :" -ForegroundColor Green
Write-Host $content
