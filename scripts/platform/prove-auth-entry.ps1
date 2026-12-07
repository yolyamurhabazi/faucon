param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ReportPath = 'docs/migration-v3/reports/auth-entry-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$handler = [System.Net.Http.HttpClientHandler]::new()
$handler.AllowAutoRedirect = $false
$client = [System.Net.Http.HttpClient]::new($handler)
$client.Timeout = [TimeSpan]::FromSeconds(20)
$base = $WebBaseUrl.TrimEnd('/')

function Read-Entry([string]$Path) {
    $response = $client.GetAsync($base + $Path).GetAwaiter().GetResult()
    try {
        return [ordered]@{
            path = $Path
            status = [int]$response.StatusCode
            location = if ($response.Headers.Location) { [string]$response.Headers.Location } else { $null }
        }
    }
    finally { $response.Dispose() }
}

try {
    $cases = @(
        [ordered]@{ request = '/login?redirect=%2Fjobs'; expected = '/?auth=login&redirect=%2Fjobs' },
        [ordered]@{ request = '/register'; expected = '/?auth=register' },
        [ordered]@{ request = '/forget-password'; expected = '/?auth=forgot' },
        [ordered]@{ request = '/forgot-password'; expected = '/?auth=forgot' },
        [ordered]@{ request = '/verification'; expected = '/?auth=verification' },
        [ordered]@{ request = '/login?redirect=https%3A%2F%2Fevil.example%2Fsteal'; expected = '/?auth=login' }
    )
    $results = foreach ($case in $cases) {
        $actual = Read-Entry $case.request
        $passed = $actual.status -eq 307 -and $actual.location -eq $case.expected
        [ordered]@{ request = $case.request; status = $actual.status; location = $actual.location; expected = $case.expected; passed = $passed }
    }

    $challenge = '10000000-0000-4000-8000-000000000001'
    $verification = Read-Entry "/verification?challenge_id=$challenge&token=safe-test-token"
    $verificationPassed = $verification.status -eq 307 -and $verification.location -eq "/?auth=verification&challenge_id=$challenge&token=safe-test-token"
    $landing = $client.GetAsync($base + '/?auth=register').GetAwaiter().GetResult()
    try { $landingPassed = [int]$landing.StatusCode -eq 200 }
    finally { $landing.Dispose() }

    $allPassed = @($results | Where-Object { -not $_.passed }).Count -eq 0 -and $verificationPassed -and $landingPassed
    $report = [ordered]@{
        schema_version = 1
        generated_at = [DateTime]::UtcNow.ToString('o')
        target = $base
        passed = $allPassed
        assertions = [ordered]@{
            entry_redirects = @($results)
            verification_link = [ordered]@{ status = $verification.status; location = $verification.location; passed = $verificationPassed }
            modal_landing_status = 200
            modal_landing_passed = $landingPassed
            external_redirect_rejected = [bool]$results[-1].passed
        }
        notes = @(
            'Authentication entry pages redirect into the single React modal mounted on the public home page.',
            'Legacy token-only reset links remain on the Laravel fallback until a dedicated compatibility adapter is validated.',
            'No real email, account, challenge, or production data is created by this proof.'
        )
    }
    $destination = Join-Path $root $ReportPath
    $report | ConvertTo-Json -Depth 7 | Set-Content -LiteralPath $destination -Encoding utf8
    $checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{ report = $destination; sha256 = $checksum; passed = $allPassed; assertions = $report.assertions } | ConvertTo-Json -Depth 7
    if (-not $allPassed) { throw 'Authentication entry proof failed.' }
}
finally {
    $client.Dispose()
    $handler.Dispose()
}
