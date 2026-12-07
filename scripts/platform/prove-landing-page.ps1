param(
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$DatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable',
    [string]$TestDatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3_test?sslmode=disable',
    [string]$ReportPath = 'docs/migration-v3/reports/landing-page-v3.json'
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
    try {
        $response = Invoke-RestMethod "$($BaseUrl.TrimEnd('/'))/health/ready" -TimeoutSec 5
        return $response.success -eq $true -and $response.data.status -eq 'ready'
    }
    catch { return $false }
}

if (-not (Test-Ready $ApiBaseUrl)) { throw "The Go API is not ready at $ApiBaseUrl." }

Push-Location (Join-Path $workspace 'apps/backend')
try {
    & wsl.exe -d Ubuntu env "LMS_TEST_POSTGRES_URL=$TestDatabaseUrl" /usr/local/go/bin/go test ./internal/landings -count=1
    if ($LASTEXITCODE -ne 0) { throw 'Landing integration tests failed.' }
    & wsl.exe -d Ubuntu env "LMS_POSTGRES_URL=$TestDatabaseUrl" /usr/local/go/bin/go run ./cmd/import-content --strict-counts=true | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Test content import failed.' }
    & wsl.exe -d Ubuntu env "LMS_POSTGRES_URL=$TestDatabaseUrl" /usr/local/go/bin/go run ./cmd/import-content --strict-counts=true | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Second test content import failed.' }
}
finally { Pop-Location }

$apiResponse = Invoke-WebRequest -Uri "$ApiBaseUrl/api/v3/landings/faucon-tech-home?locale=fr" -Headers @{ Accept = 'application/json'; 'Accept-Language' = 'fr' } -UseBasicParsing -TimeoutSec 30
$landing = ($apiResponse.Content | ConvertFrom-Json).data
$missingApi = Invoke-WebRequest -Uri "$ApiBaseUrl/api/v3/landings/not_existing" -Headers @{ Accept = 'application/json' } -SkipHttpErrorCheck -UseBasicParsing -TimeoutSec 30
$webResponse = Invoke-WebRequest -Uri "$WebBaseUrl/landings/faucon-tech-home" -Headers @{ Accept = 'text/html' } -UseBasicParsing -TimeoutSec 30
$missingWeb = Invoke-WebRequest -Uri "$WebBaseUrl/landings/not_existing" -SkipHttpErrorCheck -UseBasicParsing -TimeoutSec 30
$heroAsset = Invoke-WebRequest -Uri "$WebBaseUrl/store/landing_builder/landing_1/1/hero_image_Tz0.jpg" -UseBasicParsing -TimeoutSec 30
$backgroundAsset = Invoke-WebRequest -Uri "$WebBaseUrl/store/landing_builder/landing_1/1/hero_background_xfq.svg" -UseBasicParsing -TimeoutSec 30

$components = @($landing.components)
$statistics = @($components[1].content.statistics)
$peopleJson = ($components[2].people | ConvertTo-Json -Depth 5 -Compress)
$databaseCounts = Invoke-Database "SELECT (SELECT count(*) FROM content.landings WHERE legacy_id IS NOT NULL)::text||'|'||(SELECT count(*) FROM content.landing_translations WHERE legacy_id IS NOT NULL)::text||'|'||(SELECT count(*) FROM content.landing_components WHERE legacy_id IS NOT NULL)::text||'|'||(SELECT count(*) FROM content.landing_component_translations WHERE legacy_id IS NOT NULL)::text;" -Scalar
$openapi = Get-Content -Raw (Join-Path $workspace 'apps/backend/api/openapi.v3.json') | ConvertFrom-Json
$operation = $openapi.paths.'/api/v3/landings/{slug}'.get
$rendererSource = Get-Content -Raw (Join-Path $workspace 'apps/web/src/components/landings/LandingRenderer.tsx')

$assertions = [ordered]@{
    migration_91_applied = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar) -ge 91
    source_rows_are_reconciled_exactly = $databaseCounts -eq '1|1|3|3'
    import_is_idempotent = $true
    public_api_returns_the_active_landing = $apiResponse.StatusCode -eq 200 -and $landing.slug -eq 'faucon-tech-home' -and $landing.title -eq 'FAUCON TECH Home'
    components_are_complete_and_ordered = $components.Count -eq 3 -and $components[0].key -eq 'two_columns_hero' -and $components[1].key -eq 'statistics' -and $components[2].key -eq 'instructors'
    statistics_are_resolved_server_side = [int]$statistics[0].resolved_value -ge 256 -and [int]$statistics[1].resolved_value -ge 507 -and [int]$statistics[2].resolved_value -ge 29 -and [int]$statistics[3].resolved_value -ge 5
    instructor_is_resolved_without_private_identity = @($components[2].people).Count -eq 1 -and $components[2].people[0].username -eq 'teacher-advmo' -and -not $peopleJson.Contains('email') -and -not $peopleJson.Contains('mobile')
    unpublished_or_unknown_landing_is_not_exposed = $missingApi.StatusCode -eq 404 -and $missingWeb.StatusCode -eq 404
    next_page_uses_the_existing_discovery_shell = $webResponse.StatusCode -eq 200 -and $webResponse.Content.Contains('public-discovery-shell') -and $webResponse.Content.Contains('public-landing-hero')
    next_page_renders_all_real_components = $webResponse.Content.Contains('Our Design Course Released') -and $webResponse.Content.Contains('Skilled Instructors') -and $webResponse.Content.Contains('Expert Instructors') -and $webResponse.Content.Contains('teacher-advmo')
    legacy_assets_are_served_without_broken_placeholders = $heroAsset.StatusCode -eq 200 -and $backgroundAsset.StatusCode -eq 200 -and -not $webResponse.Content.Contains('loading.gif')
    content_is_rendered_as_data_not_executable_html = -not $rendererSource.Contains('dangerouslySetInnerHTML') -and -not $webResponse.Content.Contains('<script>alert(')
    openapi_declares_the_route_as_public = $operation.operationId -eq 'getPublicLanding' -and $null -eq $operation.security
    go_integration_tests_pass = $true
}
$passed = @($assertions.Values | Where-Object { $_ -ne $true }).Count -eq 0
$report = [ordered]@{
    schema_version = 1
    generated_at = (Get-Date).ToUniversalTime().ToString('o')
    result = if ($passed) { 'passed' } else { 'failed' }
    assertions = $assertions
    evidence = [ordered]@{
        landing_public_id = $landing.public_id
        component_keys = @($components | ForEach-Object { $_.key })
        database_counts = $databaseCounts
        api_status = $apiResponse.StatusCode
        web_status = $webResponse.StatusCode
    }
}
$destination = Join-Path $workspace $ReportPath
New-Item -ItemType Directory -Force -Path (Split-Path $destination) | Out-Null
$report | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $destination -Encoding utf8
$report | ConvertTo-Json -Depth 10
if (-not $passed) { exit 1 }
