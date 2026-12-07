param([string]$ReportPath = 'docs/migration-v3/reports/cdc-runtime-v3.json')

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$statePath = 'C:\laragon\run\lms-v3\cdc-supervisor.json'
if (-not (Test-Path $statePath)) { throw 'The Windows CDC supervisor has not been started.' }
$state = Get-Content $statePath -Raw | ConvertFrom-Json
$process = Get-CimInstance Win32_Process -Filter "ProcessId=$($state.process_id)" -ErrorAction SilentlyContinue
if (-not $process -or $process.CommandLine -notlike '*run-cdc-supervisor.sh*') { throw 'The Windows CDC supervisor process is absent.' }

function Invoke-Database([string]$Sql) {
    $result = & wsl env PGPASSWORD=lms_local_only_change_me /usr/bin/psql -h 127.0.0.1 -p 54320 -U lms -d lms_v3 -At -c $Sql
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL CDC proof query failed.' }
    return ($result | Out-String).Trim()
}

$healthRaw = & wsl -d Ubuntu -- bash -lc "cd /mnt/c/laragon/www/lms/apps/backend && /usr/local/go/bin/go run ./cmd/cdc-watchdog -require-capture=true -capture-max-age=30s -apply-max-age=30s -backlog-max-events=250 -backlog-max-age=2m"
if ($LASTEXITCODE -ne 0) { throw 'The CDC watchdog is unhealthy.' }
$healthBefore = ($healthRaw | Out-String) | ConvertFrom-Json
$countsBefore = Invoke-Database "SELECT count(*)::text||'|'||count(*) FILTER(WHERE applied_at IS NOT NULL)::text||'|'||count(DISTINCT transaction_id)::text FROM migration.delta_events WHERE table_name='settings';"
$checkpointBefore = Invoke-Database "SELECT source_file||'|'||source_position::text||'|'||captured_events::text FROM migration.delta_checkpoints WHERE stream_name='mysql-primary';"
$php = 'C:\laragon\bin\php\php-8.3.30-Win32-vs16-x64\php.exe'
$probeRaw = & $php (Join-Path $root 'scripts\platform\emit-cdc-probe.php')
if ($LASTEXITCODE -ne 0) { throw 'The reversible MySQL CDC probe failed.' }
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
    $complete = [int64]$afterParts[0] -eq $expectedCaptured `
        -and [int64]$afterParts[1] -eq $expectedApplied `
        -and [int64]$afterParts[2] -eq $expectedTransactions
} until ($complete -or (Get-Date) -ge $deadline)
if (-not $complete) { throw 'The reversible CDC probe was not applied within the allowed interval.' }

$checkpointAfter = Invoke-Database "SELECT source_file||'|'||source_position::text||'|'||captured_events::text FROM migration.delta_checkpoints WHERE stream_name='mysql-primary';"
$targetValue = Invoke-Database "SELECT payload->>'updated_at' FROM migration.active_source_rows WHERE table_name='settings' AND source_key->>'id'='1';"
$sourceValue = (& $php -r "require 'vendor/autoload.php'; `$app=require 'bootstrap/app.php'; `$app->make(Illuminate\Contracts\Console\Kernel::class)->bootstrap(); echo Illuminate\Support\Facades\DB::table('settings')->where('id',1)->value('updated_at');").Trim()
$healthAfterRaw = & wsl -d Ubuntu -- bash -lc "cd /mnt/c/laragon/www/lms/apps/backend && /usr/local/go/bin/go run ./cmd/cdc-watchdog -require-capture=true -capture-max-age=30s -apply-max-age=30s -backlog-max-events=250 -backlog-max-age=2m"
if ($LASTEXITCODE -ne 0) { throw 'The CDC watchdog became unhealthy after the probe.' }
$healthAfter = ($healthAfterRaw | Out-String) | ConvertFrom-Json
$deltaProof = "$([int64]$afterParts[0]-[int64]$beforeParts[0])|$([int64]$afterParts[1]-[int64]$beforeParts[1])|$([int64]$afterParts[2]-[int64]$beforeParts[2])"

$report = [ordered]@{
    schema_version = 1
    generated_at = (Get-Date).ToUniversalTime().ToString('o')
    windows_supervisor = [ordered]@{ process_id = [int]$state.process_id; running = $true }
    health_before = $healthBefore
    health_after = $healthAfter
    reversible_probe = [ordered]@{
        table = 'settings'
        source_key = 1
        captured_applied_transactions = $deltaProof
        total_counts_before = $countsBefore
        total_counts_after = $countsAfter
        source_value = $sourceValue
        target_value = $targetValue
        restored_equal = ($sourceValue -eq $targetValue)
    }
    checkpoint_before = $checkpointBefore
    checkpoint_after = $checkpointAfter
}
if (-not $report.health_before.healthy -or -not $report.health_after.healthy -or $deltaProof -ne '2|2|2' -or -not $report.reversible_probe.restored_equal) {
    throw 'The end-to-end CDC proof is incomplete.'
}
$destination = Join-Path $root $ReportPath
New-Item -ItemType Directory -Force -Path (Split-Path $destination) | Out-Null
$report | ConvertTo-Json -Depth 10 | Set-Content -Path $destination -Encoding UTF8
$checksum = (Get-FileHash $destination -Algorithm SHA256).Hash.ToLowerInvariant()
[ordered]@{ report = $destination; sha256 = $checksum; health = $healthAfter.healthy; probe = $deltaProof; restored = $report.reversible_probe.restored_equal; checkpoint = $checkpointAfter } | ConvertTo-Json

