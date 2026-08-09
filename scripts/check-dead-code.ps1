[CmdletBinding()]
param()

$ErrorActionPreference = "Stop"
$findings = @(go run golang.org/x/tools/cmd/deadcode@v0.47.0 -test ./...)
if ($LASTEXITCODE -ne 0) {
    throw "Go dead-code analysis failed."
}
if ($findings.Count -gt 0) {
    $findings | Write-Output
    throw "Go dead-code analysis found unreachable functions."
}

Write-Host "Go dead-code analysis passed."
