param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ReportPath = 'docs/migration-v3/reports/global-search-v3.json',
    [string]$DatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$wslAddress = ((wsl -d Ubuntu -- hostname -I).Trim() -split '\s+')[0]
if ([string]::IsNullOrWhiteSpace($wslAddress)) { throw 'Unable to resolve the Ubuntu WSL address.' }
$apiBaseUrl = "http://${wslAddress}:8081"

function Invoke-JsonRequest {
    param([string]$Uri, [int[]]$ExpectedStatus = @(200))

    $response = Invoke-WebRequest -Uri $Uri -Headers @{ Accept = 'application/json' } -UseBasicParsing -SkipHttpErrorCheck
    $status = [int]$response.StatusCode
    if ($status -notin $ExpectedStatus) { throw "Unexpected HTTP ${status} from ${Uri}." }
    return [ordered]@{ Status = $status; Headers = $response.Headers; Payload = ([string]$response.Content | ConvertFrom-Json) }
}

function Get-ResultKeys($Payload) {
    return @($Payload.data.groups | ForEach-Object {
        $type = $_.type
        @($_.items | ForEach-Object { "${type}:$($_.public_id)" })
    }) | Sort-Object
}

$direct = Invoke-JsonRequest -Uri "$apiBaseUrl/api/v3/search?q=de&locale=fr&per_type=6"
$throughNext = Invoke-JsonRequest -Uri "$WebBaseUrl/api/v3/search?q=de&locale=fr&per_type=6"
$filtered = Invoke-JsonRequest -Uri "$apiBaseUrl/api/v3/search?q=learn&type=startups&locale=fr"
$short = Invoke-JsonRequest -Uri "$apiBaseUrl/api/v3/search?q=d" -ExpectedStatus @(422)
$unsupported = Invoke-JsonRequest -Uri "$apiBaseUrl/api/v3/search?q=learn&type=private" -ExpectedStatus @(422)
$empty = Invoke-JsonRequest -Uri "$apiBaseUrl/api/v3/search"
$page = Invoke-WebRequest -Uri "$WebBaseUrl/search?q=de" -UseBasicParsing

$directKeys = @(Get-ResultKeys $direct.Payload)
$nextKeys = @(Get-ResultKeys $throughNext.Payload)
$sameResults = ($directKeys -join '|') -ceq ($nextKeys -join '|')
$filteredGroups = @($filtered.Payload.data.groups)
$filterValid = $filteredGroups.Count -gt 0 -and @($filteredGroups | Where-Object { $_.type -ne 'startups' }).Count -eq 0
$pageValid = [int]$page.StatusCode -eq 200 -and $page.Content.Contains('Recherche globale') -and $page.Content.Contains('Trouvez tout depuis un seul espace')

Push-Location (Join-Path $root 'apps\backend')
try {
    & wsl env "LMS_TEST_POSTGRES_URL=$DatabaseUrl" /usr/local/go/bin/go test ./internal/discovery -count=1
    if ($LASTEXITCODE -ne 0) { throw 'The discovery privacy integration tests failed.' }
}
finally {
    Pop-Location
}

$report = [ordered]@{
    schema_version = 1
    generated_at = (Get-Date).ToUniversalTime().ToString('o')
    endpoints = [ordered]@{
        go_api = "$apiBaseUrl/api/v3/search"
        next_bff = "$WebBaseUrl/api/v3/search"
        next_page = "$WebBaseUrl/search"
    }
    representative_query = [ordered]@{
        query = 'de'
        total = [int]$direct.Payload.data.total
        groups = @($direct.Payload.data.groups | ForEach-Object { [ordered]@{ type = $_.type; count = [int]$_.count; returned = @($_.items).Count } })
        direct_status = $direct.Status
        bff_status = $throughNext.Status
        identical_public_results = $sameResults
    }
    validation = [ordered]@{
        type_filter_status = $filtered.Status
        type_filter_only_requested_group = $filterValid
        one_character_status = $short.Status
        unsupported_type_status = $unsupported.Status
        empty_query_status = $empty.Status
        empty_query_total = [int]$empty.Payload.data.total
    }
    rendering = [ordered]@{
        status = [int]$page.StatusCode
        bytes = [int64]$page.RawContentLength
        server_rendered_search = $pageValid
    }
    security = [ordered]@{
        public_identifiers_only = (@($direct.Payload.data.groups.items | Where-Object { $_.public_id -notmatch '^[0-9a-f-]{36}$' }).Count -eq 0)
        private_visibility_and_blocking_integration_tests = 'passed'
        bff_cache_control = [string]$throughNext.Headers['Cache-Control']
    }
}

if (-not $direct.Payload.success -or -not $throughNext.Payload.success -or -not $sameResults -or -not $filterValid `
    -or $short.Payload.error.code -ne 'validation_error' -or $unsupported.Payload.error.code -ne 'validation_error' `
    -or [int]$empty.Payload.data.total -ne 0 -or -not $pageValid -or -not $report.security.public_identifiers_only) {
    throw 'The global search runtime proof is incomplete.'
}

$destination = Join-Path $root $ReportPath
New-Item -ItemType Directory -Force -Path (Split-Path $destination) | Out-Null
$report | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $destination -Encoding UTF8
$checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
[ordered]@{
    report = $destination
    sha256 = $checksum
    total = $report.representative_query.total
    groups = @($report.representative_query.groups).Count
    api_bff_parity = $sameResults
    rendering = $pageValid
    security = $report.security.private_visibility_and_blocking_integration_tests
} | ConvertTo-Json -Depth 5
