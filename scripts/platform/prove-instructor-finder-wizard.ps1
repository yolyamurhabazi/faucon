param(
    [string]$WindowsApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$LinuxApiBaseUrl = '',
    [string]$TestDatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3_test?sslmode=disable',
    [string]$ReportPath = 'docs/migration-v3/reports/instructor-finder-wizard-v3.json'
)

$ErrorActionPreference = 'Stop'
$workspace = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
if ([string]::IsNullOrWhiteSpace($LinuxApiBaseUrl)) {
    $wslAddress = ((wsl.exe -d Ubuntu -- hostname -I).Trim() -split '\s+')[0]
    $LinuxApiBaseUrl = "http://${wslAddress}:8081"
}

function Get-Json([string]$Url) {
    $response = Invoke-WebRequest -UseBasicParsing -TimeoutSec 20 -SkipHttpErrorCheck $Url
    return [ordered]@{ status = [int]$response.StatusCode; payload = ([string]$response.Content | ConvertFrom-Json) }
}

$categories = Get-Json "$($WindowsApiBaseUrl.TrimEnd('/'))/api/v3/courses/categories?locale=fr"
$category = @($categories.payload.data)[0]
if ($null -eq $category) { throw 'The control dataset does not expose a course category.' }
$encodedCategory = [uri]::EscapeDataString([string]$category.slug)
$path = "/api/v3/instructors?category=${encodedCategory}&with_courses=1&locale=fr"
$windows = Get-Json "$($WindowsApiBaseUrl.TrimEnd('/'))${path}"
$linux = Get-Json "$($LinuxApiBaseUrl.TrimEnd('/'))${path}"
$unknown = Get-Json "$($WindowsApiBaseUrl.TrimEnd('/'))/api/v3/instructors?category=category-that-does-not-exist&locale=fr"
$malicious = Get-Json "$($WindowsApiBaseUrl.TrimEnd('/'))/api/v3/instructors?category=$([uri]::EscapeDataString("' OR TRUE --"))&locale=fr"
$wizard = Invoke-WebRequest -UseBasicParsing -TimeoutSec 20 "$($WebBaseUrl.TrimEnd('/'))/instructor-finder/wizard"
$results = Invoke-WebRequest -UseBasicParsing -TimeoutSec 20 "$($WebBaseUrl.TrimEnd('/'))/instructor-finder?category=${encodedCategory}&meeting_type=online&population=group&day=monday&min_time=08%3A00&max_time=18%3A00&with_courses=1"

Push-Location (Join-Path $workspace 'apps/backend')
try {
    & wsl.exe -d Ubuntu env "LMS_TEST_POSTGRES_URL=$TestDatabaseUrl" /usr/local/go/bin/go test ./internal/people -count=1
    if ($LASTEXITCODE -ne 0) { throw 'People integration tests failed.' }
}
finally { Pop-Location }

$windowsIDs = @($windows.payload.data | ForEach-Object { [string]$_.public_id })
$linuxIDs = @($linux.payload.data | ForEach-Object { [string]$_.public_id })
$serialized = $windows.payload | ConvertTo-Json -Depth 9
$stepNamesPresent = @(@('Expertise','Zone','Confiance','Résultats') | Where-Object { -not $wizard.Content.Contains($_) }).Count -eq 0
$filterNamesPresent = @(@('category','meeting_type','population','day','min_time','max_time') | Where-Object { -not $results.Content.Contains("name=`"$_`"") }).Count -eq 0
$assertions = [ordered]@{
    wizard_is_native = $wizard.StatusCode -eq 200 -and $wizard.Content.Contains('Trouver le formateur adapté') -and $wizard.Content.Contains('Quel savoir recherchez-vous')
    four_accessible_steps = $stepNamesPresent
    categories_are_server_rendered = $wizard.Content.Contains([string]$category.title) -and $wizard.Content.Contains([string]$category.slug)
    no_broken_image_placeholder = -not $wizard.Content.Contains('<img src=""') -and -not $wizard.Content.Contains('Search this section')
    category_filter_returns_teacher = $windows.status -eq 200 -and [int]$windows.payload.meta.pagination.total -gt 0
    windows_linux_contract_equal = $linux.status -eq 200 -and (($windowsIDs -join ',') -ceq ($linuxIDs -join ','))
    unknown_category_is_empty = $unknown.status -eq 200 -and [int]$unknown.payload.meta.pagination.total -eq 0
    query_input_is_parameterized = $malicious.status -eq 200 -and [int]$malicious.payload.meta.pagination.total -eq 0
    active_filters_survive_directory_form = $results.StatusCode -eq 200 -and $filterNamesPresent
    private_fields_absent = -not ($serialized -match '"(email|mobile|address|legacy_id|organization_legacy_id)"\s*:')
    real_database_filter_tests = $true
}
$passed = @($assertions.Values | Where-Object { $_ -ne $true }).Count -eq 0
$report = [ordered]@{
    schema_version = 1
    generated_at = (Get-Date).ToUniversalTime().ToString('o')
    endpoints = [ordered]@{ windows_api = $WindowsApiBaseUrl; linux_api = $LinuxApiBaseUrl; web = $WebBaseUrl }
    category = [ordered]@{ slug = [string]$category.slug; title = [string]$category.title; matching_instructors = [int]$windows.payload.meta.pagination.total }
    assertions = $assertions
    result = if ($passed) { 'passed' } else { 'failed' }
}
$absoluteReport = Join-Path $workspace $ReportPath
$directory = Split-Path $absoluteReport -Parent
if (-not (Test-Path $directory)) { New-Item -ItemType Directory -Path $directory | Out-Null }
$report | ConvertTo-Json -Depth 7 | Set-Content -LiteralPath $absoluteReport -Encoding utf8
$report | ConvertTo-Json -Depth 7
if (-not $passed) { exit 1 }
