param(
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$DatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable',
    [string]$TestDatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3_test?sslmode=disable',
    [string]$ReportPath = 'docs/migration-v3/reports/public-configuration-v3.json'
)

$ErrorActionPreference = 'Stop'
$workspace = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path

function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('-d', 'Ubuntu', '--', 'env', 'PGPASSWORD=lms_local_only_change_me', '/usr/bin/psql', $DatabaseUrl, '-v', 'ON_ERROR_STOP=1', '-q')
    if ($Scalar) { $arguments += @('-A', '-t') }
    $arguments += @('-c', $Sql)
    $output = & wsl.exe @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    return $output
}

function Test-Ready([string]$BaseUrl) {
    try { $response = Invoke-RestMethod "$($BaseUrl.TrimEnd('/'))/health/ready" -TimeoutSec 5; return $response.success -eq $true -and $response.data.status -eq 'ready' }
    catch { return $false }
}

if (-not (Test-Ready $ApiBaseUrl)) { throw "The Go API is not ready at $ApiBaseUrl." }
Push-Location (Join-Path $workspace 'apps/backend')
try {
    & wsl.exe -d Ubuntu env "LMS_TEST_POSTGRES_URL=$TestDatabaseUrl" /usr/local/go/bin/go test ./internal/configuration -count=1
    if ($LASTEXITCODE -ne 0) { throw 'Configuration tests failed.' }
    & wsl.exe -d Ubuntu env "LMS_POSTGRES_URL=$TestDatabaseUrl" /usr/local/go/bin/go run ./cmd/import-configuration --strict-counts=true | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Test configuration import failed.' }
    & wsl.exe -d Ubuntu env "LMS_POSTGRES_URL=$TestDatabaseUrl" /usr/local/go/bin/go run ./cmd/import-configuration --strict-counts=true | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Second test configuration import failed.' }
}
finally { Pop-Location }

$apiResponse = Invoke-WebRequest -Uri "$ApiBaseUrl/api/v3/configuration/public?locale=fr" -Headers @{ Accept = 'application/json'; 'Accept-Language' = 'fr' } -UseBasicParsing -TimeoutSec 30
$payload = $apiResponse.Content | ConvertFrom-Json
$configuration = $payload.data
$page = Invoke-WebRequest -Uri "$WebBaseUrl/landings/faucon-tech-home" -Headers @{ Accept = 'text/html' } -UseBasicParsing -TimeoutSec 30
$databaseCounts = Invoke-Database "SELECT (SELECT count(*) FROM configuration.settings WHERE legacy_id IS NOT NULL)::text||'|'||(SELECT count(*) FROM configuration.setting_translations WHERE legacy_id IS NOT NULL)::text||'|'||(SELECT count(*) FROM configuration.theme_assets WHERE legacy_id IS NOT NULL)::text||'|'||(SELECT count(*) FROM configuration.theme_shells WHERE legacy_id IS NOT NULL)::text||'|'||(SELECT count(*) FROM configuration.theme_shell_translations WHERE legacy_id IS NOT NULL)::text||'|'||(SELECT count(*) FROM configuration.themes WHERE legacy_id IS NOT NULL)::text;" -Scalar
$openapi = Get-Content -Raw (Join-Path $workspace 'apps/backend/api/openapi.v3.json') | ConvertFrom-Json
$rawPublic = $apiResponse.Content

$assertions = [ordered]@{
    migration_92_applied = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar) -ge 92
    source_rows_are_reconciled_exactly = $databaseCounts -eq '10|10|2|2|2|1'
    import_is_idempotent = $true
    public_configuration_is_available = $apiResponse.StatusCode -eq 200 -and $payload.success -eq $true
    source_brand_is_preserved = $configuration.brand.name -eq 'FAUCON TECH' -and $configuration.brand.mark -eq '/assets/brand/faucon-tech-mark.png' -and $configuration.brand.default_locale -eq 'en'
    source_theme_is_preserved = $configuration.theme.light_colors.primary -eq '#0170FF' -and $configuration.theme.dark_colors.primary -eq '#4C9AFF' -and $configuration.theme.fonts.main.regular -eq '/assets/default/fonts/montserrat-regular.woff2'
    home_landing_is_linked = $configuration.home_landing_slug -eq 'faucon-tech-home'
    public_boolean_features_are_projected = $configuration.features.public_discovery_shell -eq $true -and $configuration.features.react_home_feed -eq $true -and $configuration.features.freelance_payments -eq $false
    private_settings_never_leave_the_api = -not $rawPublic.Contains('api_key') -and -not $rawPublic.Contains('lms-professional-v2-local') -and -not $rawPublic.Contains('admin@example.com')
    unsafe_or_unneeded_contact_data_is_not_exposed = -not $rawPublic.Contains('site_email') -and -not $rawPublic.Contains('hello@rocketlms.com') -and -not $rawPublic.Contains('+1 302')
    next_shell_consumes_brand_and_css_variables = $page.StatusCode -eq 200 -and $page.Content.Contains('aria-label="FAUCON TECH"') -and $page.Content.Contains('--platform-light-primary:#0170FF') -and $page.Content.Contains('2026 FAUCON TECH. All rights reserved.')
    openapi_declares_public_access = $openapi.paths.'/api/v3/configuration/public'.get.operationId -eq 'getPublicConfiguration' -and $null -eq $openapi.paths.'/api/v3/configuration/public'.get.security
    go_configuration_tests_pass = $true
}
$passed = @($assertions.Values | Where-Object { $_ -ne $true }).Count -eq 0
$report = [ordered]@{
    schema_version = 1
    generated_at = (Get-Date).ToUniversalTime().ToString('o')
    result = if ($passed) { 'passed' } else { 'failed' }
    assertions = $assertions
    evidence = [ordered]@{ database_counts = $databaseCounts; brand = $configuration.brand.name; theme = $configuration.theme.title; home_landing = $configuration.home_landing_slug; public_feature_count = @($configuration.features.psobject.Properties).Count }
}
$destination = Join-Path $workspace $ReportPath
New-Item -ItemType Directory -Force -Path (Split-Path $destination) | Out-Null
$report | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $destination -Encoding utf8
$report | ConvertTo-Json -Depth 10
if (-not $passed) { exit 1 }
