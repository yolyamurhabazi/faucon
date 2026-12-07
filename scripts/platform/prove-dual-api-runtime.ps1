param(
    [string]$WindowsApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$Distribution = 'Ubuntu',
    [string]$ReportPath = 'docs/migration-v3/reports/dual-api-runtime-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$wslAddress = ((wsl.exe -d $Distribution -- hostname -I).Trim() -split '\s+')[0]
if ([string]::IsNullOrWhiteSpace($wslAddress)) { throw "Unable to resolve the $Distribution WSL address." }

$windowsBase = $WindowsApiBaseUrl.TrimEnd('/')
$wslBase = "http://${wslAddress}:8081"
$webBase = $WebBaseUrl.TrimEnd('/')

function Read-Json([string]$Url) {
    $response = Invoke-WebRequest -UseBasicParsing $Url -TimeoutSec 15
    if ([int]$response.StatusCode -ne 200) { throw "Unexpected status $($response.StatusCode) for $Url" }
    return $response.Content | ConvertFrom-Json
}

function Read-FeedIds([string]$BaseUrl) {
    $payload = Read-Json "$BaseUrl/api/v3/social/feed?per_page=5"
    if ($payload.success -ne $true) { throw "The social feed failed at $BaseUrl." }
    return @($payload.data.posts | Select-Object -First 5 | ForEach-Object { [string]$_.public_id })
}

$windowsHealth = Read-Json "$windowsBase/health/ready"
$wslHealth = Read-Json "$wslBase/health/ready"
$webHealth = Read-Json "$webBase/api/health"
$windowsIds = @(Read-FeedIds $windowsBase)
$wslIds = @(Read-FeedIds $wslBase)
$webFeed = Read-Json "$webBase/api/v3/social/feed?per_page=1"

$sameFeed = $windowsIds.Count -gt 0 -and ($windowsIds -join '|') -eq ($wslIds -join '|')
$windowsReady = $windowsHealth.success -eq $true -and $windowsHealth.data.status -eq 'ready' -and $windowsHealth.data.dependencies.postgres -eq 'ready' -and $windowsHealth.data.dependencies.redis -eq 'ready'
$wslReady = $wslHealth.success -eq $true -and $wslHealth.data.status -eq 'ready' -and $wslHealth.data.dependencies.postgres -eq 'ready' -and $wslHealth.data.dependencies.redis -eq 'ready'
$webReady = $webHealth.success -eq $true -and $webHealth.data.status -eq 'live' -and $webFeed.success -eq $true -and @($webFeed.data.posts).Count -gt 0
$passed = $windowsReady -and $wslReady -and $webReady -and $sameFeed

$report = [ordered]@{
    schema_version = 1
    generated_at = [DateTime]::UtcNow.ToString('o')
    passed = $passed
    targets = [ordered]@{ windows_api = $windowsBase; wsl_api = $wslBase; next_web = $webBase }
    assertions = [ordered]@{
        windows_dependencies_ready = $windowsReady
        wsl_dependencies_ready = $wslReady
        next_bff_live = $webReady
        shared_social_feed = $sameFeed
        compared_public_ids = $windowsIds
    }
    notes = @(
        'The Windows and WSL API processes remain independent while sharing the migrated PostgreSQL and Redis services.',
        'Only public identifiers are stored in this proof; no account, session, cookie, credential, or private payload is recorded.',
        'Next.js selects the ready Windows API first and falls back to the WSL API when the Windows process is absent.'
    )
}

$destination = Join-Path $root $ReportPath
$report | ConvertTo-Json -Depth 7 | Set-Content -LiteralPath $destination -Encoding utf8
$checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
[ordered]@{ report = $destination; sha256 = $checksum; passed = $passed; assertions = $report.assertions } | ConvertTo-Json -Depth 7
if (-not $passed) { throw 'Dual API runtime proof failed.' }
