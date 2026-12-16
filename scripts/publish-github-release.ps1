[CmdletBinding()]
param(
    [string]$Version,
    [string]$Repository = "zufarrizal/LiveFlowStudio-Releases",
    [string]$NotesFile,
    [switch]$ManualBootstrapPrerelease,
    [switch]$AllowUnsignedBootstrapLatest,
    [switch]$AllowUnsignedStableLatest
)

$ErrorActionPreference = "Stop"
$workspace = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
[Environment]::SetEnvironmentVariable("LIVEFLOW_UPDATE_SIGNING_PRIVATE_KEY", $null, "Process")
$config = Get-Content -Raw -LiteralPath (Join-Path $workspace "wails.json") | ConvertFrom-Json
if ([string]::IsNullOrWhiteSpace($Version)) {
    $Version = [string]$config.info.productVersion
}
if ($config.info.productVersion -ne $Version) {
    throw "Version mismatch: wails.json=$($config.info.productVersion), requested=$Version"
}
if (@($ManualBootstrapPrerelease, $AllowUnsignedBootstrapLatest, $AllowUnsignedStableLatest).Where({ $_ }).Count -gt 1) {
    throw "ManualBootstrapPrerelease, AllowUnsignedBootstrapLatest, and AllowUnsignedStableLatest cannot be combined."
}
if ($AllowUnsignedBootstrapLatest -and $Version -cne "1.3.0") {
    throw "AllowUnsignedBootstrapLatest is a one-time owner-approved exception for version 1.3.0 only."
}
$ownerApprovedUnsignedStableVersions = @("1.3.2", "1.4.0", "1.4.1", "1.4.2", "1.5.0", "1.5.1", "1.5.2", "1.5.3")
if ($AllowUnsignedStableLatest -and $Version -cnotin $ownerApprovedUnsignedStableVersions) {
    throw "AllowUnsignedStableLatest is limited to explicitly owner-approved versions: $($ownerApprovedUnsignedStableVersions -join ', ')."
}
if ([string]::IsNullOrWhiteSpace($NotesFile)) {
    $NotesFile = Join-Path $workspace "docs\RELEASE_NOTES_$($Version.Replace('.', '_')).md"
}

function Get-ReleaseSequence([string]$SemanticVersion) {
    $match = [regex]::Match($SemanticVersion, '^(\d+)\.(\d+)\.(\d+)$')
    if (-not $match.Success) {
        throw "Release version must use numeric major.minor.patch: $SemanticVersion"
    }
    $major = [long]$match.Groups[1].Value
    $minor = [long]$match.Groups[2].Value
    $patch = [long]$match.Groups[3].Value
    foreach ($component in @($major, $minor, $patch)) {
        if ($component -gt 999) {
            throw "Release version components must be between 0 and 999: $SemanticVersion"
        }
    }
    $sequence = ($major * 1000000L) + ($minor * 1000L) + $patch
    if ($sequence -le 0) { throw "Release version must be greater than 0.0.0" }
    return $sequence
}

$releaseDirectory = Join-Path $workspace "release\LiveFlowStudio-$Version"
$installerPath = Join-Path $releaseDirectory "LiveFlowStudio-Setup-$Version-x64.exe"
$manifestPath = Join-Path $releaseDirectory "release-manifest.json"
$manifestSignaturePath = Join-Path $releaseDirectory "release-manifest-signatures.json"
$checksumPath = Join-Path $releaseDirectory "SHA256SUMS.txt"
$portablePath = Join-Path $workspace "release\LiveFlowStudio-$Version-windows-x64.zip"
$assets = @(
    $installerPath,
    $manifestPath,
    $manifestSignaturePath,
    $checksumPath,
    $portablePath
)
foreach ($asset in $assets) {
    if (-not (Test-Path -LiteralPath $asset)) {
        throw "Release asset tidak ditemukan: $asset. Jalankan build-installer.bat lebih dulu."
    }
}

$manifestBytes = [System.IO.File]::ReadAllBytes($manifestPath)
if ($manifestBytes.Length -ge 3 -and $manifestBytes[0] -eq 0xef -and $manifestBytes[1] -eq 0xbb -and $manifestBytes[2] -eq 0xbf) {
    throw "Release manifest harus berupa UTF-8 tanpa BOM."
}
try {
    $strictUTF8 = New-Object System.Text.UTF8Encoding($false, $true)
    $manifestJSON = $strictUTF8.GetString($manifestBytes)
} catch {
    throw "Release manifest bukan UTF-8 yang valid."
}
$manifest = $manifestJSON | ConvertFrom-Json
$requiredManifestFields = @(
    "schemaVersion", "product", "channel", "version", "sequence", "platform",
    "architecture", "installer", "installerSize", "sha256", "portable", "portableSize",
    "portableSha256", "authenticodeSigned", "builtAtUtc"
)
$manifestFields = @($manifest.PSObject.Properties.Name)
if ($manifestFields.Count -ne $requiredManifestFields.Count -or
    @($requiredManifestFields | Where-Object { $_ -notin $manifestFields }).Count -ne 0) {
    throw "Release manifest schema v1 harus flat dan hanya berisi field yang didukung."
}
$installerFile = Get-Item -LiteralPath $installerPath
$installerHash = (Get-FileHash -Algorithm SHA256 -LiteralPath $installerPath).Hash.ToLowerInvariant()
$portableHash = (Get-FileHash -Algorithm SHA256 -LiteralPath $portablePath).Hash.ToLowerInvariant()
$expectedSequence = Get-ReleaseSequence $Version
if ([int]$manifest.schemaVersion -ne 1 -or
    [string]$manifest.product -cne "LiveFlow Studio" -or
    [string]$manifest.channel -cne "stable" -or
    [string]$manifest.version -cne $Version -or
    [long]$manifest.sequence -ne $expectedSequence -or
    [string]$manifest.platform -cne "windows" -or
    [string]$manifest.architecture -cne "amd64" -or
    [string]$manifest.installer -cne $installerFile.Name -or
    [long]$manifest.installerSize -ne [long]$installerFile.Length -or
    [string]$manifest.sha256 -cne $installerHash -or
    [string]$manifest.portable -cne [System.IO.Path]::GetFileName($portablePath) -or
    [long]$manifest.portableSize -ne [long](Get-Item -LiteralPath $portablePath).Length -or
    [string]$manifest.portableSha256 -cne $portableHash -or
    $manifest.authenticodeSigned -isnot [bool] -or
    [string]::IsNullOrWhiteSpace([string]$manifest.builtAtUtc)) {
    throw "Release manifest tidak sesuai dengan versi atau installer final. Build ulang release."
}
$builtAt = [DateTimeOffset]::MinValue
if (-not [DateTimeOffset]::TryParse([string]$manifest.builtAtUtc, [ref]$builtAt)) {
    throw "Release manifest memiliki builtAtUtc yang tidak valid."
}
if ($builtAt.Offset -ne [TimeSpan]::Zero) {
    throw "Release manifest builtAtUtc harus menggunakan UTC."
}

$checksumLines = @(Get-Content -LiteralPath $checksumPath | Where-Object { -not [string]::IsNullOrWhiteSpace($_) })
$expectedChecksumLines = @(
    "$installerHash  $($installerFile.Name)"
    "$portableHash  $([System.IO.Path]::GetFileName($portablePath))"
)
if ($checksumLines.Count -ne $expectedChecksumLines.Count) {
    throw "SHA256SUMS.txt tidak memiliki tepat dua checksum release."
}
for ($index = 0; $index -lt $expectedChecksumLines.Count; $index++) {
    if ($checksumLines[$index].Trim() -cne $expectedChecksumLines[$index]) {
        throw "SHA256SUMS.txt tidak cocok dengan asset final. Build ulang release."
    }
}

Push-Location $workspace
try {
    & go run .\cmd\update-signing-key verify --manifest $manifestPath --signature $manifestSignaturePath
    if ($LASTEXITCODE -ne 0) { throw "Release manifest signature verification gagal" }
} finally {
    Pop-Location
}
if ([bool]$manifest.authenticodeSigned) {
    & (Join-Path $workspace "scripts\sign-windows.ps1") -FilePath $installerPath -VerifyOnly
    if ($LASTEXITCODE -ne 0) { throw "Authenticode installer verification gagal" }
} elseif ($AllowUnsignedBootstrapLatest) {
    Write-Warning "Owner-approved one-time unsigned bootstrap: publishing 1.3.0 as Latest. Legacy 1.2.1 clients cannot authenticate this transition with Ed25519."
} elseif ($AllowUnsignedStableLatest) {
    Write-Warning "Owner-approved unsigned stable release: publishing $Version as Latest after mandatory Ed25519 manifest and checksum verification."
} elseif (-not $ManualBootstrapPrerelease) {
    throw "Stable latest release tanpa Authenticode memerlukan persetujuan eksplisit owner dan -AllowUnsignedStableLatest, atau gunakan -ManualBootstrapPrerelease."
}
if (-not (Test-Path -LiteralPath $NotesFile)) {
    throw "Release notes tidak ditemukan: $NotesFile"
}
$publicReadmeFile = Join-Path $workspace "docs\PUBLIC_RELEASE_README.md"
if (-not (Test-Path -LiteralPath $publicReadmeFile)) {
    throw "Template README publik tidak ditemukan: $publicReadmeFile"
}
$publicReadme = [System.IO.File]::ReadAllText($publicReadmeFile, [System.Text.Encoding]::UTF8)
if ($publicReadme -notmatch [regex]::Escape("Versi $Version")) {
    throw "README publik belum diperbarui untuk versi $Version"
}
if (-not (Get-Command gh.exe -ErrorAction SilentlyContinue)) {
    throw "GitHub CLI tidak ditemukan. Install dengan: winget install GitHub.cli"
}

& gh auth status | Out-Host
if ($LASTEXITCODE -ne 0) { throw "GitHub CLI belum login" }
& gh repo view $Repository --json name,visibility | Out-Null
if ($LASTEXITCODE -ne 0) { throw "Repository release tidak dapat diakses: $Repository" }

$sourceStatus = @(git -C $workspace status --porcelain)
if ($LASTEXITCODE -ne 0 -or $sourceStatus.Count -ne 0) {
    throw "Source worktree harus bersih sebelum publish agar artefak terikat pada commit yang reproducible."
}
$sourceBranch = (& git -C $workspace branch --show-current).Trim()
$sourceHead = (& git -C $workspace rev-parse HEAD).Trim()
$remoteLine = & git -C $workspace ls-remote origin refs/heads/main
if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace([string]$remoteLine)) {
    throw "Remote source origin/main tidak dapat diverifikasi."
}
$remoteHead = ([string]$remoteLine -split '\s+')[0]
if ($sourceBranch -cne "main" -or $sourceHead -cne $remoteHead) {
    throw "Publish wajib dijalankan dari main yang sudah sama dengan origin/main. local=$sourceHead remote=$remoteHead"
}

$tag = "v$Version"
$previousErrorPreference = $ErrorActionPreference
$ErrorActionPreference = "Continue"
& gh release view $tag --repo $Repository 2>$null | Out-Null
$releaseExists = $LASTEXITCODE -eq 0
$ErrorActionPreference = $previousErrorPreference
if ($releaseExists) {
    throw "Release $tag sudah ada di $Repository. Naikkan versi; jangan menimpa installer yang sudah diterbitkan."
}

$readmeResponse = & gh api "repos/$Repository/contents/README.md" | ConvertFrom-Json
if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace([string]$readmeResponse.sha)) {
    throw "README repository publik tidak dapat dibaca"
}
$readmeBytes = [System.Text.Encoding]::UTF8.GetBytes($publicReadme)
$readmeBase64 = [Convert]::ToBase64String($readmeBytes)
$previousReadmeBase64 = ([string]$readmeResponse.content).Replace("`r", "").Replace("`n", "")
$draftCreated = $false
$readmeUpdated = $false
$updatedReadmeSHA = ""
try {
    $draftMode = if ($ManualBootstrapPrerelease) { "--prerelease" } else { "--latest=false" }
    & gh release create $tag @assets --repo $Repository --title "LiveFlow Studio $Version" --notes-file $NotesFile --target main --draft $draftMode
    if ($LASTEXITCODE -ne 0) { throw "Draft GitHub Release gagal dibuat" }
    $draftCreated = $true

    $updatedReadme = & gh api "repos/$Repository/contents/README.md" --method PUT `
        --raw-field "message=docs: update public README for $Version" `
        --raw-field "content=$readmeBase64" `
        --raw-field "sha=$($readmeResponse.sha)" | ConvertFrom-Json
    if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace([string]$updatedReadme.content.sha)) {
        throw "README repository publik gagal diperbarui"
    }
    $readmeUpdated = $true
    $updatedReadmeSHA = [string]$updatedReadme.content.sha

    if ($ManualBootstrapPrerelease) {
        & gh release edit $tag --repo $Repository --draft=false --prerelease
    } else {
        & gh release edit $tag --repo $Repository --draft=false --latest
    }
    if ($LASTEXITCODE -ne 0) { throw "Draft GitHub Release gagal dipublikasikan" }
} catch {
    $publishError = $_
    if ($readmeUpdated -and $previousReadmeBase64 -ne "" -and $updatedReadmeSHA -ne "") {
        & gh api "repos/$Repository/contents/README.md" --method PUT `
            --raw-field "message=docs: rollback public README after failed $Version publish" `
            --raw-field "content=$previousReadmeBase64" `
            --raw-field "sha=$updatedReadmeSHA" | Out-Null
    }
    if ($draftCreated) {
        & gh release delete $tag --repo $Repository --yes --cleanup-tag | Out-Null
    }
    throw $publishError
}

Write-Host "[SUCCESS] Release publik tersedia:" -ForegroundColor Green
Write-Host "https://github.com/$Repository/releases/tag/$tag"
