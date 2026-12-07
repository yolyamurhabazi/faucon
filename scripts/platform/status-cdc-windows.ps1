$ErrorActionPreference = 'Stop'
$statePath = 'C:\laragon\run\lms-v3\cdc-supervisor.json'
if (-not (Test-Path $statePath)) { throw 'No CDC supervisor state exists.' }
$state = Get-Content $statePath -Raw | ConvertFrom-Json
$process = Get-CimInstance Win32_Process -Filter "ProcessId=$($state.process_id)" -ErrorAction SilentlyContinue
if (-not $process -or $process.CommandLine -notlike '*run-cdc-supervisor.sh*') { throw 'The recorded CDC supervisor is not running.' }
wsl -d Ubuntu -- bash -lc 'cd /mnt/c/laragon/www/lms/apps/backend && /usr/local/go/bin/go run ./cmd/cdc-watchdog -require-capture=true -capture-max-age=30s -apply-max-age=30s -backlog-max-events=250 -backlog-max-age=2m'
if ($LASTEXITCODE -ne 0) { throw 'The CDC watchdog reported an unhealthy pipeline.' }
Write-Output "Windows supervisor PID: $($state.process_id)"

