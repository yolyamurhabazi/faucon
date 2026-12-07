param(
    [switch]$SkipGoTests,
    [switch]$SkipNextBuild,
    [switch]$UseExistingNextBuild,
    [switch]$SkipRust
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportPath = Join-Path $root 'storage/app/migration-verification.json'
$checks = [System.Collections.Generic.List[object]]::new()
$failed = $false

function Add-Check([string]$Name, [string]$Status, [double]$Duration, [string]$Detail) {
    $checks.Add([ordered]@{
        name = $Name
        status = $Status
        duration_seconds = [math]::Round($Duration, 2)
        detail = $Detail
    })
}

function Invoke-RecordedCheck([string]$Name, [scriptblock]$Action) {
    $watch = [System.Diagnostics.Stopwatch]::StartNew()
    try {
        $output = (& $Action 2>&1 | Out-String).Trim()
        $watch.Stop()
        $summary = if ($output) { (($output -split "`r?`n") | Select-Object -Last 1) } else { 'Commande réussie.' }
        if ($summary -in @('}', ']')) { $summary = 'Commande réussie.' }
        Add-Check $Name 'passed' $watch.Elapsed.TotalSeconds $summary
    }
    catch {
        $script:failed = $true
        $watch.Stop()
        Add-Check $Name 'failed' $watch.Elapsed.TotalSeconds $_.Exception.Message
    }
}

Invoke-RecordedCheck 'Audit des routes public/panel' {
    & (Join-Path $root 'scripts/platform/audit-route-migration.ps1') -ReportPath 'storage/app/route-migration-current-audit.json'
    if ($LASTEXITCODE -notin @(0, $null)) { throw "L'audit des routes a échoué avec le code $LASTEXITCODE." }
}

Invoke-RecordedCheck 'Matrice domaines et autorités' {
    & (Join-Path $root 'scripts/platform/build-hybrid-route-matrix.ps1')
    if ($LASTEXITCODE -notin @(0, $null)) { throw "La matrice hybride a échoué avec le code $LASTEXITCODE." }
}

$goRoot = Join-Path $root 'apps/backend'
$previousTestDatabase = $env:LMS_TEST_POSTGRES_URL
$previousGoCache = $env:GOCACHE
$previousGoTemp = $env:GOTMPDIR
$env:LMS_TEST_POSTGRES_URL = 'postgres://lms:lms_local_only_change_me@127.0.0.1:15432/lms_v3_test?sslmode=disable'
$env:GOCACHE = Join-Path $root 'storage/app/windows-go-runtime/cache'
$env:GOTMPDIR = Join-Path $root 'storage/app/windows-go-runtime/tmp'
try {
    if ($SkipGoTests) {
        Add-Check 'Tests Go' 'not_run' 0 'Ignorés explicitement.'
    }
    else {
        Invoke-RecordedCheck 'Tests Go' {
            Push-Location $goRoot
            try { & go test -p 1 -count=1 ./...; if ($LASTEXITCODE -ne 0) { throw "go test a échoué avec le code $LASTEXITCODE." } }
            finally { Pop-Location }
        }
    }
    Invoke-RecordedCheck 'Analyse statique Go' {
        Push-Location $goRoot
        try { & go vet -p 1 ./...; if ($LASTEXITCODE -ne 0) { throw "go vet a échoué avec le code $LASTEXITCODE." } }
        finally { Pop-Location }
    }
}
finally {
    $env:LMS_TEST_POSTGRES_URL = $previousTestDatabase
    $env:GOCACHE = $previousGoCache
    $env:GOTMPDIR = $previousGoTemp
}

$webRoot = Join-Path $root 'apps/web'
Invoke-RecordedCheck 'Lint Next.js' {
    Push-Location $webRoot
    try { & npm.cmd run lint; if ($LASTEXITCODE -ne 0) { throw "npm run lint a échoué avec le code $LASTEXITCODE." } }
    finally { Pop-Location }
}
Invoke-RecordedCheck 'Types TypeScript' {
    Push-Location $webRoot
    try { & npm.cmd run typecheck; if ($LASTEXITCODE -ne 0) { throw "npm run typecheck a échoué avec le code $LASTEXITCODE." } }
    finally { Pop-Location }
}
if ($SkipNextBuild) {
    $manifest = Get-Item (Join-Path $webRoot '.next/server/app-paths-manifest.json') -ErrorAction SilentlyContinue
    $newestSource = Get-ChildItem (Join-Path $webRoot 'src') -Recurse -File | Sort-Object LastWriteTimeUtc -Descending | Select-Object -First 1
    if ($UseExistingNextBuild -and $null -ne $manifest -and $null -ne $newestSource -and $manifest.LastWriteTimeUtc -ge $newestSource.LastWriteTimeUtc) {
        Add-Check 'Build Next.js' 'passed' 0 'Le build existant contient la version actuelle des sources.'
    }
    else {
        Add-Check 'Build Next.js' 'not_run' 0 'Ignoré explicitement.'
    }
}
else {
    Invoke-RecordedCheck 'Build Next.js' {
        Push-Location $webRoot
        try { & npm.cmd run build; if ($LASTEXITCODE -ne 0) { throw "npm run build a échoué avec le code $LASTEXITCODE." } }
        finally { Pop-Location }
    }
}

if ($SkipRust) {
    Add-Check 'Tests Rust médias' 'not_run' 0 'Ignorés explicitement.'
}
else {
    $cargo = Get-Command cargo -ErrorAction SilentlyContinue
    if ($null -eq $cargo) {
        Add-Check 'Tests Rust médias' 'unavailable' 0 'cargo est absent du PATH ; la dernière preuve scellée reste affichée séparément.'
    }
    else {
        Invoke-RecordedCheck 'Tests Rust médias' {
            & $cargo.Source test --manifest-path (Join-Path $root 'apps/media/Cargo.toml')
            if ($LASTEXITCODE -ne 0) { throw "cargo test a échoué avec le code $LASTEXITCODE." }
        }
    }
}

$report = [ordered]@{
    schema_version = 1
    generated_at = [DateTime]::UtcNow.ToString('o')
    branch = (& git -C $root branch --show-current | Out-String).Trim()
    head = (& git -C $root rev-parse --short HEAD | Out-String).Trim()
    passed = -not $failed
    checks = $checks
}
$report | ConvertTo-Json -Depth 6 | Set-Content -LiteralPath $reportPath -Encoding utf8
$report | ConvertTo-Json -Depth 6
if ($failed) { exit 1 }
