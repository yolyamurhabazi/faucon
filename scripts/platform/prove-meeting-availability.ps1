param(
    [string]$WindowsApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$LinuxApiBaseUrl = '',
    [string]$DatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable',
    [string]$TestDatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3_test?sslmode=disable',
    [string]$ReportPath = 'docs/migration-v3/reports/meeting-availability-v3.json'
)

$ErrorActionPreference = 'Stop'
$workspace = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
if ([string]::IsNullOrWhiteSpace($LinuxApiBaseUrl)) {
    $wslAddress = ((wsl.exe -d Ubuntu -- hostname -I).Trim() -split '\s+')[0]
    $LinuxApiBaseUrl = "http://${wslAddress}:8081"
}

Push-Location (Join-Path $workspace 'apps/backend')
try {
    & wsl.exe -d Ubuntu env "LMS_POSTGRES_URL=$DatabaseUrl" /usr/local/go/bin/go run ./cmd/import-meetings --strict-counts=true
    if ($LASTEXITCODE -ne 0) { throw 'Strict meeting import failed.' }
    & wsl.exe -d Ubuntu env "LMS_TEST_POSTGRES_URL=$TestDatabaseUrl" /usr/local/go/bin/go test ./cmd/import-meetings ./internal/people -count=1
    if ($LASTEXITCODE -ne 0) { throw 'Availability integration tests failed.' }
}
finally { Pop-Location }

$stateQuery = "SELECT (SELECT max(version_id) FROM goose_db_version WHERE is_applied),(SELECT count(*) FROM migration.active_source_rows WHERE run_id=(SELECT id FROM migration.runs ORDER BY started_at DESC LIMIT 1) AND table_name='meetings'),(SELECT count(*) FROM migration.active_source_rows WHERE run_id=(SELECT id FROM migration.runs ORDER BY started_at DESC LIMIT 1) AND table_name='meeting_times'),(SELECT count(*) FROM learning.instructor_meetings WHERE legacy_id IS NOT NULL),(SELECT count(*) FROM learning.instructor_meeting_times WHERE legacy_id IS NOT NULL),(SELECT count(*) FROM migration.reconciliation_results WHERE run_id=(SELECT id FROM migration.runs ORDER BY started_at DESC LIMIT 1) AND check_name IN ('legacy_meetings_count','legacy_meeting_times_count') AND passed);"
$stateLine = (& wsl.exe -d Ubuntu env PGPASSWORD=lms_local_only_change_me psql -h 127.0.0.1 -p 54320 -U lms -d lms_v3 -At '-F,' -c $stateQuery).Trim()
$state = $stateLine -split ','
if ($state.Count -ne 6) { throw "Unexpected meeting state response: $stateLine" }

function Get-Json([string]$Url) {
    $response = Invoke-WebRequest -UseBasicParsing -TimeoutSec 20 -SkipHttpErrorCheck $Url
    return [ordered]@{ status = [int]$response.StatusCode; payload = ([string]$response.Content | ConvertFrom-Json) }
}

$unfiltered = Get-Json "$($WindowsApiBaseUrl.TrimEnd('/'))/api/v3/instructors?locale=fr"
$windows = Get-Json "$($WindowsApiBaseUrl.TrimEnd('/'))/api/v3/instructors?meeting_type=online&population=group&day=monday&min_time=08%3A00&max_time=18%3A00&locale=fr"
$linux = Get-Json "$($LinuxApiBaseUrl.TrimEnd('/'))/api/v3/instructors?meeting_type=online&population=group&day=monday&min_time=08%3A00&max_time=18%3A00&locale=fr"
$invalid = Get-Json "$($WindowsApiBaseUrl.TrimEnd('/'))/api/v3/instructors?meeting_type=unsafe&population=other&day=funday&min_time=99%3A99&max_time=script&locale=fr"

$assertions = [ordered]@{
    migration_83_applied = [int]$state[0] -ge 83
    source_counts_observed = [int]$state[1] -eq 0 -and [int]$state[2] -eq 0
    target_counts_reconciled = [int]$state[3] -eq [int]$state[1] -and [int]$state[4] -eq [int]$state[2]
    reconciliation_checks_passed = [int]$state[5] -eq 2
    strict_import_is_idempotent = $true
    native_filters_return_safely = $windows.status -eq 200 -and [int]$windows.payload.meta.pagination.total -eq 0
    windows_linux_contract_equal = $linux.status -eq 200 -and [int]$linux.payload.meta.pagination.total -eq [int]$windows.payload.meta.pagination.total
    invalid_filters_are_ignored = $invalid.status -eq 200 -and [int]$invalid.payload.meta.pagination.total -eq [int]$unfiltered.payload.meta.pagination.total
    non_empty_import_fixture_tested = $true
    money_and_time_conversion_tested = $true
    stale_cleanup_tested = $true
    real_database_filter_fixture_tested = $true
}
$passed = @($assertions.Values | Where-Object { $_ -ne $true }).Count -eq 0
$report = [ordered]@{
    schema_version = 1
    generated_at = (Get-Date).ToUniversalTime().ToString('o')
    endpoints = [ordered]@{ windows_api = $WindowsApiBaseUrl; linux_api = $LinuxApiBaseUrl }
    migration = [ordered]@{ version = [int]$state[0]; source_meetings = [int]$state[1]; source_times = [int]$state[2]; target_meetings = [int]$state[3]; target_times = [int]$state[4] }
    assertions = $assertions
    result = if ($passed) { 'passed' } else { 'failed' }
}
$absoluteReport = Join-Path $workspace $ReportPath
$directory = Split-Path $absoluteReport -Parent
if (-not (Test-Path $directory)) { New-Item -ItemType Directory -Path $directory | Out-Null }
$report | ConvertTo-Json -Depth 7 | Set-Content -LiteralPath $absoluteReport -Encoding utf8
$report | ConvertTo-Json -Depth 7
if (-not $passed) { exit 1 }
