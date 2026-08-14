[CmdletBinding()]
param(
    [Parameter(Mandatory)]
    [ValidateSet("Portable", "Admin", "Installer", "ReleaseWails")]
    [string]$Target,
    [switch]$PreflightOnly
)

$ErrorActionPreference = "Stop"
$workspace = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$wailsPackage = "github.com/wailsapp/wails/v2/cmd/wails@v2.13.0"

function Add-KnownToolPaths {
    $goPath = Join-Path $env:ProgramFiles "Go\bin"
    if (Test-Path -LiteralPath (Join-Path $goPath "go.exe")) {
        $env:Path = "$goPath;$env:Path"
    }
}

function Assert-Command([string]$Name, [string]$Message) {
    if (-not (Get-Command $Name -ErrorAction SilentlyContinue)) {
        throw $Message
    }
}

function Add-NSISPath {
    $candidates = @(@(
        (Join-Path ${env:ProgramFiles(x86)} "NSIS\makensis.exe"),
        (Join-Path $env:ProgramFiles "NSIS\makensis.exe")
    ) | Where-Object { $_ -and (Test-Path -LiteralPath $_) })
    if (-not (Get-Command makensis.exe -ErrorAction SilentlyContinue) -and $candidates.Count -gt 0) {
        $env:Path = "$(Split-Path -Parent $candidates[0]);$env:Path"
    }
    Assert-Command "makensis.exe" "NSIS tidak ditemukan. Install dengan: winget install NSIS.NSIS --silent"
}

function Get-ProductVersion {
    $configPath = Join-Path $workspace "wails.json"
    $packagePath = Join-Path $workspace "frontend\package.json"
    if (-not (Test-Path -LiteralPath $configPath)) {
        throw "wails.json tidak ditemukan."
    }
    if (-not (Test-Path -LiteralPath $packagePath)) {
        throw "frontend/package.json tidak ditemukan."
    }
    $wailsVersion = [string](Get-Content -Raw -LiteralPath $configPath | ConvertFrom-Json).info.productVersion
    $frontendVersion = [string](Get-Content -Raw -LiteralPath $packagePath | ConvertFrom-Json).version
    if ([string]::IsNullOrWhiteSpace($wailsVersion) -or [string]::IsNullOrWhiteSpace($frontendVersion)) {
        throw "Versi tidak dapat dibaca dari wails.json."
    }
    if ($wailsVersion -ne $frontendVersion) {
        throw "Versi build tidak sinkron: wails.json=$wailsVersion, frontend/package.json=$frontendVersion."
    }
    return $wailsVersion
}

function Invoke-WailsBuild([string]$Directory, [string[]]$Arguments) {
    Push-Location $Directory
    try {
        & go run $wailsPackage build @Arguments
        if ($LASTEXITCODE -ne 0) {
            throw "Wails $Target build gagal."
        }
    } finally {
        Pop-Location
    }
}

Add-KnownToolPaths
Assert-Command "go.exe" "Go tidak ditemukan di PATH."
Assert-Command "npm.cmd" "Node.js dan npm tidak ditemukan di PATH."

if ($Target -in @("Installer", "ReleaseWails")) {
    Add-NSISPath
}

$version = if ($Target -in @("Portable", "Installer", "ReleaseWails")) { Get-ProductVersion } else { "" }
if ($PreflightOnly) {
    $detail = if ($version) { " Version: $version." } else { "" }
    Write-Host "[SUCCESS] Preflight $Target lulus.$detail" -ForegroundColor Green
    return
}

switch ($Target) {
    "Portable" {
        $binDirectory = Join-Path $workspace "build\bin"
        $output = Join-Path $binDirectory "LiveFlowStudio.exe"
        $versionedOutput = Join-Path $binDirectory "LiveFlowStudio-$version-windows-x64.exe"
        if (Test-Path -LiteralPath $binDirectory) {
            Get-ChildItem -LiteralPath $binDirectory -File -Filter "LiveFlowStudio-*-windows-x64.exe" |
                Remove-Item -Force
            Remove-Item -LiteralPath $output -Force -ErrorAction SilentlyContinue
        }
        Invoke-WailsBuild $workspace @("-platform", "windows/amd64", "-trimpath", "-skipbindings")
        if (-not (Test-Path -LiteralPath $output)) {
            throw "Build selesai tetapi executable tidak ditemukan: $output"
        }
        Move-Item -LiteralPath $output -Destination $versionedOutput -Force
        if (-not (Test-Path -LiteralPath $versionedOutput)) {
            throw "Build selesai tetapi portable executable tidak ditemukan: $versionedOutput"
        }
        Write-Host "[SUCCESS] Portable build siap:" -ForegroundColor Green
        Write-Host $versionedOutput
    }
    "Admin" {
        $adminRoot = Join-Path $workspace "admin-app"
        $output = Join-Path $adminRoot "build\bin\LiveFlowAdmin.exe"
        Invoke-WailsBuild $adminRoot @("-platform", "windows/amd64", "-trimpath", "-skipbindings")
        if (-not (Test-Path -LiteralPath $output)) {
            throw "Build selesai tetapi executable Admin tidak ditemukan: $output"
        }
        Write-Host "[SUCCESS] Admin build siap:" -ForegroundColor Green
        Write-Host $output
        Write-Warning "Jangan distribusikan aplikasi Admin kepada pembeli."
    }
    "ReleaseWails" {
        Invoke-WailsBuild $workspace @("-platform", "windows/amd64", "-nsis", "-installscope", "user", "-trimpath")
    }
    "Installer" {
        Write-Host "Version: $version"
        & (Join-Path $PSScriptRoot "build-release.ps1") -Version $version
        $releaseDirectory = Join-Path $workspace "release\LiveFlowStudio-$version"
        $installer = Join-Path $releaseDirectory "LiveFlowStudio-Setup-$version-x64.exe"
        $zip = Join-Path $workspace "release\LiveFlowStudio-$version-windows-x64.zip"
        $checksum = Join-Path $releaseDirectory "SHA256SUMS.txt"
        if (-not (Test-Path -LiteralPath $installer)) { throw "Installer tidak ditemukan setelah release build." }
        if (-not (Test-Path -LiteralPath $zip)) { throw "Paket ZIP tidak ditemukan setelah release build." }
        Write-Host "[SUCCESS] Installer release siap:" -ForegroundColor Green
        Write-Host $installer
        Write-Host $zip
        if (Test-Path -LiteralPath $checksum) {
            Write-Host "SHA-256:"
            Get-Content -LiteralPath $checksum
        }
    }
}
