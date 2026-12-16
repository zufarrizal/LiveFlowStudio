[CmdletBinding()]
param(
    [string]$Version = "1.5.1",
    [switch]$SkipTests
)

$ErrorActionPreference = "Stop"
$workspace = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$configPath = Join-Path $workspace "wails.json"
$config = Get-Content -Raw -LiteralPath $configPath | ConvertFrom-Json
$updateSigningPrivateKey = [Environment]::GetEnvironmentVariable("LIVEFLOW_UPDATE_SIGNING_PRIVATE_KEY", "Process")
if (-not [string]::IsNullOrWhiteSpace($updateSigningPrivateKey)) {
    # Do not expose the release-signing seed to tests, npm lifecycle scripts,
    # Wails, NSIS, or other build children. It is restored only for the signer.
    [Environment]::SetEnvironmentVariable("LIVEFLOW_UPDATE_SIGNING_PRIVATE_KEY", $null, "Process")
}

if ($config.info.productVersion -ne $Version) {
    throw "Version mismatch: wails.json=$($config.info.productVersion), requested=$Version"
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

$releaseSequence = Get-ReleaseSequence $Version

$releaseDocuments = @(
    "EULA.txt",
    "PRIVACY.txt",
    "QUICK_START.txt",
    "THIRD_PARTY_NOTICES.txt"
)
foreach ($documentName in $releaseDocuments) {
    $documentPath = Join-Path $workspace "build\windows\installer\resources\$documentName"
    if (-not (Test-Path -LiteralPath $documentPath -PathType Leaf)) {
        throw "Dokumen release tidak ditemukan: $documentPath"
    }
    $documentContent = [System.IO.File]::ReadAllText($documentPath)
    if ($documentContent -notmatch [regex]::Escape($Version)) {
        throw "Dokumen release belum diperbarui untuk versi $Version`: $documentName"
    }
}

$nsisCandidates = @(@(
    (Join-Path ${env:ProgramFiles(x86)} "NSIS\makensis.exe"),
    (Join-Path $env:ProgramFiles "NSIS\makensis.exe")
) | Where-Object { $_ -and (Test-Path -LiteralPath $_) })

if (-not (Get-Command makensis.exe -ErrorAction SilentlyContinue) -and $nsisCandidates.Count -gt 0) {
    $env:Path = "$(Split-Path -Parent $nsisCandidates[0]);$env:Path"
}
if (-not (Get-Command makensis.exe -ErrorAction SilentlyContinue)) {
    throw "NSIS tidak ditemukan. Install dengan: winget install NSIS.NSIS --silent"
}

$signingThumbprint = [Environment]::GetEnvironmentVariable("LIVEFLOW_SIGNING_CERT_THUMBPRINT", "Process")
$signingConfigured = -not [string]::IsNullOrWhiteSpace($signingThumbprint)
if (-not $signingConfigured) {
    Write-Warning "Sertifikat code-signing tidak dikonfigurasi. Release akan dibuat unsigned dan Windows dapat menampilkan Unknown Publisher/SmartScreen."
}

function Assert-Amd64PE([string]$Path) {
    $stream = [System.IO.File]::OpenRead($Path)
    try {
        $reader = [System.IO.BinaryReader]::new($stream)
        $stream.Position = 0x3c
        $peOffset = $reader.ReadInt32()
        $stream.Position = $peOffset + 4
        $machine = $reader.ReadUInt16()
        if ($machine -ne 0x8664) {
            throw "Binary bukan Windows x64 (PE machine: 0x$($machine.ToString('X4'))): $Path"
        }
    } finally {
        $stream.Dispose()
    }
}

Push-Location $workspace
try {
    if (-not $SkipTests) {
        Push-Location (Join-Path $workspace "frontend")
        try {
            npm ci
            if ($LASTEXITCODE -ne 0) { throw "npm ci gagal" }
            npm run test:catalog-search
            if ($LASTEXITCODE -ne 0) { throw "Catalog search tests gagal" }
            npm run test:event-list-box
            if ($LASTEXITCODE -ne 0) { throw "Event List Box tests gagal" }
            npm run test:tiktok-username
            if ($LASTEXITCODE -ne 0) { throw "TikTok username tests gagal" }
            npm run check:unused
            if ($LASTEXITCODE -ne 0) { throw "Unused frontend check gagal" }
            npm run build
            if ($LASTEXITCODE -ne 0) { throw "Frontend build gagal" }
        } finally {
            Pop-Location
        }

        Push-Location (Join-Path $workspace "admin-app\frontend")
        try {
            npm ci
            if ($LASTEXITCODE -ne 0) { throw "Admin npm ci gagal" }
            npm run build
            if ($LASTEXITCODE -ne 0) { throw "Admin frontend build gagal" }
        } finally {
            Pop-Location
        }

        Push-Location (Join-Path $workspace "cloud-overlay")
        try {
            npm ci
            if ($LASTEXITCODE -ne 0) { throw "Cloud overlay npm ci gagal" }
            npm test
            if ($LASTEXITCODE -ne 0) { throw "Cloud overlay tests gagal" }
            npm run build
            if ($LASTEXITCODE -ne 0) { throw "Cloud overlay build gagal" }
        } finally {
            Pop-Location
        }

        go test ./...
        if ($LASTEXITCODE -ne 0) { throw "Go tests gagal" }
    }

    $credentialRegex = 'sb_secret_[A-Za-z0-9_-]{16,}|SUPABASE_SERVICE_ROLE\s*[:=]|postgres(?:ql)?://|-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----|github_pat_[A-Za-z0-9_]{20,}|gh[pousr]_[A-Za-z0-9]{20,}|(?i)(?:password|secret|access[_-]?token|refresh[_-]?token|api[_-]?key)\w*\s*(?:=|:)\s*(?:\x22[^\x22]{8,}\x22|\x27[^\x27]{8,}\x27)'
    $scanFixture = [System.IO.Path]::GetTempFileName()
    try {
        $fixtureValue = [string]::Concat("api", "_key=", [char]34, "fixture-value-12345", [char]34)
        [System.IO.File]::WriteAllText($scanFixture, $fixtureValue)
        & rg --quiet -- $credentialRegex $scanFixture
        if ($LASTEXITCODE -ne 0) { throw "Secret scan self-test gagal" }
    } finally {
        if (Test-Path -LiteralPath $scanFixture) { Remove-Item -LiteralPath $scanFixture -Force }
    }
    $rawSecretScan = @(& rg -n --hidden --no-ignore --glob '!.git/**' --glob '!build/**' --glob '!release/**' --glob '!LOGBAT/**' --glob '!**/node_modules/**' --glob '!**/dist/**' --glob '!**/package-lock.json' --glob '!**/pnpm-lock.yaml' -- $credentialRegex . 2>$null)
    $secretScanExitCode = $LASTEXITCODE
    $secretScan = $rawSecretScan |
        Where-Object { $_ -notmatch 'secret-scan:\s*allow-test-fixture' }
    if ($secretScan.Count -gt 0) {
        throw "Potensi secret production ditemukan:`n$($secretScan -join [Environment]::NewLine)"
    }
    if ($secretScanExitCode -gt 1) { throw "Secret scan gagal" }

    & (Join-Path $workspace "scripts\build-common.ps1") -Target ReleaseWails

    $binary = Join-Path $workspace "build\bin\LiveFlowStudio.exe"
    $generatedInstaller = Join-Path $workspace "build\bin\LiveFlowStudio-amd64-installer.exe"
    if (-not (Test-Path -LiteralPath $binary)) { throw "Binary hasil build tidak ditemukan" }
    if (-not (Test-Path -LiteralPath $generatedInstaller)) { throw "Installer NSIS tidak ditemukan" }
    Assert-Amd64PE $binary

    if ($signingConfigured) {
        & (Join-Path $workspace "scripts\sign-windows.ps1") -FilePath $binary
        if ($LASTEXITCODE -ne 0) { throw "Penandatanganan binary gagal" }

        # Repackage after signing so the installer contains the signed application.
        $installerDirectory = Join-Path $workspace "build\windows\installer"
        Push-Location $installerDirectory
        try {
            makensis.exe "-DARG_WAILS_AMD64_BINARY=$binary" "-DWAILS_INSTALL_SCOPE=user" "-DREQUEST_EXECUTION_LEVEL=user" "-DLIVEFLOW_SIGN_RELEASE" "project.nsi"
            if ($LASTEXITCODE -ne 0) { throw "Repack installer bertandatangan gagal" }
        } finally {
            Pop-Location
        }
        & (Join-Path $workspace "scripts\sign-windows.ps1") -FilePath $generatedInstaller -VerifyOnly
        if ($LASTEXITCODE -ne 0) { throw "Verifikasi installer gagal" }
    }

    $releaseRoot = Join-Path $workspace "release"
    $releaseDirectory = Join-Path $releaseRoot "LiveFlowStudio-$Version"
    $resolvedReleaseRoot = [System.IO.Path]::GetFullPath($releaseRoot)
    $resolvedReleaseDirectory = [System.IO.Path]::GetFullPath($releaseDirectory)
    if (-not $resolvedReleaseDirectory.StartsWith($resolvedReleaseRoot, [System.StringComparison]::OrdinalIgnoreCase)) {
        throw "Release directory berada di luar workspace"
    }
    if (Test-Path -LiteralPath $releaseDirectory) {
        Remove-Item -LiteralPath $releaseDirectory -Recurse -Force
    }
    New-Item -ItemType Directory -Path $releaseDirectory -Force | Out-Null

    $releaseInstaller = Join-Path $releaseDirectory "LiveFlowStudio-Setup-$Version-x64.exe"
    Copy-Item -LiteralPath $generatedInstaller -Destination $releaseInstaller
    Copy-Item -LiteralPath "build\windows\installer\resources\QUICK_START.txt" -Destination $releaseDirectory
    Copy-Item -LiteralPath "build\windows\installer\resources\PRIVACY.txt" -Destination $releaseDirectory
    Copy-Item -LiteralPath "build\windows\installer\resources\EULA.txt" -Destination $releaseDirectory
    Copy-Item -LiteralPath "build\windows\installer\resources\THIRD_PARTY_NOTICES.txt" -Destination $releaseDirectory

    $installerFile = Get-Item -LiteralPath $releaseInstaller
    $hash = Get-FileHash -Algorithm SHA256 -LiteralPath $releaseInstaller

    $portableDirectory = Join-Path $releaseRoot "LiveFlowStudio-$Version-portable"
    $resolvedPortableDirectory = [System.IO.Path]::GetFullPath($portableDirectory)
    if (-not $resolvedPortableDirectory.StartsWith($resolvedReleaseRoot, [System.StringComparison]::OrdinalIgnoreCase)) {
        throw "Portable staging directory berada di luar workspace"
    }
    if (Test-Path -LiteralPath $portableDirectory) {
        Remove-Item -LiteralPath $portableDirectory -Recurse -Force
    }
    New-Item -ItemType Directory -Path $portableDirectory -Force | Out-Null

    $portableBinary = Join-Path $portableDirectory "LiveFlowStudio.exe"
    Copy-Item -LiteralPath $binary -Destination $portableBinary
    Copy-Item -LiteralPath "build\windows\installer\resources\QUICK_START.txt" -Destination $portableDirectory
    Copy-Item -LiteralPath "build\windows\installer\resources\PRIVACY.txt" -Destination $portableDirectory
    Copy-Item -LiteralPath "build\windows\installer\resources\EULA.txt" -Destination $portableDirectory
    Copy-Item -LiteralPath "build\windows\installer\resources\THIRD_PARTY_NOTICES.txt" -Destination $portableDirectory

    # Scan final executable and staged release contents separately because the
    # production-source scan intentionally excludes generated build folders.
    $artifactCredentialRegex = 'sb_secret_[A-Za-z0-9_-]{16,}|postgres(?:ql)?://|-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----|github_pat_[A-Za-z0-9_]{20,}|gh[pousr]_[A-Za-z0-9]{20,}'
    $artifactSecretScan = & rg -a -l --no-ignore $artifactCredentialRegex $binary $generatedInstaller $releaseDirectory $portableDirectory 2>$null
    if ($LASTEXITCODE -eq 0) {
        throw "Potensi privileged secret ditemukan pada artefak final: $($artifactSecretScan -join ', ')"
    }
    if ($LASTEXITCODE -gt 1) { throw "Secret scan artefak final gagal" }

    $portableHash = Get-FileHash -Algorithm SHA256 -LiteralPath $portableBinary
    "$($portableHash.Hash.ToLowerInvariant())  LiveFlowStudio.exe" |
        Set-Content -LiteralPath (Join-Path $portableDirectory "SHA256SUMS.txt") -Encoding ascii

    $zipPath = Join-Path $releaseRoot "LiveFlowStudio-$Version-windows-x64.zip"
    if (Test-Path -LiteralPath $zipPath) { Remove-Item -LiteralPath $zipPath -Force }
    Compress-Archive -Path (Join-Path $portableDirectory "*") -DestinationPath $zipPath -CompressionLevel Optimal
    Remove-Item -LiteralPath $portableDirectory -Recurse -Force

    $zipHash = Get-FileHash -Algorithm SHA256 -LiteralPath $zipPath
    $zipFile = Get-Item -LiteralPath $zipPath

    # Sign the complete asset contract only after both final binaries exist.
    $manifest = [ordered]@{
        schemaVersion = 1
        product = "LiveFlow Studio"
        channel = "stable"
        version = $Version
        sequence = $releaseSequence
        platform = "windows"
        architecture = "amd64"
        installer = $installerFile.Name
        installerSize = [long]$installerFile.Length
        sha256 = $hash.Hash.ToLowerInvariant()
        portable = $zipFile.Name
        portableSize = [long]$zipFile.Length
        portableSha256 = $zipHash.Hash.ToLowerInvariant()
        authenticodeSigned = $signingConfigured
        builtAtUtc = [DateTime]::UtcNow.ToString("o")
    }
    $manifestJSON = $manifest | ConvertTo-Json
    $utf8WithoutBOM = New-Object System.Text.UTF8Encoding($false)
    $manifestPath = Join-Path $releaseDirectory "release-manifest.json"
    $manifestSignaturePath = Join-Path $releaseDirectory "release-manifest-signatures.json"
    [System.IO.File]::WriteAllText($manifestPath, $manifestJSON, $utf8WithoutBOM)

    $updateSigningToolPath = Join-Path $workspace "build\bin\update-signing-key.exe"
    & go build -trimpath -o $updateSigningToolPath .\cmd\update-signing-key
    if ($LASTEXITCODE -ne 0) { throw "Update signing tool build gagal" }
    try {
        if (-not [string]::IsNullOrWhiteSpace($updateSigningPrivateKey)) {
            [Environment]::SetEnvironmentVariable("LIVEFLOW_UPDATE_SIGNING_PRIVATE_KEY", $updateSigningPrivateKey, "Process")
        }
        & $updateSigningToolPath sign --manifest $manifestPath --output $manifestSignaturePath
        if ($LASTEXITCODE -ne 0) { throw "Release manifest signing gagal" }
    } finally {
        [Environment]::SetEnvironmentVariable("LIVEFLOW_UPDATE_SIGNING_PRIVATE_KEY", $null, "Process")
    }
    if (-not (Test-Path -LiteralPath $manifestSignaturePath -PathType Leaf)) {
        throw "Release manifest signature tidak ditemukan setelah signing"
    }
    & $updateSigningToolPath verify --manifest $manifestPath --signature $manifestSignaturePath
    if ($LASTEXITCODE -ne 0) { throw "Release manifest signature verification gagal" }

    @(
        "$($hash.Hash.ToLowerInvariant())  $([System.IO.Path]::GetFileName($releaseInstaller))"
        "$($zipHash.Hash.ToLowerInvariant())  $([System.IO.Path]::GetFileName($zipPath))"
    ) | Set-Content -LiteralPath (Join-Path $releaseDirectory "SHA256SUMS.txt") -Encoding ascii

    # These are staging outputs only. Keep build/bin limited to the portable
    # executable produced by build-portable.bat.
    Remove-Item -LiteralPath $binary, $generatedInstaller, $updateSigningToolPath -Force

    Write-Host "Release siap:" -ForegroundColor Green
    Write-Host $releaseInstaller
    Write-Host $zipPath
    Write-Host "SHA-256: $($hash.Hash.ToLowerInvariant())"
} finally {
    [Environment]::SetEnvironmentVariable("LIVEFLOW_UPDATE_SIGNING_PRIVATE_KEY", $null, "Process")
    $updateSigningPrivateKey = $null
    Pop-Location
}
