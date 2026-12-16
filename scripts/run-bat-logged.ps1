[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$LogName,
    [Parameter(Mandatory)][string]$ScriptPath,
    [Parameter(ValueFromRemainingArguments = $true)][string[]]$ScriptArgs
)

$ErrorActionPreference = "Stop"
$repoRoot = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$resolvedScript = (Resolve-Path -LiteralPath $ScriptPath).Path
if (-not (Test-Path -LiteralPath $resolvedScript -PathType Leaf)) {
    throw "Script not found: $ScriptPath"
}

$safeLogName = ($LogName -replace '[^a-zA-Z0-9._-]', '_').Trim('_')
if ([string]::IsNullOrWhiteSpace($safeLogName)) {
    $safeLogName = "bat"
}

$logDir = Join-Path $repoRoot "LOGBAT"
New-Item -ItemType Directory -Path $logDir -Force | Out-Null

$timestamp = Get-Date -Format "yyyyMMdd_HHmmss"
$logPath = Join-Path $logDir "${safeLogName}_${timestamp}.log"

function Format-CliArgument([string]$Value) {
    if ($null -eq $Value -or $Value -eq "") {
        return '""'
    }
    if ($Value -match '[\s"]') {
        return '"' + ($Value -replace '"', '\"') + '"'
    }
    return $Value
}

$argParts = @("-NoProfile", "-ExecutionPolicy", "Bypass", "-File", (Format-CliArgument $resolvedScript))
foreach ($item in @($ScriptArgs)) {
    if (-not [string]::IsNullOrEmpty($item)) {
        $argParts += (Format-CliArgument $item)
    }
}
$argumentString = $argParts -join " "

$startedAt = (Get-Date).ToString("yyyy-MM-dd HH:mm:ss zzz")
$utf8NoBom = New-Object System.Text.UTF8Encoding($false)
$header = @(
    "============================================================"
    "Task      : $safeLogName"
    "Started   : $startedAt"
    "Script    : $resolvedScript"
    "Arguments : $($ScriptArgs -join ' ')"
    "Log File  : $logPath"
    "============================================================"
    ""
) -join [Environment]::NewLine
[System.IO.File]::WriteAllText($logPath, $header + [Environment]::NewLine, $utf8NoBom)

Write-Host "Log file: $logPath" -ForegroundColor DarkGray

Add-Type -TypeDefinition @'
using System;
using System.Diagnostics;
using System.IO;
using System.Text;
using System.Text.RegularExpressions;
using System.Threading;

public static class LiveFlowLoggedProcessRunner {
    private static readonly Regex AnsiEscapePattern = new Regex(@"\x1B\[[0-9;?]*[ -/]*[@-~]", RegexOptions.Compiled);

    public static int Run(string fileName, string arguments, string workingDirectory, string logPath) {
        var psi = new ProcessStartInfo(fileName, arguments) {
            WorkingDirectory = workingDirectory,
            UseShellExecute = false,
            RedirectStandardOutput = true,
            RedirectStandardError = true,
            RedirectStandardInput = false
        };
        var sync = new object();
        using (var logWriter = new StreamWriter(logPath, true, new UTF8Encoding(false)) { AutoFlush = true })
        using (var proc = Process.Start(psi)) {
            if (proc == null) {
                throw new InvalidOperationException("Failed to start process: " + fileName);
            }
            var tOut = new Thread(() => Pump(proc.StandardOutput, Console.Out, logWriter, sync)) { IsBackground = true };
            var tErr = new Thread(() => Pump(proc.StandardError, Console.Error, logWriter, sync)) { IsBackground = true };
            tOut.Start();
            tErr.Start();
            proc.WaitForExit();
            tOut.Join();
            tErr.Join();
            return proc.ExitCode;
        }
    }

    private static void Pump(StreamReader reader, TextWriter consoleWriter, StreamWriter logWriter, object sync) {
        var buffer = new char[1024];
        int count;
        while ((count = reader.Read(buffer, 0, buffer.Length)) > 0) {
            var chunk = new string(buffer, 0, count);
            var cleanChunk = AnsiEscapePattern.Replace(chunk, string.Empty);
            lock (sync) {
                consoleWriter.Write(chunk);
                consoleWriter.Flush();
                logWriter.Write(cleanChunk);
            }
        }
    }
}
'@

$exitCode = [LiveFlowLoggedProcessRunner]::Run("powershell.exe", $argumentString, $repoRoot, $logPath)

$finishedAt = (Get-Date).ToString("yyyy-MM-dd HH:mm:ss zzz")
$footer = @(
    ""
    "============================================================"
    "Finished  : $finishedAt"
    "Exit Code : $exitCode"
    "============================================================"
) -join [Environment]::NewLine
[System.IO.File]::AppendAllText($logPath, $footer + [Environment]::NewLine, $utf8NoBom)

Write-Host "Log saved to: $logPath" -ForegroundColor DarkGray
exit $exitCode
