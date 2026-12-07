param(
    [ValidateRange(1, 8)]
    [int]$Parallelism = 1,
    [string]$ReportPath = 'docs/migration-v3/reports/go-windows-runtime-v3.json'
)

$ErrorActionPreference = 'Stop'
$workspaceRoot = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$backendRoot = Join-Path $workspaceRoot 'apps/backend'
$runtimeRoot = Join-Path $workspaceRoot 'storage/app/windows-go-runtime'
$cacheRoot = Join-Path $runtimeRoot 'cache'
$tempRoot = Join-Path $runtimeRoot 'tmp'

New-Item -ItemType Directory -Force -Path $cacheRoot, $tempRoot | Out-Null
$env:GOCACHE = $cacheRoot
$env:GOTMPDIR = $tempRoot
$env:GOMAXPROCS = [string][Math]::Max(1, $Parallelism)

Push-Location $backendRoot
try {
    Write-Output "Running Windows Go tests with isolated cache $cacheRoot"
    go test -p $Parallelism ./...
    if ($LASTEXITCODE -ne 0) { throw "Windows Go tests failed with exit code $LASTEXITCODE." }

    Write-Output 'Running Windows Go vet'
    go vet -p $Parallelism ./...
    if ($LASTEXITCODE -ne 0) { throw "Windows Go vet failed with exit code $LASTEXITCODE." }

    $report = [ordered]@{
        schema_version = 1
        generated_at = [DateTime]::UtcNow.ToString('o')
        passed = $true
        runtime = [ordered]@{
            operating_system = 'windows'
            go_version = ((go version) -join '').Trim()
            architecture = ((go env GOARCH) -join '').Trim()
            parallelism = $Parallelism
            cache = $cacheRoot
            temporary_directory = $tempRoot
        }
        assertions = [ordered]@{
            full_test_suite = $true
            go_vet = $true
            isolated_cache = $true
        }
        notes = @(
            'The Windows build uses a workspace-scoped cache because the previous global cache contained a symbolic-link loop.',
            'Integration tests that require LMS_TEST_POSTGRES_URL retain their explicit opt-in behavior; the complete real-database suite remains separately exercised in WSL.',
            'The native Windows API runtime itself is verified against the live WSL PostgreSQL and Redis services by prove-dual-api-runtime.ps1.'
        )
    }
    $destination = Join-Path $workspaceRoot $ReportPath
    $report | ConvertTo-Json -Depth 6 | Set-Content -LiteralPath $destination -Encoding utf8
    $checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{ report = $destination; sha256 = $checksum; passed = $true; assertions = $report.assertions } | ConvertTo-Json -Depth 5
}
finally {
    Pop-Location
}
