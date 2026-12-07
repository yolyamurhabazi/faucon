param(
    [ValidateRange(1, 65535)]
    [int]$Port = 3000,
    [string]$PublicWebURL = ''
)

$ErrorActionPreference = 'Stop'

if ([string]::IsNullOrWhiteSpace($PublicWebURL)) {
    $PublicWebURL = "http://127.0.0.1:$Port"
}

$PublicWebURL = $PublicWebURL.TrimEnd('/')
$publicWebUri = [System.Uri]$PublicWebURL
if ($publicWebUri.Scheme -notin @('http', 'https') -or [string]::IsNullOrWhiteSpace($publicWebUri.Host)) {
    throw 'PublicWebURL must be an absolute HTTP or HTTPS URL.'
}

$workspaceRoot = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$wslAddress = ((wsl -d Ubuntu -- hostname -I).Trim() -split '\s+')[0]

if ([string]::IsNullOrWhiteSpace($wslAddress)) {
    throw 'Unable to resolve the Ubuntu WSL address.'
}

function Test-ReadyApi([string]$BaseUrl) {
    try {
        $response = Invoke-RestMethod "$($BaseUrl.TrimEnd('/'))/health/ready" -TimeoutSec 3
        return $response.success -eq $true -and $response.data.status -eq 'ready'
    }
    catch { return $false }
}

$windowsApi = 'http://127.0.0.1:8081'
$wslApi = "http://${wslAddress}:8081"
$env:LMS_API_INTERNAL_URL = if (Test-ReadyApi $windowsApi) { $windowsApi } elseif (Test-ReadyApi $wslApi) { $wslApi } else {
    throw 'Neither the Windows nor the WSL Go API is ready. Start one API before Next.js.'
}
Write-Output "Next.js will use $env:LMS_API_INTERNAL_URL"
$env:LMS_PUBLIC_WEB_URL = $PublicWebURL
Write-Output "Next.js public origin is $env:LMS_PUBLIC_WEB_URL"
$env:LMS_IP_ACCESS_GATE = 'true'
$env:LMS_IP_ACCESS_GATE_FAIL_CLOSED = 'false'
$env:LMS_FORWARD_CLIENT_IP = 'true'

Push-Location (Join-Path $workspaceRoot 'apps\web')
try {
    & (Join-Path $workspaceRoot 'apps\web\node_modules\.bin\next.cmd') dev --webpack -p $Port
}
finally {
    Pop-Location
}
