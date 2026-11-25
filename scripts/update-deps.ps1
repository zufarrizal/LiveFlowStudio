<#
.SYNOPSIS
Updates and verifies JavaScript and Go dependencies across all LiveFlowStudio workspaces.

.DESCRIPTION
Runs dependency updates, security audits, builds, and tests locally without needing Dependabot:
  - npm workspaces: frontend, admin-app/frontend, cloud-overlay
  - pnpm workspace: examples/saweria-event-demo
  - Go modules: root module and third_party/live-go

.PARAMETER AuditOnly
Skips updating packages and only runs installation, security audits, builds, and tests.

.PARAMETER SkipGo
Skips Go module updates, tests, vet, deadcode, and govulncheck (useful when Go is not installed locally).

.PARAMETER SkipTests
Skips running builds and tests after updating dependencies (still runs security audits).

.PARAMETER NoGit
Skips inspecting git diff, committing, and pushing after checks pass.

.PARAMETER AutoPush
Commits and pushes any changes without prompting for confirmation.
#>
[CmdletBinding()]
param(
    [switch]$AuditOnly,
    [switch]$SkipGo,
    [switch]$SkipTests,
    [switch]$NoGit,
    [switch]$AutoPush
)

$ErrorActionPreference = "Stop"
$RepoRoot = Split-Path -Parent $PSScriptRoot

function Invoke-Step {
    param(
        [Parameter(Mandatory)][string]$Title,
        [Parameter(Mandatory)][scriptblock]$Action
    )
    Write-Host ""
    Write-Host "==> $Title" -ForegroundColor Cyan
    & $Action
}

function Assert-LastExitCode {
    param([Parameter(Mandatory)][string]$Description)
    if ($LASTEXITCODE -ne 0) {
        throw "$Description failed with exit code $LASTEXITCODE."
    }
}

function Resolve-PnpmCommand {
    if (Get-Command pnpm -ErrorAction SilentlyContinue) {
        return @{ Cmd = "pnpm"; PrefixArgs = @() }
    }
    if (Get-Command corepack -ErrorAction SilentlyContinue) {
        return @{ Cmd = "corepack"; PrefixArgs = @("pnpm@11.20.0") }
    }
    if (Get-Command npx -ErrorAction SilentlyContinue) {
        return @{ Cmd = "npx"; PrefixArgs = @("--yes", "pnpm@11.20.0") }
    }
    throw "Neither pnpm, corepack, nor npx was found in PATH."
}

function Invoke-InDir {
    param(
        [Parameter(Mandatory)][string]$RelativeDir,
        [Parameter(Mandatory)][scriptblock]$Action
    )
    $targetDir = if ($RelativeDir -eq ".") { $RepoRoot } else { Join-Path $RepoRoot $RelativeDir }
    Push-Location $targetDir
    try {
        & $Action
    } finally {
        Pop-Location
    }
}

function New-DependencyCommitMessage {
    param([Parameter(Mandatory)][string[]]$StatusLines)

    $paths = @($StatusLines | ForEach-Object {
        if ($_.Length -gt 3) { $_.Substring(3).Trim() }
    } | Where-Object { $_ })

    $areaMap = [ordered]@{
        "go"             = @($paths | Where-Object { $_ -match "^(go\.mod|go\.sum|third_party/live-go/)" })
        "frontend"       = @($paths | Where-Object { $_ -like "frontend/*" })
        "admin-frontend" = @($paths | Where-Object { $_ -like "admin-app/frontend/*" })
        "cloud-overlay"  = @($paths | Where-Object { $_ -like "cloud-overlay/*" })
        "saweria-demo"   = @($paths | Where-Object { $_ -like "examples/saweria-event-demo/*" })
        "scripts"        = @($paths | Where-Object { $_ -match "^(scripts/|update-deps\.bat$)" })
    }

    $areas = @()
    $bodyLines = @()
    foreach ($entry in $areaMap.GetEnumerator()) {
        if ($entry.Value.Count -gt 0) {
            $areas += $entry.Key
            $bodyLines += "- $($entry.Key): $($entry.Value -join ', ')"
        }
    }

    $tracked = @($areaMap.Values | ForEach-Object { $_ })
    $other = @($paths | Where-Object { $tracked -notcontains $_ })
    if ($other.Count -gt 0) {
        $areas += "repo"
        $bodyLines += "- other: $($other -join ', ')"
    }

    $title = if ($areas.Count -eq 0) {
        "chore(deps): update and audit dependencies"
    } elseif ($areas.Count -le 3) {
        "chore(deps): update $($areas -join ', ')"
    } else {
        "chore(deps): update $($areas[0..2] -join ', ') and $($areas.Count - 3) more"
    }

    return @{
        Title = $title
        Body  = ($bodyLines -join "`n")
    }
}

if (-not (Get-Command npm -ErrorAction SilentlyContinue)) {
    throw "npm is not installed or not in PATH."
}

$npmWorkspaces = @(
    @{
        Dir    = "frontend"
        Checks = @(@("run", "test:catalog-search"), @("run", "build"), @("run", "check:unused"))
    },
    @{
        Dir    = "admin-app/frontend"
        Checks = @(@("run", "build"))
    },
    @{
        Dir    = "cloud-overlay"
        Checks = @(@("test"), @("run", "build"))
    }
)

foreach ($ws in $npmWorkspaces) {
    $dir = $ws.Dir
    Invoke-Step "[$dir] Updating and auditing npm dependencies" {
        Invoke-InDir $dir {
            if ($AuditOnly) {
                npm ci --ignore-scripts
                Assert-LastExitCode "npm ci in $dir"
            } else {
                npm update --ignore-scripts
                Assert-LastExitCode "npm update in $dir"
                npm audit fix --ignore-scripts
                Assert-LastExitCode "npm audit fix in $dir"
            }

            npm audit --audit-level=moderate
            Assert-LastExitCode "npm audit in $dir"

            if (-not $SkipTests) {
                foreach ($argsList in $ws.Checks) {
                    & npm @argsList
                    Assert-LastExitCode "npm $($argsList -join ' ') in $dir"
                }
            }
        }
    }
}

$pnpm = Resolve-PnpmCommand
Invoke-Step "[examples/saweria-event-demo] Updating and auditing pnpm dependencies" {
    Invoke-InDir "examples/saweria-event-demo" {
        if ($AuditOnly) {
            & $pnpm.Cmd @($pnpm.PrefixArgs + @("install", "--frozen-lockfile", "--ignore-scripts"))
            Assert-LastExitCode "pnpm install in examples/saweria-event-demo"
        } else {
            & $pnpm.Cmd @($pnpm.PrefixArgs + @("update", "--ignore-scripts"))
            Assert-LastExitCode "pnpm update in examples/saweria-event-demo"
        }

        & $pnpm.Cmd @($pnpm.PrefixArgs + @("audit", "--audit-level=moderate"))
        Assert-LastExitCode "pnpm audit in examples/saweria-event-demo"

        if (-not $SkipTests) {
            & $pnpm.Cmd @($pnpm.PrefixArgs + @("run", "check"))
            Assert-LastExitCode "pnpm run check in examples/saweria-event-demo"
        }
    }
}

if (-not $SkipGo) {
    if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
        throw "Go is not installed or not in PATH. Install Go or re-run with -SkipGo."
    }

    Invoke-Step "[.] Updating and verifying Go application module" {
        Invoke-InDir "." {
            if (-not $AuditOnly) {
                go get -u ./...
                Assert-LastExitCode "go get -u ./..."
                go mod tidy
                Assert-LastExitCode "go mod tidy"
            }

            if (-not $SkipTests) {
                go test ./...
                Assert-LastExitCode "go test ./..."
                go vet ./...
                Assert-LastExitCode "go vet ./..."
                & (Join-Path $PSScriptRoot "check-dead-code.ps1")
                Assert-LastExitCode "check-dead-code.ps1"
            }

            go run golang.org/x/vuln/cmd/govulncheck@v1.6.0 ./...
            Assert-LastExitCode "govulncheck ./..."
        }
    }

    Invoke-Step "[third_party/live-go] Updating and verifying vendored TikTok connector" {
        Invoke-InDir "third_party/live-go" {
            if (-not $AuditOnly) {
                go get -u ./...
                Assert-LastExitCode "go get -u ./... in third_party/live-go"
                go mod tidy
                Assert-LastExitCode "go mod tidy in third_party/live-go"
            }

            if (-not $SkipTests) {
                go test ./...
                Assert-LastExitCode "go test ./... in third_party/live-go"
                go vet ./...
                Assert-LastExitCode "go vet ./... in third_party/live-go"
            }
        }
    }
} else {
    Write-Host ""
    Write-Host "==> Skipping Go checks (-SkipGo specified)." -ForegroundColor Yellow
}

Write-Host ""
Write-Host "All dependency checks completed successfully." -ForegroundColor Green

if ($NoGit) {
    Invoke-InDir "." { git status --short }
    return
}

Invoke-InDir "." {
    $changes = @(git status --porcelain)
    if ($changes.Count -eq 0) {
        Write-Host "No changes detected in git working tree. Nothing to commit." -ForegroundColor Yellow
        return
    }

    Write-Host ""
    Write-Host "==> Git status" -ForegroundColor Cyan
    git status --short

    Write-Host ""
    Write-Host "==> Git diff summary" -ForegroundColor Cyan
    git diff --stat

    $manifestFiles = @(
        "go.mod",
        "third_party/live-go/go.mod",
        "frontend/package.json",
        "admin-app/frontend/package.json",
        "cloud-overlay/package.json",
        "examples/saweria-event-demo/package.json",
        "examples/saweria-event-demo/pnpm-workspace.yaml"
    )
    $manifestDiff = @(git diff -- @manifestFiles)
    if ($manifestDiff.Count -gt 0) {
        Write-Host ""
        Write-Host "==> Manifest diff" -ForegroundColor Cyan
        $manifestDiff | Write-Output
    }

    $shouldCommit = $AutoPush.IsPresent
    if (-not $shouldCommit) {
        Write-Host ""
        $reply = Read-Host "Commit dan push perubahan ini ke remote? (y/N)"
        $shouldCommit = $reply -match "^(y|yes)$"
    }

    if (-not $shouldCommit) {
        Write-Host "Commit dan push dilewati." -ForegroundColor Yellow
        return
    }

    $generated = New-DependencyCommitMessage -StatusLines $changes
    $commitMsg = $generated.Title
    $commitBody = $generated.Body
    Write-Host ""
    Write-Host "Suggested commit: $commitMsg" -ForegroundColor Cyan

    if (-not $AutoPush) {
        $customMsg = Read-Host "Commit message [Enter untuk otomatis]"
        if (-not [string]::IsNullOrWhiteSpace($customMsg)) {
            $commitMsg = $customMsg.Trim()
            $commitBody = ""
        }
    }

    git add -A
    Assert-LastExitCode "git add -A"
    if ([string]::IsNullOrWhiteSpace($commitBody)) {
        git commit -m $commitMsg
    } else {
        git commit -m $commitMsg -m $commitBody
    }
    Assert-LastExitCode "git commit"
    git push
    Assert-LastExitCode "git push"

    Write-Host ""
    Write-Host "Changes committed and pushed successfully." -ForegroundColor Green
}
