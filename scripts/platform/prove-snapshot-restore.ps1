param(
    [string]$BackupRoot = 'C:\laragon\backups\lms-migration',
    [string]$TargetDatabase = 'lms_v3_test',
    [string]$ReportPath = 'docs/migration-v3/reports/snapshot-restore-v3.json'
)

$ErrorActionPreference = 'Stop'
$workspace = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$php = 'C:\laragon\bin\php\php-8.3.30-Win32-vs16-x64\php.exe'
$databaseUrl = "postgres://lms:lms_local_only_change_me@127.0.0.1:54320/$TargetDatabase`?sslmode=disable"

if ($TargetDatabase -ne 'lms_v3_test') {
    throw 'This destructive restore proof is hard-limited to lms_v3_test.'
}
if (-not (Test-Path -LiteralPath $php)) { throw 'The Laragon PHP runtime is unavailable.' }
$resolvedBackupRoot = (Resolve-Path -LiteralPath $BackupRoot).Path
if ($resolvedBackupRoot.StartsWith($workspace, [StringComparison]::OrdinalIgnoreCase)) {
    throw 'Migration snapshots must remain outside the Web workspace.'
}

function Convert-ToWslPath([string]$Path) {
    $full = [System.IO.Path]::GetFullPath($Path)
    if ($full.Length -lt 3 -or $full[1] -ne ':') { throw "Unsupported Windows path: $full" }
    $drive = $full.Substring(0, 1).ToLowerInvariant()
    return "/mnt/$drive/" + $full.Substring(3).Replace('\', '/')
}

function Invoke-WslCommand([string]$Command) {
    $output = & wsl -d Ubuntu -- bash -lc $Command
    if ($LASTEXITCODE -ne 0) { throw 'A guarded WSL migration command failed.' }
    return ($output | Out-String).Trim()
}

$stamp = (Get-Date).ToUniversalTime().ToString('yyyyMMddTHHmmssZ')
$exerciseRoot = Join-Path $resolvedBackupRoot "restore-$stamp"
$metadataRoot = Join-Path $exerciseRoot 'metadata'
$rawRoot = Join-Path $exerciseRoot 'raw-v2'
$sanitizedRoot = Join-Path $exerciseRoot 'sanitized-v3'
$catalogPath = Join-Path $metadataRoot 'data-catalog.mysql.json'
$catalogMarkdownPath = Join-Path $metadataRoot 'DATA-CATALOG.md'
New-Item -ItemType Directory -Path $exerciseRoot,$metadataRoot | Out-Null

& $php (Join-Path $workspace 'scripts\platform\catalog-mysql.php') $catalogPath $catalogMarkdownPath '--exact-counts'
if ($LASTEXITCODE -ne 0) { throw 'The fresh MySQL data catalog could not be generated.' }

& $php (Join-Path $workspace 'scripts\platform\export-mysql-batches.php') "--output=$rawRoot" "--catalog=$catalogPath" '--batch-size=500'
if ($LASTEXITCODE -ne 0) { throw 'The consistent raw MySQL snapshot could not be exported.' }

& (Join-Path $workspace 'scripts\platform\verify-mysql-batches.ps1') -ExportDirectory $rawRoot -Catalog $catalogPath | Out-Null

$keyBytes = New-Object byte[] 48
[Security.Cryptography.RandomNumberGenerator]::Fill($keyBytes)
$anonymizationKey = [Convert]::ToBase64String($keyBytes)
$linuxWorkspace = Convert-ToWslPath $workspace
$linuxRawRoot = Convert-ToWslPath $rawRoot
$linuxSanitizedRoot = Convert-ToWslPath $sanitizedRoot
$linuxCatalogPath = Convert-ToWslPath $catalogPath
$linuxReportPath = Convert-ToWslPath (Join-Path $workspace $ReportPath)

$sanitizerCommand = "cd '$linuxWorkspace/apps/backend' && LMS_ANONYMIZATION_KEY='$anonymizationKey' /usr/local/go/bin/go run ./cmd/sanitize-mysql-batches -input '$linuxRawRoot' -output '$linuxSanitizedRoot' -catalog '$linuxCatalogPath' -workspace-root '$linuxWorkspace' -confirm ANONYMIZE_NON_PRODUCTION"
Invoke-WslCommand $sanitizerCommand | Out-Null
$anonymizationKey = $null
[Array]::Clear($keyBytes, 0, $keyBytes.Length)

& (Join-Path $workspace 'scripts\platform\verify-mysql-batches.ps1') -ExportDirectory $sanitizedRoot -Catalog $catalogPath | Out-Null

$serverIdentity = (& wsl -d Ubuntu -u root -- sudo -u postgres /usr/bin/psql -At -d postgres -c "SHOW port; SELECT datname FROM pg_database WHERE datname='$TargetDatabase';" | Out-String).Trim()
if ($LASTEXITCODE -ne 0 -or $serverIdentity -notmatch '^54320') {
    throw 'The guarded PostgreSQL test instance could not be identified on port 54320.'
}

& wsl -d Ubuntu -u root -- sudo -u postgres /usr/bin/dropdb --if-exists --force $TargetDatabase
if ($LASTEXITCODE -ne 0) { throw 'The dedicated test database could not be reset.' }
& wsl -d Ubuntu -u root -- sudo -u postgres /usr/bin/createdb --owner=lms $TargetDatabase
if ($LASTEXITCODE -ne 0) { throw 'The dedicated test database could not be recreated.' }

$environment = "LMS_POSTGRES_URL='$databaseUrl'"
Invoke-WslCommand "cd '$linuxWorkspace/apps/backend' && $environment /usr/local/go/bin/go run ./cmd/migrate -action up" | Out-Null
Invoke-WslCommand "cd '$linuxWorkspace/apps/backend' && $environment /usr/local/go/bin/go run ./cmd/load-mysql-batches -export '$linuxSanitizedRoot'" | Out-Null

$runId = (& wsl env PGPASSWORD=lms_local_only_change_me /usr/bin/psql -h 127.0.0.1 -p 54320 -U lms -d $TargetDatabase -At -c "SELECT id::text FROM migration.runs WHERE source='laravel-mysql-sanitized' ORDER BY started_at DESC LIMIT 1;" | Out-String).Trim()
if ($LASTEXITCODE -ne 0 -or $runId -notmatch '^[0-9a-f-]{36}$') { throw 'The sanitized migration run could not be identified.' }

Invoke-WslCommand "cd '$linuxWorkspace/apps/backend' && $environment /usr/local/go/bin/go run ./cmd/import-research -run '$runId' -strict-counts=true" | Out-Null
Invoke-WslCommand "cd '$linuxWorkspace/apps/backend' && $environment /usr/local/go/bin/go run ./cmd/reconcile-migration -run '$runId'" | Out-Null
Invoke-WslCommand "cd '$linuxWorkspace/apps/backend' && $environment /usr/local/go/bin/go run ./cmd/materialize-source-state -run '$runId' -catalog '$linuxCatalogPath'" | Out-Null
Invoke-WslCommand "cd '$linuxWorkspace/apps/backend' && $environment /usr/local/go/bin/go run ./cmd/transform-identity -run '$runId'" | Out-Null
Invoke-WslCommand "cd '$linuxWorkspace/apps/backend' && $environment /usr/local/go/bin/go run ./cmd/import-meetings -run '$runId' -strict-counts=true" | Out-Null
Invoke-WslCommand "cd '$linuxWorkspace/apps/backend' && $environment /usr/local/go/bin/go run ./cmd/import-meeting-bookings -run '$runId' -strict-counts=true" | Out-Null
Invoke-WslCommand "cd '$linuxWorkspace/apps/backend' && $environment /usr/local/go/bin/go run ./cmd/migration-report -run '$runId' -output '$linuxReportPath'" | Out-Null

$report = Join-Path $workspace $ReportPath
$reportData = Get-Content -LiteralPath $report -Raw | ConvertFrom-Json -Depth 100
$failedAssertions = @($reportData.assertions | Where-Object passed -ne $true)
if ($failedAssertions.Count -ne 0) { throw 'The restored snapshot report contains failed assertions.' }

$rawManifest = Get-Content -LiteralPath (Join-Path $rawRoot 'manifest.json') -Raw | ConvertFrom-Json -Depth 100
$sanitizedManifest = Get-Content -LiteralPath (Join-Path $sanitizedRoot 'manifest.json') -Raw | ConvertFrom-Json -Depth 100
$result = [ordered]@{
    status = 'PASS'
    target_database = $TargetDatabase
    migration_version = 90
    run_id = $runId
    backup_root = $exerciseRoot
    tables = [int]$reportData.staging.loaded_tables
    rows = [int64]$reportData.staging.loaded_rows
    batches = [int64]$reportData.staging.loaded_batches
    raw_snapshot_position = "$($rawManifest.source_position.file):$($rawManifest.source_position.position)"
    raw_manifest_sha256 = (Get-FileHash -LiteralPath (Join-Path $rawRoot 'manifest.json') -Algorithm SHA256).Hash.ToLowerInvariant()
    sanitized_manifest_sha256 = (Get-FileHash -LiteralPath (Join-Path $sanitizedRoot 'manifest.json') -Algorithm SHA256).Hash.ToLowerInvariant()
    sanitized_rows = [int64]$sanitizedManifest.anonymization.sanitized_rows
    sanitized_fields = [int64]$sanitizedManifest.anonymization.sanitized_fields
    report = $report
    report_sha256 = (Get-FileHash -LiteralPath $report -Algorithm SHA256).Hash.ToLowerInvariant()
}
$result | ConvertTo-Json
