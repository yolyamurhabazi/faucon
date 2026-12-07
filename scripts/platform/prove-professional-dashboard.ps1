param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$accountId = '01bc6bcd-bb5e-4a43-80e0-b5d57057cdf8'
$sessionId = [guid]::NewGuid().ToString()
$verification = $null

function New-SessionSecret {
    $bytes = [byte[]]::new(32)
    $random = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $random.GetBytes($bytes) } finally { $random.Dispose() }
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $sha256 = [Security.Cryptography.SHA256]::Create()
    try { $digest = $sha256.ComputeHash([Text.Encoding]::UTF8.GetBytes($raw)) } finally { $sha256.Dispose() }
    [pscustomobject]@{ Raw = $raw; Hash = ([BitConverter]::ToString($digest) -replace '-', '').ToLowerInvariant() }
}

function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('--', 'env', 'PGPASSWORD=lms_local_only_change_me', 'psql', $databaseUrl, '-v', 'ON_ERROR_STOP=1', '-q')
    if ($Scalar) { $arguments += @('-A', '-t') }
    $arguments += @('-c', $Sql)
    $output = & wsl @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    return $output
}

function Invoke-JsonRequest([string]$Uri, [string]$Cookie = '') {
    $headers = @{ Accept = 'application/json' }
    if ($Cookie) { $headers.Cookie = $Cookie }
    $response = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri $Uri -Headers $headers
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = ($response.Content | ConvertFrom-Json); CacheControl = [string]$response.Headers['Cache-Control'] }
}

$session = New-SessionSecret
$csrf = New-SessionSecret
try {
    $verification = Invoke-Database "SELECT contact_verified::text FROM identity.accounts WHERE id='$accountId'::uuid;" -Scalar
    Invoke-Database @"
DELETE FROM identity.sessions WHERE id='$sessionId'::uuid;
UPDATE identity.accounts SET contact_verified=true WHERE id='$accountId'::uuid;
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at)
SELECT '$sessionId'::uuid,'$accountId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),auth_version,CURRENT_TIMESTAMP+INTERVAL '30 minutes' FROM identity.account_credentials WHERE account_id='$accountId'::uuid;
"@ | Out-Null
    $cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"
    $anonymous = Invoke-JsonRequest "$WebBaseUrl/api/v3/me/professional/dashboard"
    $authenticated = Invoke-JsonRequest "$WebBaseUrl/api/v3/me/professional/dashboard" $cookie
    $panel = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/professional" -Headers @{ Cookie = $cookie }
    $data = $authenticated.Payload.data
    [pscustomobject]@{
        anonymous_status = $anonymous.Status
        authenticated_status = $authenticated.Status
        private_no_store = $authenticated.CacheControl.Contains('private') -and $authenticated.CacheControl.Contains('no-store')
        account_public_id_only = $data.account.public_id -eq $accountId
        profile_completion_bounded = [int]$data.profile.completion -ge 0 -and [int]$data.profile.completion -le 100
        skills_array = $null -ne $data.skills
        projects_array = $null -ne $data.projects
        job_suggestions_array = $null -ne $data.job_suggestions
        pending_actions_present = $null -ne $data.pending_actions
        panel_page_status = [int]$panel.StatusCode
        panel_renders_dashboard = $panel.Content.Contains('professional-dashboard') -and $panel.Content.Contains('ESPACE PROFESSIONNEL')
        temporary_sessions = [int](Invoke-Database "SELECT count(*) FROM identity.sessions WHERE id='$sessionId'::uuid;" -Scalar)
    } | ConvertTo-Json -Depth 8
}
finally {
    Invoke-Database "DELETE FROM identity.sessions WHERE id='$sessionId'::uuid;" | Out-Null
    if ($verification) { Invoke-Database "UPDATE identity.accounts SET contact_verified=$verification WHERE id='$accountId'::uuid;" | Out-Null }
}
