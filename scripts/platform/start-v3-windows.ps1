param(
    [switch]$RunBackend
)

$ErrorActionPreference = 'Stop'

$workspaceRootWsl = '/mnt/c/laragon/www/lms'

wsl -d Ubuntu -u root -- systemctl start postgresql
wsl -d Ubuntu -u root -- systemctl start redis-server

$wslAddress = ((wsl -d Ubuntu -- hostname -I).Trim() -split '\s+')[0]
if ([string]::IsNullOrWhiteSpace($wslAddress)) {
    throw 'Unable to resolve the Ubuntu WSL address.'
}

function Test-PlatformTcpEndpoint {
    param(
        [Parameter(Mandatory)]
        [string]$Address,

        [Parameter(Mandatory)]
        [int]$Port
    )

    $client = [System.Net.Sockets.TcpClient]::new()
    try {
        $connection = $client.ConnectAsync($Address, $Port)
        return $connection.Wait([TimeSpan]::FromSeconds(3)) -and $client.Connected
    }
    finally {
        $client.Dispose()
    }
}

$postgresReady = Test-PlatformTcpEndpoint -Address $wslAddress -Port 54320
$redisReady = Test-PlatformTcpEndpoint -Address $wslAddress -Port 63790

if (-not $postgresReady) {
    throw "PostgreSQL is not reachable at ${wslAddress}:54320."
}

if (-not $redisReady) {
    throw "Redis is not reachable at ${wslAddress}:63790."
}

Write-Output "PostgreSQL ready at ${wslAddress}:54320"
Write-Output "Redis ready at ${wslAddress}:63790"

if ($RunBackend) {
    $backendCommand = "cd '$workspaceRootWsl/apps/backend' && " +
        "LMS_POSTGRES_URL='postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable' " +
        "LMS_REDIS_ADDRESS='127.0.0.1:63790' " +
        "LMS_REDIS_PASSWORD='lms_redis_local_only_change_me' " +
        "LMS_PUBLIC_WEB_URL='http://127.0.0.1:3000' " +
        "LMS_PRIVATE_STORAGE_ROOT='$workspaceRootWsl/storage/app/v3-private' " +
        "LMS_RESEARCH_STORAGE_ROOT='$workspaceRootWsl/storage/app/research' " +
        "LMS_LEGACY_PUBLIC_ROOT='$workspaceRootWsl/public' " +
        "LMS_RESEARCH_REQUIRE_ANTIVIRUS='false' " +
        "LMS_RESEARCH_FILE_MAX_BYTES='52428800' " +
        "LMS_RESEARCH_FILE_LIMIT='10' " +
        "/usr/local/go/bin/go run ./cmd/api"

    wsl -d Ubuntu -- sh -lc $backendCommand
}
