[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [string]$FilePath,
    [switch]$VerifyOnly
)

$ErrorActionPreference = "Stop"

function Find-SignTool {
    $command = Get-Command signtool.exe -ErrorAction SilentlyContinue
    if ($command) {
        return $command.Source
    }

    $kitsRoot = Join-Path ${env:ProgramFiles(x86)} "Windows Kits\10\bin"
    if (Test-Path -LiteralPath $kitsRoot) {
        $candidate = Get-ChildItem -LiteralPath $kitsRoot -Directory |
            Sort-Object Name -Descending |
            ForEach-Object { Join-Path $_.FullName "x64\signtool.exe" } |
            Where-Object { Test-Path -LiteralPath $_ } |
            Select-Object -First 1
        if ($candidate) {
            return $candidate
        }
    }
    throw "signtool.exe tidak ditemukan. Install Windows SDK terlebih dahulu."
}

$resolvedFile = (Resolve-Path -LiteralPath $FilePath).Path
$signTool = Find-SignTool

if (-not $VerifyOnly) {
    $certificatePath = [Environment]::GetEnvironmentVariable("LIVEFLOW_SIGNING_PFX", "Process")
    $certificatePassword = [Environment]::GetEnvironmentVariable("LIVEFLOW_SIGNING_PFX_PASSWORD", "Process")
    $timestampURL = [Environment]::GetEnvironmentVariable("LIVEFLOW_SIGNING_TIMESTAMP_URL", "Process")
    if ([string]::IsNullOrWhiteSpace($timestampURL)) {
        $timestampURL = "http://timestamp.digicert.com"
    }
    if ([string]::IsNullOrWhiteSpace($certificatePath) -or -not (Test-Path -LiteralPath $certificatePath)) {
        throw "LIVEFLOW_SIGNING_PFX harus menunjuk ke file sertifikat .pfx yang valid."
    }
    if ([string]::IsNullOrWhiteSpace($certificatePassword)) {
        throw "LIVEFLOW_SIGNING_PFX_PASSWORD belum diatur."
    }

    & $signTool sign /fd SHA256 /f $certificatePath /p $certificatePassword /tr $timestampURL /td SHA256 $resolvedFile
    $certificatePassword = $null
    if ($LASTEXITCODE -ne 0) {
        throw "Authenticode signing gagal: $resolvedFile"
    }
}

& $signTool verify /pa /all $resolvedFile
if ($LASTEXITCODE -ne 0) {
    throw "Verifikasi Authenticode gagal: $resolvedFile"
}

$signature = Get-AuthenticodeSignature -LiteralPath $resolvedFile
if ($signature.Status -ne [System.Management.Automation.SignatureStatus]::Valid) {
    throw "Status Authenticode bukan Valid ($($signature.Status)): $resolvedFile"
}

Write-Host "Authenticode valid: $resolvedFile" -ForegroundColor Green
