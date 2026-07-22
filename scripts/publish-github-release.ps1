[CmdletBinding()]
param(
    [string]$Version,
    [string]$Repository = "zufarrizal/LiveFlowStudio-Releases",
    [string]$NotesFile
)

$ErrorActionPreference = "Stop"
$workspace = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$config = Get-Content -Raw -LiteralPath (Join-Path $workspace "wails.json") | ConvertFrom-Json
if ([string]::IsNullOrWhiteSpace($Version)) {
    $Version = [string]$config.info.productVersion
}
if ($config.info.productVersion -ne $Version) {
    throw "Version mismatch: wails.json=$($config.info.productVersion), requested=$Version"
}
if ([string]::IsNullOrWhiteSpace($NotesFile)) {
    $NotesFile = Join-Path $workspace "docs\RELEASE_NOTES_$($Version.Replace('.', '_')).md"
}

$releaseDirectory = Join-Path $workspace "release\LiveFlowStudio-$Version"
$assets = @(
    (Join-Path $releaseDirectory "LiveFlowStudio-Setup-$Version-x64.exe"),
    (Join-Path $releaseDirectory "release-manifest.json"),
    (Join-Path $releaseDirectory "SHA256SUMS.txt"),
    (Join-Path $workspace "release\LiveFlowStudio-$Version-windows-x64.zip")
)
foreach ($asset in $assets) {
    if (-not (Test-Path -LiteralPath $asset)) {
        throw "Release asset tidak ditemukan: $asset. Jalankan build-installer.bat lebih dulu."
    }
}
if (-not (Test-Path -LiteralPath $NotesFile)) {
    throw "Release notes tidak ditemukan: $NotesFile"
}
if (-not (Get-Command gh.exe -ErrorAction SilentlyContinue)) {
    throw "GitHub CLI tidak ditemukan. Install dengan: winget install GitHub.cli"
}

& gh auth status | Out-Host
if ($LASTEXITCODE -ne 0) { throw "GitHub CLI belum login" }
& gh repo view $Repository --json name,visibility | Out-Null
if ($LASTEXITCODE -ne 0) { throw "Repository release tidak dapat diakses: $Repository" }

$tag = "v$Version"
$previousErrorPreference = $ErrorActionPreference
$ErrorActionPreference = "Continue"
& gh release view $tag --repo $Repository 2>$null | Out-Null
$releaseExists = $LASTEXITCODE -eq 0
$ErrorActionPreference = $previousErrorPreference
if ($releaseExists) {
    throw "Release $tag sudah ada di $Repository. Naikkan versi; jangan menimpa installer yang sudah diterbitkan."
}

& gh release create $tag @assets --repo $Repository --title "LiveFlow Studio $Version" --notes-file $NotesFile --latest
if ($LASTEXITCODE -ne 0) { throw "GitHub Release gagal dibuat" }

Write-Host "[SUCCESS] Release publik tersedia:" -ForegroundColor Green
Write-Host "https://github.com/$Repository/releases/tag/$tag"
