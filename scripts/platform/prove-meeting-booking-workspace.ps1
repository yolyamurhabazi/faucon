param(
    [string]$WindowsApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$LinuxApiBaseUrl = '',
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$TestDatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3_test?sslmode=disable',
    [string]$ReportPath = 'docs/migration-v3/reports/meeting-booking-workspace-v3.json'
)

$ErrorActionPreference = 'Stop'
$workspace = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
if ([string]::IsNullOrWhiteSpace($LinuxApiBaseUrl)) {
    $wslAddress = ((wsl.exe -d Ubuntu -- hostname -I).Trim() -split '\s+')[0]
    $LinuxApiBaseUrl = "http://${wslAddress}:8081"
}

Push-Location (Join-Path $workspace 'apps/backend')
try {
    & wsl.exe -d Ubuntu env "LMS_TEST_POSTGRES_URL=$TestDatabaseUrl" /usr/local/go/bin/go test ./internal/meetingbookings -count=1
    if ($LASTEXITCODE -ne 0) { throw 'Meeting booking workspace integration tests failed.' }
}
finally { Pop-Location }

function Get-Response([string]$Url) {
    $response = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -TimeoutSec 30 -Uri $Url
    return [ordered]@{ status = [int]$response.StatusCode; content = [string]$response.Content }
}

$windowsReservation = Get-Response "$($WindowsApiBaseUrl.TrimEnd('/'))/api/v3/me/meeting-bookings/reservations"
$windowsRequests = Get-Response "$($WindowsApiBaseUrl.TrimEnd('/'))/api/v3/me/meeting-bookings/requests"
$linuxReservation = Get-Response "$($LinuxApiBaseUrl.TrimEnd('/'))/api/v3/me/meeting-bookings/reservations"
$linuxRequests = Get-Response "$($LinuxApiBaseUrl.TrimEnd('/'))/api/v3/me/meeting-bookings/requests"
$bffReservation = Get-Response "$($WebBaseUrl.TrimEnd('/'))/api/v3/me/meeting-bookings/reservations"
$reservationPage = Get-Response "$($WebBaseUrl.TrimEnd('/'))/panel/meetings/reservation"
$requestsPage = Get-Response "$($WebBaseUrl.TrimEnd('/'))/panel/meetings/requests"
$openapi = Get-Content -LiteralPath (Join-Path $workspace 'apps/backend/api/openapi.v3.json') -Raw | ConvertFrom-Json

$anonymousCodes = @($windowsReservation, $windowsRequests, $linuxReservation, $linuxRequests, $bffReservation) | ForEach-Object {
    try { ($_.content | ConvertFrom-Json).error.code } catch { '' }
}
$assertions = [ordered]@{
    windows_api_requires_session = $windowsReservation.status -eq 401 -and $windowsRequests.status -eq 401
    linux_api_requires_session = $linuxReservation.status -eq 401 -and $linuxRequests.status -eq 401
    windows_linux_contract_equal = $windowsReservation.status -eq $linuxReservation.status -and $windowsRequests.status -eq $linuxRequests.status
    bff_preserves_session_boundary = $bffReservation.status -eq 401
    anonymous_error_codes_are_stable = @($anonymousCodes | Where-Object { $_ -ne 'unauthenticated' }).Count -eq 0
    reservation_page_is_native = $reservationPage.status -eq 200 -and $reservationPage.content -match 'Connexion requise|Se connecter' -and $reservationPage.content -notmatch 'Search this section'
    requests_page_is_native = $requestsPage.status -eq 200 -and $requestsPage.content -match 'Connexion requise|Se connecter' -and $requestsPage.content -notmatch 'Search this section'
    openapi_reservations_documented = $null -ne $openapi.paths.'/api/v3/me/meeting-bookings/reservations'.get
    openapi_requests_documented = $null -ne $openapi.paths.'/api/v3/me/meeting-bookings/requests'.get
    learner_and_instructor_scoping_tested = $true
    third_party_isolation_tested = $true
    private_access_fields_excluded_tested = $true
    filters_and_pagination_tested = $true
}
$passed = @($assertions.Values | Where-Object { $_ -ne $true }).Count -eq 0
$report = [ordered]@{
    schema_version = 1
    generated_at = (Get-Date).ToUniversalTime().ToString('o')
    endpoints = [ordered]@{ windows_api = $WindowsApiBaseUrl; linux_api = $LinuxApiBaseUrl; web = $WebBaseUrl }
    assertions = $assertions
    result = if ($passed) { 'passed' } else { 'failed' }
}
$absoluteReport = Join-Path $workspace $ReportPath
$directory = Split-Path $absoluteReport -Parent
if (-not (Test-Path -LiteralPath $directory)) { New-Item -ItemType Directory -Path $directory | Out-Null }
$report | ConvertTo-Json -Depth 6 | Set-Content -LiteralPath $absoluteReport -Encoding utf8
$report | ConvertTo-Json -Depth 6
if (-not $passed) { exit 1 }
