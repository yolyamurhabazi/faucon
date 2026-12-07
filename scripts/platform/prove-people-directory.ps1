param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ReportPath = 'docs/migration-v3/reports/people-directory-v3.json',
    [string]$DatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3_test?sslmode=disable'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$wslAddress = ((wsl -d Ubuntu -- hostname -I).Trim() -split '\s+')[0]
if ([string]::IsNullOrWhiteSpace($wslAddress)) { throw 'Unable to resolve the Ubuntu WSL address.' }
$apiBaseUrl = "http://${wslAddress}:8081"

function Invoke-Json([string]$Uri) {
    $response = Invoke-WebRequest -Uri $Uri -Headers @{ Accept = 'application/json' } -UseBasicParsing -SkipHttpErrorCheck
    if ([int]$response.StatusCode -ne 200) { throw "Unexpected HTTP $($response.StatusCode) from ${Uri}." }
    return [ordered]@{ Status = [int]$response.StatusCode; Payload = ([string]$response.Content | ConvertFrom-Json) }
}

$instructors = Invoke-Json "$apiBaseUrl/api/v3/instructors?locale=fr"
$organizations = Invoke-Json "$apiBaseUrl/api/v3/organizations?locale=fr"
if (@($instructors.Payload.data).Count -eq 0 -or @($organizations.Payload.data).Count -eq 0) {
    throw 'The migrated control dataset must expose at least one instructor and one organization.'
}
$teacher = @($instructors.Payload.data)[0]
$organization = @($organizations.Payload.data)[0]
$teacherDetail = Invoke-Json "$apiBaseUrl/api/v3/people/$([uri]::EscapeDataString($teacher.username))?locale=fr"
$organizationDetail = Invoke-Json "$apiBaseUrl/api/v3/people/$([uri]::EscapeDataString($organization.username))?locale=fr"
$teacherFilter = Invoke-Json "$apiBaseUrl/api/v3/instructors?search=$([uri]::EscapeDataString($teacher.display_name))&with_courses=1&sort=title&locale=fr"
$globalTeacher = Invoke-Json "$apiBaseUrl/api/v3/search?q=$([uri]::EscapeDataString($teacher.display_name))&type=instructors&locale=fr"

$instructorsPage = Invoke-WebRequest -Uri "$WebBaseUrl/instructors" -UseBasicParsing
$organizationsPage = Invoke-WebRequest -Uri "$WebBaseUrl/organizations" -UseBasicParsing
$teacherPage = Invoke-WebRequest -Uri "$WebBaseUrl/users/$([uri]::EscapeDataString($teacher.username))/profile" -UseBasicParsing
$organizationPage = Invoke-WebRequest -Uri "$WebBaseUrl/users/$([uri]::EscapeDataString($organization.username))/profile" -UseBasicParsing

$privateNames = @('email', 'mobile', 'address', 'legacy_id', 'organization_legacy_id')
$teacherProperties = @($teacherDetail.Payload.data.PSObject.Properties.Name)
$organizationProperties = @($organizationDetail.Payload.data.PSObject.Properties.Name)
$privateLeak = @($privateNames | Where-Object { $_ -in $teacherProperties -or $_ -in $organizationProperties })

Push-Location (Join-Path $root 'apps\backend')
try {
    & wsl env "LMS_TEST_POSTGRES_URL=$DatabaseUrl" /usr/local/go/bin/go test ./internal/people -count=1
    if ($LASTEXITCODE -ne 0) { throw 'The people visibility and blocking integration tests failed.' }
}
finally {
    Pop-Location
}

$report = [ordered]@{
    schema_version = 1
    generated_at = (Get-Date).ToUniversalTime().ToString('o')
    endpoints = [ordered]@{ api = $apiBaseUrl; web = $WebBaseUrl }
    catalog = [ordered]@{
        instructors_status = $instructors.Status
        instructors_total = [int]$instructors.Payload.meta.pagination.total
        organizations_status = $organizations.Status
        organizations_total = [int]$organizations.Payload.meta.pagination.total
        filtered_instructor_total = [int]$teacherFilter.Payload.meta.pagination.total
        global_search_instructor_total = [int]$globalTeacher.Payload.data.total
    }
    detail = [ordered]@{
        instructor_status = $teacherDetail.Status
        instructor_public_id = [string]$teacher.public_id
        instructor_courses = @($teacherDetail.Payload.data.courses).Count
        organization_status = $organizationDetail.Status
        organization_public_id = [string]$organization.public_id
        organization_courses = @($organizationDetail.Payload.data.courses).Count
        private_fields_exposed = $privateLeak
    }
    rendering = [ordered]@{
        instructors_status = [int]$instructorsPage.StatusCode
        organizations_status = [int]$organizationsPage.StatusCode
        instructor_profile_status = [int]$teacherPage.StatusCode
        organization_profile_status = [int]$organizationPage.StatusCode
        instructor_name_present = $teacherPage.Content.Contains([string]$teacher.display_name)
        organization_name_present = $organizationPage.Content.Contains([string]$organization.display_name)
        broken_image_markup_absent = -not $instructorsPage.Content.Contains('<img src=""') -and -not $organizationsPage.Content.Contains('<img src=""')
    }
    security = [ordered]@{
        private_fields_absent = $privateLeak.Count -eq 0
        banned_and_blocked_integration_tests = 'passed'
        public_identifiers_are_uuid = [string]$teacher.public_id -match '^[0-9a-f-]{36}$' -and [string]$organization.public_id -match '^[0-9a-f-]{36}$'
    }
}

if ($report.catalog.filtered_instructor_total -lt 1 -or $report.catalog.global_search_instructor_total -lt 1 `
    -or $report.detail.instructor_courses -lt 1 -or -not $report.rendering.instructor_name_present `
    -or -not $report.rendering.organization_name_present -or -not $report.rendering.broken_image_markup_absent `
    -or -not $report.security.private_fields_absent -or -not $report.security.public_identifiers_are_uuid) {
    throw 'The public people directory runtime proof is incomplete.'
}

$destination = Join-Path $root $ReportPath
New-Item -ItemType Directory -Force -Path (Split-Path $destination) | Out-Null
$report | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $destination -Encoding UTF8
$checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
[ordered]@{
    report = $destination
    sha256 = $checksum
    instructors = $report.catalog.instructors_total
    organizations = $report.catalog.organizations_total
    instructor_courses = $report.detail.instructor_courses
    private_fields = $report.detail.private_fields_exposed.Count
    rendering = "$($report.rendering.instructors_status)|$($report.rendering.organizations_status)|$($report.rendering.instructor_profile_status)|$($report.rendering.organization_profile_status)"
    security = $report.security.banned_and_blocked_integration_tests
} | ConvertTo-Json -Depth 5
