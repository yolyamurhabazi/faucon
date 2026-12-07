param([string]$ReportPath = 'docs/migration-v3/reports/cdc-binlog-rotation-v3.json')

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$php = 'C:\laragon\bin\php\php-8.3.30-Win32-vs16-x64\php.exe'
$statePath = 'C:\laragon\run\lms-v3\cdc-supervisor.json'

if (-not (Test-Path -LiteralPath $php)) { throw 'The Laragon PHP runtime is unavailable.' }
if (-not (Test-Path -LiteralPath $statePath)) { throw 'The Windows CDC supervisor has not been started.' }
$state = Get-Content -LiteralPath $statePath -Raw | ConvertFrom-Json
$process = Get-CimInstance Win32_Process -Filter "ProcessId=$($state.process_id)" -ErrorAction SilentlyContinue
if (-not $process -or $process.CommandLine -notlike '*run-cdc-supervisor.sh*') {
    throw 'The Windows CDC supervisor process is absent.'
}

function Invoke-Database([string]$Sql) {
    $result = & wsl env PGPASSWORD=lms_local_only_change_me /usr/bin/psql -h 127.0.0.1 -p 54320 -U lms -d lms_v3 -At -c $Sql
    if ($LASTEXITCODE -ne 0) { throw 'A PostgreSQL CDC proof query failed.' }
    return ($result | Out-String).Trim()
}

function Invoke-Watchdog {
    $raw = & wsl -d Ubuntu -- bash -lc "cd /mnt/c/laragon/www/lms/apps/backend && /usr/local/go/bin/go run ./cmd/cdc-watchdog -require-capture=true -capture-max-age=30s -apply-max-age=30s -backlog-max-events=250 -backlog-max-age=2m"
    if ($LASTEXITCODE -ne 0) { throw 'The CDC watchdog is unhealthy.' }
    return (($raw | Out-String) | ConvertFrom-Json)
}

$healthBefore = Invoke-Watchdog
$checkpointBefore = Invoke-Database "SELECT source_file||'|'||source_position::text||'|'||captured_events::text FROM migration.delta_checkpoints WHERE stream_name='mysql-primary';"
$countsBefore = Invoke-Database "SELECT count(*)::text||'|'||count(*) FILTER(WHERE applied_at IS NOT NULL)::text||'|'||count(DISTINCT transaction_id)::text FROM migration.delta_events WHERE table_name='settings';"

$rotationRaw = & $php (Join-Path $root 'scripts\platform\rotate-mysql-binlog.php')
if ($LASTEXITCODE -ne 0) { throw 'MySQL binary log rotation failed.' }
$rotation = (($rotationRaw | Out-String) | ConvertFrom-Json)

$probeRaw = & $php (Join-Path $root 'scripts\platform\emit-cdc-probe.php')
if ($LASTEXITCODE -ne 0) { throw 'The reversible CDC probe failed.' }
$probe = (($probeRaw | Out-String) | ConvertFrom-Json)

$beforeParts = $countsBefore -split '\|'
$expectedCaptured = [int64]$beforeParts[0] + [int64]$probe.committed_changes
$expectedApplied = [int64]$beforeParts[1] + [int64]$probe.committed_changes
$expectedTransactions = [int64]$beforeParts[2] + [int64]$probe.committed_changes
$deadline = (Get-Date).AddSeconds(45)
do {
    Start-Sleep -Seconds 2
    $countsAfter = Invoke-Database "SELECT count(*)::text||'|'||count(*) FILTER(WHERE applied_at IS NOT NULL)::text||'|'||count(DISTINCT transaction_id)::text FROM migration.delta_events WHERE table_name='settings';"
    $afterParts = $countsAfter -split '\|'
    $checkpointAfter = Invoke-Database "SELECT source_file||'|'||source_position::text||'|'||captured_events::text FROM migration.delta_checkpoints WHERE stream_name='mysql-primary';"
    $checkpointParts = $checkpointAfter -split '\|'
    $complete = [int64]$afterParts[0] -eq $expectedCaptured `
        -and [int64]$afterParts[1] -eq $expectedApplied `
        -and [int64]$afterParts[2] -eq $expectedTransactions `
        -and $checkpointParts[0] -eq [string]$rotation.after.file
} until ($complete -or (Get-Date) -ge $deadline)

if (-not $complete) { throw 'CDC did not cross the rotated binary log within the allowed interval.' }

$sourceValue = (& $php -r "require 'vendor/autoload.php'; `$app=require 'bootstrap/app.php'; `$app->make(Illuminate\Contracts\Console\Kernel::class)->bootstrap(); echo Illuminate\Support\Facades\DB::table('settings')->where('id',1)->value('updated_at');").Trim()
if ($LASTEXITCODE -ne 0) { throw 'The MySQL source value could not be read.' }
$targetValue = Invoke-Database "SELECT payload->>'updated_at' FROM migration.active_source_rows WHERE table_name='settings' AND source_key->>'id'='1';"
$healthAfter = Invoke-Watchdog

$report = [ordered]@{
    schema_version = 1
    generated_at = (Get-Date).ToUniversalTime().ToString('o')
    supervisor_process_id = [int]$state.process_id
    health_before = $healthBefore
    rotation = $rotation
    checkpoint_before = $checkpointBefore
    checkpoint_after = $checkpointAfter
    delta_counts_before = $countsBefore
    delta_counts_after = $countsAfter
    reversible_probe = [ordered]@{
        committed_changes = [int]$probe.committed_changes
        source_value = $sourceValue
        target_value = $targetValue
        restored_equal = ($sourceValue -eq $targetValue)
    }
    health_after = $healthAfter
}

if (-not $healthBefore.healthy -or -not $healthAfter.healthy -or -not $report.reversible_probe.restored_equal) {
    throw 'The CDC binary log rotation proof is incomplete.'
}

$destination = Join-Path $root $ReportPath
New-Item -ItemType Directory -Force -Path (Split-Path $destination) | Out-Null
$report | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $destination -Encoding UTF8
$checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
[ordered]@{
    report = $destination
    sha256 = $checksum
    rotated_from = $rotation.before.file
    rotated_to = $rotation.after.file
    checkpoint = $checkpointAfter
    restored = $report.reversible_probe.restored_equal
    healthy = $healthAfter.healthy
} | ConvertTo-Json
