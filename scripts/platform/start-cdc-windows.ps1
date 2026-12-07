param([switch]$StartMySql)

$ErrorActionPreference = 'Stop'
$workspace = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$stateDirectory = 'C:\laragon\run\lms-v3'
$logDirectory = 'C:\laragon\logs\lms-v3'
$statePath = Join-Path $stateDirectory 'cdc-supervisor.json'
$stdoutPath = Join-Path $logDirectory 'cdc-supervisor.out.log'
$stderrPath = Join-Path $logDirectory 'cdc-supervisor.err.log'

New-Item -ItemType Directory -Force -Path $stateDirectory,$logDirectory | Out-Null
if (Test-Path $statePath) {
    $state = Get-Content $statePath -Raw | ConvertFrom-Json
    $existing = Get-CimInstance Win32_Process -Filter "ProcessId=$($state.process_id)" -ErrorAction SilentlyContinue
    if ($existing -and $existing.CommandLine -like '*run-cdc-supervisor.sh*') {
        Write-Output "CDC supervisor already running (PID $($state.process_id))."
        exit 0
    }
}

$mysqlReady = Test-NetConnection -ComputerName 127.0.0.1 -Port 3306 -InformationLevel Quiet -WarningAction SilentlyContinue
if (-not $mysqlReady -and $StartMySql) {
    $server = 'C:\laragon\bin\mysql\mysql-8.4.3-winx64\bin\mysqld.exe'
    $configuration = 'C:\laragon\bin\mysql\mysql-8.4.3-winx64\my.ini'
    if (-not (Test-Path $server) -or -not (Test-Path $configuration)) { throw 'The Laragon MySQL runtime is unavailable.' }
    Start-Process -FilePath $server -ArgumentList "--defaults-file=$configuration" -WindowStyle Hidden | Out-Null
    $deadline = (Get-Date).AddSeconds(30)
    do {
        Start-Sleep -Milliseconds 500
        $mysqlReady = Test-NetConnection -ComputerName 127.0.0.1 -Port 3306 -InformationLevel Quiet -WarningAction SilentlyContinue
    } until ($mysqlReady -or (Get-Date) -ge $deadline)
}
if (-not $mysqlReady) { throw 'MySQL is not listening on the private local port 3306. Start Laragon MySQL or rerun with -StartMySql.' }

wsl -d Ubuntu -u root -- systemctl start postgresql redis-server
if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL or Redis could not be started in Ubuntu WSL.' }

$process = Start-Process -FilePath 'wsl.exe' -ArgumentList @(
    '-d','Ubuntu','--','bash','/mnt/c/laragon/www/lms/scripts/platform/run-cdc-supervisor.sh'
) -WindowStyle Hidden -RedirectStandardOutput $stdoutPath -RedirectStandardError $stderrPath -PassThru

[ordered]@{
    process_id = $process.Id
    started_at = (Get-Date).ToUniversalTime().ToString('o')
    command = 'run-cdc-supervisor.sh'
    stdout = $stdoutPath
    stderr = $stderrPath
} | ConvertTo-Json | Set-Content -Path $statePath -Encoding UTF8

Write-Output "CDC supervisor started in WSL (Windows PID $($process.Id))."
Write-Output "State: $statePath"

