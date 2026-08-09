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
    $certificateThumbprint = [Environment]::GetEnvironmentVariable("LIVEFLOW_SIGNING_CERT_THUMBPRINT", "Process")
    $timestampURL = [Environment]::GetEnvironmentVariable("LIVEFLOW_SIGNING_TIMESTAMP_URL", "Process")
    if ([string]::IsNullOrWhiteSpace($timestampURL)) {
        $timestampURL = "http://timestamp.digicert.com"
    }
    if ([string]::IsNullOrWhiteSpace($certificateThumbprint)) {
        throw "LIVEFLOW_SIGNING_CERT_THUMBPRINT belum diatur. Import sertifikat code-signing ke CurrentUser\\My terlebih dahulu."
    }
    $certificateThumbprint = ($certificateThumbprint -replace '\s', '').ToUpperInvariant()
    if ($certificateThumbprint -notmatch '^[A-F0-9]{40,64}$') {
        throw "LIVEFLOW_SIGNING_CERT_THUMBPRINT tidak valid."
    }
    $certificate = Get-Item -LiteralPath "Cert:\CurrentUser\My\$certificateThumbprint" -ErrorAction SilentlyContinue
    if (-not $certificate -or -not $certificate.HasPrivateKey) {
        throw "Sertifikat code-signing dengan private key tidak ditemukan di CurrentUser\\My."
    }

    # Using the certificate store keeps the PFX password out of process command
    # lines, logs, and local process-inspection tools.
    & $signTool sign /fd SHA256 /sha1 $certificateThumbprint /s My /tr $timestampURL /td SHA256 $resolvedFile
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
