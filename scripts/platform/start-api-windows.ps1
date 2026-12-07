param(
    [ValidateRange(1, 65535)]
    [int]$Port = 8081,
    [string]$Distribution = 'Ubuntu',
    [string]$PostgresDatabase = 'lms_v3',
    [string]$PostgresUser = 'lms',
    [string]$PostgresPassword = 'lms_local_only_change_me',
    [string]$RedisPassword = 'lms_redis_local_only_change_me',
    [string]$PublicWebURL = 'http://127.0.0.1:3000'
)

$ErrorActionPreference = 'Stop'
$workspaceRoot = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$backendRoot = Join-Path $workspaceRoot 'apps/backend'
$workspaceRootWsl = (& wsl.exe -d $Distribution -- wslpath -a ($workspaceRoot -replace '\\','/')).Trim()
$bridgeScript = "$workspaceRootWsl/scripts/platform/wsl-tcp-bridge.py"
$postgresBridgePort = 15432
$redisBridgePort = 16379

if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    throw 'Go is not available on Windows. Install the pinned toolchain before starting the native API.'
}

wsl.exe -d $Distribution -u root -- systemctl start postgresql
if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL could not be started in WSL.' }
wsl.exe -d $Distribution -u root -- systemctl start redis-server
if ($LASTEXITCODE -ne 0) { throw 'Redis could not be started in WSL.' }

$wslAddress = ((wsl.exe -d $Distribution -- hostname -I).Trim() -split '\s+')[0]
if ([string]::IsNullOrWhiteSpace($wslAddress)) {
    throw "Unable to resolve the $Distribution WSL address."
}

function Test-TcpEndpoint {
    param([string]$Address, [int]$TargetPort)
    $client = [System.Net.Sockets.TcpClient]::new()
    try {
        $connection = $client.ConnectAsync($Address, $TargetPort)
        try {
            return $connection.Wait([TimeSpan]::FromSeconds(3)) -and $client.Connected
        }
        catch { return $false }
    }
    finally { $client.Dispose() }
}

if (-not (Test-TcpEndpoint -Address $wslAddress -TargetPort 54320)) {
    throw "PostgreSQL is not reachable inside WSL at ${wslAddress}:54320."
}
if (-not (Test-TcpEndpoint -Address $wslAddress -TargetPort 63790)) {
    throw "Redis is not reachable inside WSL at ${wslAddress}:63790."
}

function Start-WslBridge {
    param([int]$ListenPort, [int]$TargetPort)
    $listener = (& wsl.exe -d $Distribution -- sh -lc "ss -ltnH 'sport = :$ListenPort' | head -n 1" | Out-String).Trim()
    if (-not $listener) {
        $arguments = @('-d', $Distribution, '--', 'python3', $bridgeScript, '--listen-host', '127.0.0.1', '--listen-port', "$ListenPort", '--target-host', '127.0.0.1', '--target-port', "$TargetPort")
        $bridgeProcess = Start-Process -FilePath 'wsl.exe' -ArgumentList $arguments -WindowStyle Hidden -PassThru
        if ($null -eq $bridgeProcess) { throw "WSL TCP bridge $ListenPort could not be started." }
    }
    $ready = $false
    for ($attempt = 0; $attempt -lt 30; $attempt++) {
        if (Test-TcpEndpoint -Address '127.0.0.1' -TargetPort $ListenPort) { $ready = $true; break }
        Start-Sleep -Milliseconds 250
    }
    if (-not $ready) { throw "Windows cannot reach the WSL bridge at 127.0.0.1:$ListenPort." }
}

Start-WslBridge -ListenPort $postgresBridgePort -TargetPort 54320
Start-WslBridge -ListenPort $redisBridgePort -TargetPort 63790
if (Test-TcpEndpoint -Address '127.0.0.1' -TargetPort $Port) {
    throw "Windows port $Port is already in use. Choose another port or stop the existing Windows API."
}

$escapedPassword = [System.Uri]::EscapeDataString($PostgresPassword)
$env:LMS_HTTP_ADDRESS = "127.0.0.1:$Port"
$env:LMS_POSTGRES_URL = "postgres://${PostgresUser}:${escapedPassword}@127.0.0.1:${postgresBridgePort}/${PostgresDatabase}?sslmode=disable"
$env:LMS_REDIS_ADDRESS = "127.0.0.1:${redisBridgePort}"
$env:LMS_REDIS_PASSWORD = $RedisPassword
$env:LMS_PUBLIC_WEB_URL = $PublicWebURL.TrimEnd('/')
$env:LMS_TRUSTED_PROXY_CIDRS = '127.0.0.1/32,::1/128'
$env:LMS_PRIVATE_STORAGE_ROOT = Join-Path $backendRoot 'var/private'
$env:LMS_RESEARCH_STORAGE_ROOT = Join-Path $workspaceRoot 'storage/app/research'
$env:LMS_LEGACY_PUBLIC_ROOT = Join-Path $workspaceRoot 'public'
$env:LMS_LEGACY_SOCIAL_ROOT = Join-Path $workspaceRoot 'storage/app/social'
$env:LMS_RESEARCH_REQUIRE_ANTIVIRUS = 'false'

Write-Output "Starting the Windows Go API at http://127.0.0.1:$Port"
Write-Output "PostgreSQL and Redis remain in WSL; loopback bridges use ports $postgresBridgePort and $redisBridgePort"

Push-Location $backendRoot
try {
    go run ./cmd/api
    if ($LASTEXITCODE -ne 0) { throw "The Windows Go API stopped with exit code $LASTEXITCODE." }
}
finally {
    Pop-Location
}
