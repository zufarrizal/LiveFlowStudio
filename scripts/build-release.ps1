[CmdletBinding()]
param(
    [string]$Version = "1.0.0",
    [switch]$SkipTests
)

$ErrorActionPreference = "Stop"
$workspace = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$configPath = Join-Path $workspace "wails.json"
$config = Get-Content -Raw -LiteralPath $configPath | ConvertFrom-Json

if ($config.info.productVersion -ne $Version) {
    throw "Version mismatch: wails.json=$($config.info.productVersion), requested=$Version"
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

$signingCertificate = [Environment]::GetEnvironmentVariable("LIVEFLOW_SIGNING_PFX", "Process")
$signingPassword = [Environment]::GetEnvironmentVariable("LIVEFLOW_SIGNING_PFX_PASSWORD", "Process")
$signingConfigured = -not [string]::IsNullOrWhiteSpace($signingCertificate) -and
    -not [string]::IsNullOrWhiteSpace($signingPassword)
$signingPartiallyConfigured = -not $signingConfigured -and (
    -not [string]::IsNullOrWhiteSpace($signingCertificate) -or
    -not [string]::IsNullOrWhiteSpace($signingPassword)
)
if ($signingPartiallyConfigured) {
    throw "Konfigurasi signing tidak lengkap. Isi LIVEFLOW_SIGNING_PFX dan LIVEFLOW_SIGNING_PFX_PASSWORD sekaligus, atau kosongkan keduanya untuk build unsigned."
}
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
        go test ./...
        if ($LASTEXITCODE -ne 0) { throw "Go tests gagal" }

        Push-Location (Join-Path $workspace "frontend")
        try {
            npm ci
            if ($LASTEXITCODE -ne 0) { throw "npm ci gagal" }
            npm run build
            if ($LASTEXITCODE -ne 0) { throw "Frontend build gagal" }
        } finally {
            Pop-Location
        }
    }

    $secretScan = & rg -n "sb_secret_|service_role|SUPABASE_SERVICE_ROLE|postgres(?:ql)?://" internal frontend/src app.go main.go wails.json 2>$null
    if ($LASTEXITCODE -eq 0) {
        throw "Potensi secret production ditemukan:`n$($secretScan -join [Environment]::NewLine)"
    }
    if ($LASTEXITCODE -gt 1) { throw "Secret scan gagal" }

    go run github.com/wailsapp/wails/v2/cmd/wails@v2.13.0 build -platform windows/amd64 -nsis -installscope user -trimpath
    if ($LASTEXITCODE -ne 0) { throw "Wails release build gagal" }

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

    $hash = Get-FileHash -Algorithm SHA256 -LiteralPath $releaseInstaller
    "$($hash.Hash.ToLowerInvariant())  $([System.IO.Path]::GetFileName($releaseInstaller))" |
        Set-Content -LiteralPath (Join-Path $releaseDirectory "SHA256SUMS.txt") -Encoding ascii

    $manifest = [ordered]@{
        product = "LiveFlow Studio"
        version = $Version
        platform = "windows"
        architecture = "amd64"
        installer = [System.IO.Path]::GetFileName($releaseInstaller)
        sha256 = $hash.Hash.ToLowerInvariant()
        signed = $signingConfigured
        builtAtUtc = [DateTime]::UtcNow.ToString("o")
    }
    $manifest | ConvertTo-Json | Set-Content -LiteralPath (Join-Path $releaseDirectory "release-manifest.json") -Encoding utf8

    $zipPath = Join-Path $releaseRoot "LiveFlowStudio-$Version-windows-x64.zip"
    if (Test-Path -LiteralPath $zipPath) { Remove-Item -LiteralPath $zipPath -Force }
    Compress-Archive -Path (Join-Path $releaseDirectory "*") -DestinationPath $zipPath -CompressionLevel Optimal

    Write-Host "Release siap:" -ForegroundColor Green
    Write-Host $releaseInstaller
    Write-Host $zipPath
    Write-Host "SHA-256: $($hash.Hash.ToLowerInvariant())"
} finally {
    Pop-Location
}
