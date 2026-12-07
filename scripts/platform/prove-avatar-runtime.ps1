param(
    [string]$WindowsApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$LinuxApiBaseUrl = '',
    [string]$ReportPath = 'docs/migration-v3/reports/avatar-runtime-v3.json'
)

$ErrorActionPreference = 'Stop'
$workspace = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
if ([string]::IsNullOrWhiteSpace($LinuxApiBaseUrl)) {
    $wslAddress = ((wsl.exe -d Ubuntu -- hostname -I).Trim() -split '\s+')[0]
    $LinuxApiBaseUrl = "http://${wslAddress}:8081"
}

function Request([string]$Url) {
    return Invoke-WebRequest -UseBasicParsing -TimeoutSec 20 $Url
}

$query = 'name=Aubin%20Murhaba&size=96&length=2&background=%23112233&color=fedcba'
$windows = Request "$($WindowsApiBaseUrl.TrimEnd('/'))/api/v3/avatars/generated?$query"
$linux = Request "$($LinuxApiBaseUrl.TrimEnd('/'))/api/v3/avatars/generated?$query"
$next = Request "$($WebBaseUrl.TrimEnd('/'))/getDefaultAvatar?$query"
$known = Request "$($WindowsApiBaseUrl.TrimEnd('/'))/api/v3/avatars/3?size=64"
$knownNext = Request "$($WebBaseUrl.TrimEnd('/'))/getDefaultAvatar?item=3&size=64"
$escaped = Request "$($WindowsApiBaseUrl.TrimEnd('/'))/api/v3/avatars/generated?name=Aubin%20%3Cscript%3E&length=2&size=900"
$invalid = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck "$($WindowsApiBaseUrl.TrimEnd('/'))/api/v3/avatars/not-valid"

$assertions = [ordered]@{
    windows_svg = $windows.StatusCode -eq 200 -and $windows.Headers.'Content-Type' -match '^image/svg\+xml' -and $windows.Content.Contains('width="96"') -and $windows.Content.Contains('>AM</text>')
    linux_contract_equal = $linux.StatusCode -eq 200 -and $linux.Content -ceq $windows.Content -and $linux.Headers.ETag -ceq $windows.Headers.ETag
    next_legacy_contract_equal = $next.StatusCode -eq 200 -and $next.Content -ceq $windows.Content -and $next.Headers.ETag -ceq $windows.Headers.ETag
    requested_palette_preserved = $windows.Content.Contains('fill="#112233"') -and $windows.Content.Contains('fill="#fedcba"')
    known_legacy_account_supported = $known.StatusCode -eq 200 -and $known.Content.Contains('>T</text>') -and $knownNext.Content -ceq $known.Content
    dimensions_bounded = $escaped.Content.Contains('width="512"') -and $escaped.Content.Contains('height="512"')
    xml_injection_escaped = -not $escaped.Content.Contains('<script>') -and $escaped.Content.Contains('&lt;')
    immutable_cache = $windows.Headers.'Cache-Control' -match 'max-age=86400' -and $windows.Headers.'Cache-Control' -match 'immutable'
    restrictive_svg_policy = $windows.Headers.'Content-Security-Policy' -match "default-src 'none'" -and $next.Headers.'X-Content-Type-Options' -eq 'nosniff'
    invalid_identifier_hidden = $invalid.StatusCode -eq 404
    private_fields_absent = -not $known.Content.Contains('email') -and -not $known.Content.Contains('mobile') -and -not $known.Content.Contains('legacy_id')
}
$passed = @($assertions.Values | Where-Object { $_ -ne $true }).Count -eq 0
$report = [ordered]@{
    schema_version = 1
    generated_at = (Get-Date).ToUniversalTime().ToString('o')
    windows_api = $WindowsApiBaseUrl
    linux_api = $LinuxApiBaseUrl
    web = $WebBaseUrl
    assertions = $assertions
    result = if ($passed) { 'passed' } else { 'failed' }
}
$absoluteReport = Join-Path $workspace $ReportPath
$directory = Split-Path $absoluteReport -Parent
if (-not (Test-Path $directory)) { New-Item -ItemType Directory -Path $directory | Out-Null }
$report | ConvertTo-Json -Depth 6 | Set-Content -LiteralPath $absoluteReport -Encoding utf8
$report | ConvertTo-Json -Depth 6
if (-not $passed) { exit 1 }
