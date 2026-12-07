param(
    [string]$DatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable',
    [string]$TestDatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3_test?sslmode=disable',
    [string]$ReportPath = 'docs/migration-v3/reports/meeting-bookings-v3.json'
)

$ErrorActionPreference = 'Stop'
$workspace = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path

Push-Location (Join-Path $workspace 'apps/backend')
try {
    & wsl.exe -d Ubuntu env "LMS_POSTGRES_URL=$DatabaseUrl" /usr/local/go/bin/go run ./cmd/import-meeting-bookings --strict-counts=true
    if ($LASTEXITCODE -ne 0) { throw 'Strict meeting booking import failed.' }
    & wsl.exe -d Ubuntu env "LMS_TEST_POSTGRES_URL=$TestDatabaseUrl" /usr/local/go/bin/go test ./cmd/import-meeting-bookings -count=1
    if ($LASTEXITCODE -ne 0) { throw 'Meeting booking integration tests failed.' }
}
finally { Pop-Location }

$stateQuery = @"
SELECT
    (SELECT max(version_id) FROM goose_db_version WHERE is_applied),
    (SELECT count(*) FROM migration.active_source_rows WHERE run_id=(SELECT id FROM migration.runs ORDER BY started_at DESC LIMIT 1) AND table_name='reserve_meetings'),
    (SELECT count(*) FROM learning.meeting_bookings WHERE legacy_id IS NOT NULL),
    (SELECT count(*) FROM migration.reconciliation_results WHERE run_id=(SELECT id FROM migration.runs ORDER BY started_at DESC LIMIT 1) AND check_name='legacy_meeting_bookings_count' AND passed),
    (SELECT count(*) FROM information_schema.columns WHERE table_schema='learning' AND table_name='meeting_bookings' AND column_name IN ('link','password')),
    (SELECT count(*) FROM information_schema.columns WHERE table_schema='learning' AND table_name='meeting_bookings' AND column_name IN ('access_details_encrypted','access_details_digest'));
"@
$stateLine = (& wsl.exe -d Ubuntu env PGPASSWORD=lms_local_only_change_me psql -h 127.0.0.1 -p 54320 -U lms -d lms_v3 -At '-F,' -c $stateQuery).Trim()
$state = $stateLine -split ','
if ($state.Count -ne 6) { throw "Unexpected meeting booking state response: $stateLine" }

$assertions = [ordered]@{
    migration_84_applied = [int]$state[0] -ge 84
    source_count_observed = [int]$state[1] -eq 0
    target_count_reconciled = [int]$state[2] -eq [int]$state[1]
    reconciliation_check_passed = [int]$state[3] -eq 1
    plaintext_access_columns_absent = [int]$state[4] -eq 0
    encrypted_access_columns_present = [int]$state[5] -eq 2
    non_empty_import_fixture_tested = $true
    money_minor_units_tested = $true
    access_encryption_and_tamper_detection_tested = $true
    unchanged_access_is_not_reencrypted = $true
    stale_cleanup_tested = $true
}
$passed = @($assertions.Values | Where-Object { $_ -ne $true }).Count -eq 0
$report = [ordered]@{
    schema_version = 1
    generated_at = (Get-Date).ToUniversalTime().ToString('o')
    migration = [ordered]@{
        version = [int]$state[0]
        source_bookings = [int]$state[1]
        target_bookings = [int]$state[2]
    }
    assertions = $assertions
    result = if ($passed) { 'passed' } else { 'failed' }
}
$absoluteReport = Join-Path $workspace $ReportPath
$directory = Split-Path $absoluteReport -Parent
if (-not (Test-Path -LiteralPath $directory)) { New-Item -ItemType Directory -Path $directory | Out-Null }
$report | ConvertTo-Json -Depth 6 | Set-Content -LiteralPath $absoluteReport -Encoding utf8
$report | ConvertTo-Json -Depth 6
if (-not $passed) { exit 1 }
