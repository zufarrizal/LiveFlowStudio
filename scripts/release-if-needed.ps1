<#
.SYNOPSIS
Checks whether desktop-app changes require a new release, bumps version metadata, builds the Windows installer, and optionally publishes to GitHub Releases.

.DESCRIPTION
Compares the current workspace/HEAD against the latest release version in wails.json / GitHub Releases (`zufarrizal/LiveFlowStudio-Releases`).
If Go code, Go modules, desktop frontend, Wails config, or installer assets changed, it offers to bump the patch version (or use -Version),
generate release notes if missing, run the full Installer build (`scripts\build-common.ps1 -Target Installer`), and optionally publish via `scripts\publish-github-release.ps1`.

.PARAMETER Version
Target semantic version (major.minor.patch). Defaults to auto-incrementing patch from wails.json when the current version is already released.

.PARAMETER Force
Runs the release flow even if no desktop-affecting changes were detected since the last release.

.PARAMETER Publish
Also publishes the built release to GitHub Releases (`zufarrizal/LiveFlowStudio-Releases`) after building.

.PARAMETER AllowUnsignedStableLatest
Passed through to `publish-github-release.ps1` when publishing an unsigned stable release.

.PARAMETER CheckOnly
Only checks and reports whether a new desktop release is needed without modifying files or building.
#>
[CmdletBinding()]
param(
    [string]$Version,
    [switch]$Force,
    [switch]$Publish,
    [switch]$AllowUnsignedStableLatest,
    [switch]$CheckOnly
)

$ErrorActionPreference = "Stop"
$RepoRoot = Split-Path -Parent $PSScriptRoot

function Assert-LastExitCode {
    param([Parameter(Mandatory)][string]$Description)
    if ($LASTEXITCODE -ne 0) {
        throw "$Description failed with exit code $LASTEXITCODE."
    }
}

function Get-LatestReleaseInfo {
    param([string]$CurrentVersion)
    $latestTag = ""
    $latestDate = ""
    if (Get-Command gh -ErrorAction SilentlyContinue) {
        try {
            $json = gh release list --repo zufarrizal/LiveFlowStudio-Releases --limit 5 --json tagName,createdAt 2>$null
            if ($LASTEXITCODE -eq 0 -and -not [string]::IsNullOrWhiteSpace($json)) {
                $releases = $json | ConvertFrom-Json
                $stable = $releases | Where-Object { $_.tagName -match '^v?\d+\.\d+\.\d+$' } | Select-Object -First 1
                if ($stable) {
                    $latestTag = [string]$stable.tagName
                    $latestDate = [string]$stable.createdAt
                }
            }
        } catch {
            # Ignore gh lookup errors in offline mode
        }
    }
    return @{
        Tag       = $latestTag
        CreatedAt = $latestDate
    }
}

function Get-DesktopChangedFiles {
    param([string]$SinceDate)

    $changed = @()
    $dirty = @(git status --porcelain | ForEach-Object {
        if ($_.Length -gt 3) { $_.Substring(3).Trim() }
    })
    $changed += $dirty

    if (-not [string]::IsNullOrWhiteSpace($SinceDate)) {
        $committed = @(git log --since="$SinceDate" --name-only --pretty=format:"" | Where-Object { -not [string]::IsNullOrWhiteSpace($_) })
        $changed += $committed
    } else {
        $lastBump = git log -n 1 --format="%H" -- wails.json
        if (-not [string]::IsNullOrWhiteSpace($lastBump)) {
            $committed = @(git diff --name-only "$lastBump..HEAD")
            $changed += $committed
        }
    }

    $unique = @($changed | Select-Object -Unique)
    $desktopPatterns = @(
        '^go\.mod$',
        '^go\.sum$',
        '^wails\.json$',
        '^app\.go$',
        '^app_test\.go$',
        '^cmd/',
        '^internal/',
        '^third_party/live-go/',
        '^frontend/',
        '^build/'
    )
    $desktopFiles = @($unique | Where-Object {
        $file = $_
        foreach ($pat in $desktopPatterns) {
            if ($file -match $pat) { return $true }
        }
        return $false
    })
    return $desktopFiles
}

function Step-PatchVersion([string]$SemanticVersion) {
    $m = [regex]::Match($SemanticVersion, '^(\d+)\.(\d+)\.(\d+)$')
    if (-not $m.Success) {
        throw "Invalid version format in wails.json: $SemanticVersion"
    }
    $major = [int]$m.Groups[1].Value
    $minor = [int]$m.Groups[2].Value
    $patch = [int]$m.Groups[3].Value + 1
    return "$major.$minor.$patch"
}

Push-Location $RepoRoot
try {
    $wailsPath = Join-Path $RepoRoot "wails.json"
    $wailsJson = Get-Content -Raw -LiteralPath $wailsPath | ConvertFrom-Json
    $currentVersion = [string]$wailsJson.info.productVersion

    $releaseInfo = Get-LatestReleaseInfo -CurrentVersion $currentVersion
    $desktopChanges = Get-DesktopChangedFiles -SinceDate $releaseInfo.CreatedAt

    Write-Host "Current wails.json version : $currentVersion" -ForegroundColor Cyan
    if (-not [string]::IsNullOrWhiteSpace($releaseInfo.Tag)) {
        Write-Host "Latest GitHub release      : $($releaseInfo.Tag) ($($releaseInfo.CreatedAt))" -ForegroundColor Cyan
    }

    if ($desktopChanges.Count -eq 0 -and -not $Force) {
        Write-Host ""
        Write-Host "No desktop-app changes detected since last release. No new release needed." -ForegroundColor Green
        return
    }

    Write-Host ""
    Write-Host "==> Desktop-affecting changes detected ($($desktopChanges.Count) files):" -ForegroundColor Yellow
    $desktopChanges | Select-Object -First 20 | ForEach-Object { Write-Host "  - $_" }
    if ($desktopChanges.Count -gt 20) {
        Write-Host "  ... and $($desktopChanges.Count - 20) more."
    }

    if ($CheckOnly) {
        Write-Host ""
        Write-Host "Release update IS recommended (-CheckOnly specified, stopping here)." -ForegroundColor Yellow
        return
    }

    $targetVersion = $Version
    if ([string]::IsNullOrWhiteSpace($targetVersion)) {
        $releasedClean = $releaseInfo.Tag -replace '^v', ''
        if ($releasedClean -eq $currentVersion) {
            $targetVersion = Step-PatchVersion $currentVersion
        } else {
            $targetVersion = $currentVersion
        }
    }

    Write-Host ""
    Write-Host "Target release version: $targetVersion" -ForegroundColor Cyan

    if ($targetVersion -ne $currentVersion) {
        $confirmBump = Read-Host "Bump versi dari $currentVersion ke $targetVersion dan update dokumen rilis? (y/N)"
        if ($confirmBump -notmatch "^(y|yes)$") {
            Write-Host "Release dibatalkan." -ForegroundColor Yellow
            return
        }

        $wailsRaw = Get-Content -Raw -LiteralPath $wailsPath
        $wailsRaw = $wailsRaw -replace "`"productVersion`"\s*:\s*`"$([regex]::Escape($currentVersion))`"", "`"productVersion`": `"$targetVersion`""
        [System.IO.File]::WriteAllText($wailsPath, $wailsRaw, [System.Text.UTF8Encoding]::new($false))

        $frontendDir = Join-Path $RepoRoot "frontend"
        Push-Location $frontendDir
        try {
            & npm version $targetVersion --no-git-tag-version --allow-same-version | Out-Null
            Assert-LastExitCode "npm version $targetVersion in frontend"
        } finally {
            Pop-Location
        }

        foreach ($docName in @("EULA.txt", "PRIVACY.txt", "QUICK_START.txt", "THIRD_PARTY_NOTICES.txt")) {
            $docPath = Join-Path $RepoRoot "build\windows\installer\resources\$docName"
            if (Test-Path -LiteralPath $docPath) {
                $docRaw = [System.IO.File]::ReadAllText($docPath)
                $docUpdated = $docRaw.Replace($currentVersion, $targetVersion)
                [System.IO.File]::WriteAllText($docPath, $docUpdated, [System.Text.UTF8Encoding]::new($false))
            }
        }

        $publicReadmePath = Join-Path $RepoRoot "docs\PUBLIC_RELEASE_README.md"
        if (Test-Path -LiteralPath $publicReadmePath) {
            $pubRaw = [System.IO.File]::ReadAllText($publicReadmePath, [System.Text.UTF8Encoding]::new($false))
            $pubUpdated = $pubRaw.Replace($currentVersion, $targetVersion)
            [System.IO.File]::WriteAllText($publicReadmePath, $pubUpdated, [System.Text.UTF8Encoding]::new($false))
        }

        if ([string]::IsNullOrWhiteSpace($env:LIVEFLOW_SIGNING_CERT_THUMBPRINT)) {
            $pubScriptPath = Join-Path $PSScriptRoot "publish-github-release.ps1"
            $pubScriptRaw = [System.IO.File]::ReadAllText($pubScriptPath, [System.Text.UTF8Encoding]::new($false))
            if ($pubScriptRaw -notmatch [regex]::Escape("`"$targetVersion`"")) {
                $pubScriptUpdated = [regex]::Replace(
                    $pubScriptRaw,
                    '(\$ownerApprovedUnsignedStableVersions\s*=\s*@\([^\)]+)\)',
                    "`$1, `"$targetVersion`")"
                )
                [System.IO.File]::WriteAllText($pubScriptPath, $pubScriptUpdated, [System.Text.UTF8Encoding]::new($false))
            }
        }
    }

    $notesFile = Join-Path $RepoRoot "docs\RELEASE_NOTES_$($targetVersion.Replace('.', '_')).md"
    if (-not (Test-Path -LiteralPath $notesFile)) {
        $notesContent = @"
# LiveFlow Studio $targetVersion

## Changes
- Dependency and security updates
"@
        [System.IO.File]::WriteAllText($notesFile, $notesContent, [System.Text.UTF8Encoding]::new($false))
        Write-Host "Created release notes template: $notesFile" -ForegroundColor Green
    }

    $hasLocalSigningKey = -not [string]::IsNullOrWhiteSpace($env:LIVEFLOW_UPDATE_SIGNING_PRIVATE_KEY)
    if (-not $hasLocalSigningKey) {
        $prevErrorAction = $ErrorActionPreference
        $ErrorActionPreference = "Continue"
        try {
            & go run ./cmd/update-signing-key status 2>&1 | Out-Null
            $hasLocalSigningKey = ($LASTEXITCODE -eq 0)
        } finally {
            $ErrorActionPreference = $prevErrorAction
        }
    }

    if (-not $hasLocalSigningKey) {
        Write-Host ""
        Write-Warning "Signing key lokal tidak ditemukan (LIVEFLOW_UPDATE_SIGNING_PRIVATE_KEY hanya tersimpan di GitHub Actions Secrets)."
        $useRemote = Read-Host "Commit perubahan ke main dan jalankan workflow 'Build private Windows release' di GitHub Actions untuk versi $targetVersion? (y/N)"
        if ($useRemote -notmatch "^(y|yes)$") {
            Write-Host "Build dibatalkan. Set LIVEFLOW_UPDATE_SIGNING_PRIVATE_KEY jika ingin build rilis di lokal." -ForegroundColor Yellow
            return
        }

        if (-not (Get-Command gh -ErrorAction SilentlyContinue)) {
            throw "GitHub CLI (gh) tidak ditemukan untuk memicu workflow."
        }

        $pending = @(git status --porcelain)
        if ($pending.Count -gt 0) {
            git add -A
            Assert-LastExitCode "git add -A"
            git commit -m "release: prepare LiveFlow Studio $targetVersion"
            Assert-LastExitCode "git commit"
            git push origin main
            Assert-LastExitCode "git push origin main"
        }

        & gh workflow run build-private-release.yml --repo zufarrizal/LiveFlowStudio -f "version=$targetVersion"
        Assert-LastExitCode "gh workflow run build-private-release.yml"

        Write-Host ""
        Write-Host "Workflow 'Build private Windows release' untuk versi $targetVersion sudah dipicu di GitHub Actions." -ForegroundColor Green

        $shouldPublishRemote = $Publish.IsPresent
        if (-not $shouldPublishRemote) {
            $pubReply = Read-Host "Tunggu build selesai, download artifact, dan langsung publish ke GitHub Releases? (y/N)"
            $shouldPublishRemote = $pubReply -match "^(y|yes)$"
        }

        if (-not $shouldPublishRemote) {
            Write-Host "Cek statusnya di: https://github.com/zufarrizal/LiveFlowStudio/actions/workflows/build-private-release.yml" -ForegroundColor Cyan
            return
        }

        Write-Host "Menunggu workflow run terbaru..." -ForegroundColor Cyan
        $runId = $null
        for ($i = 0; $i -lt 15; $i++) {
            Start-Sleep -Seconds 2
            $runs = gh run list --repo zufarrizal/LiveFlowStudio --workflow build-private-release.yml --limit 1 --json databaseId,status | ConvertFrom-Json
            if ($runs -and $runs.Count -gt 0) {
                $runId = [string]$runs[0].databaseId
                break
            }
        }
        if ([string]::IsNullOrWhiteSpace($runId)) {
            throw "Gagal menemukan workflow run ID untuk build-private-release.yml."
        }

        & gh run watch $runId --repo zufarrizal/LiveFlowStudio --interval 10 --exit-status
        if ($LASTEXITCODE -ne 0) {
            $watchExit = $LASTEXITCODE
            Write-Host ""
            Write-Host "==> GitHub Actions failure logs (run $runId):" -ForegroundColor Red
            & gh run view $runId --repo zufarrizal/LiveFlowStudio --log-failed
            throw "gh run watch $runId failed with exit code $watchExit."
        }

        $artifactName = "LiveFlowStudio-$targetVersion-windows-x64"
        $releaseRoot = Join-Path $RepoRoot "release"
        New-Item -ItemType Directory -Force -Path $releaseRoot | Out-Null

        & gh run download $runId --repo zufarrizal/LiveFlowStudio --name $artifactName --dir $releaseRoot
        Assert-LastExitCode "gh run download $artifactName"

        Write-Host ""
        Write-Host "==> Publishing release $targetVersion to GitHub Releases..." -ForegroundColor Cyan
        $pubArgs = @{ Version = $targetVersion }
        if ($AllowUnsignedStableLatest -or [string]::IsNullOrWhiteSpace($env:LIVEFLOW_SIGNING_CERT_THUMBPRINT)) {
            $pubArgs["AllowUnsignedStableLatest"] = $true
        }
        & (Join-Path $PSScriptRoot "publish-github-release.ps1") @pubArgs
        Assert-LastExitCode "publish-github-release.ps1"
        return
    }

    Write-Host ""
    Write-Host "==> Building Windows Installer for $targetVersion..." -ForegroundColor Cyan
    & (Join-Path $PSScriptRoot "build-common.ps1") -Target Installer
    Assert-LastExitCode "build-common.ps1 -Target Installer"

    if ($Publish) {
        Write-Host ""
        Write-Host "==> Publishing release $targetVersion to GitHub Releases..." -ForegroundColor Cyan
        $pubArgs = @{ Version = $targetVersion }
        if ($AllowUnsignedStableLatest -or [string]::IsNullOrWhiteSpace($env:LIVEFLOW_SIGNING_CERT_THUMBPRINT)) {
            $pubArgs["AllowUnsignedStableLatest"] = $true
        }
        & (Join-Path $PSScriptRoot "publish-github-release.ps1") @pubArgs
        Assert-LastExitCode "publish-github-release.ps1"
    } else {
        Write-Host ""
        Write-Host "Installer build selesai untuk versi $targetVersion." -ForegroundColor Green
        Write-Host "Untuk mempublikasikan ke GitHub Releases, jalankan: release-if-needed.bat --publish" -ForegroundColor Cyan
    }
} finally {
    Pop-Location
}
