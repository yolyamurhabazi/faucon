param([switch]$Enable)

$ErrorActionPreference = 'Stop'
$workspace = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$unit = Join-Path $workspace 'infra\systemd\lms-cdc.service'
if (-not (Test-Path $unit)) { throw 'The LMS CDC systemd unit is missing.' }

wsl -d Ubuntu -u root -- install -m 0644 /mnt/c/laragon/www/lms/infra/systemd/lms-cdc.service /etc/systemd/system/lms-cdc.service
if ($LASTEXITCODE -ne 0) { throw 'Unable to install the LMS CDC systemd unit.' }
wsl -d Ubuntu -u root -- systemctl daemon-reload
if ($Enable) {
    wsl -d Ubuntu -u root -- systemctl enable --now lms-cdc.service
    Start-Sleep -Seconds 3
    wsl -d Ubuntu -u root -- systemctl --no-pager --full status lms-cdc.service
    if ($LASTEXITCODE -ne 0) { throw 'The LMS CDC service did not start successfully.' }
} else {
    wsl -d Ubuntu -u root -- systemctl disable --now lms-cdc.service
    Write-Output 'The optional native Linux unit is installed but disabled. WSL uses start-cdc-windows.ps1 so the Windows host keeps the distribution alive.'
}
