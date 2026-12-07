$ErrorActionPreference = 'Stop'
$statePath = 'C:\laragon\run\lms-v3\cdc-supervisor.json'
if (-not (Test-Path $statePath)) {
    Write-Output 'CDC supervisor is already stopped.'
    exit 0
}
$state = Get-Content $statePath -Raw | ConvertFrom-Json
$process = Get-CimInstance Win32_Process -Filter "ProcessId=$($state.process_id)" -ErrorAction SilentlyContinue
if ($process) {
    if ($process.CommandLine -notlike '*run-cdc-supervisor.sh*') { throw 'The recorded PID belongs to another process; refusing to stop it.' }
    Stop-Process -Id $state.process_id
    Wait-Process -Id $state.process_id -Timeout 15 -ErrorAction SilentlyContinue
}
Remove-Item -LiteralPath $statePath -Force
Write-Output 'CDC supervisor stopped.'

