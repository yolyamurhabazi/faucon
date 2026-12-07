param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$ownerId, $outsiderId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$currentId, $otherId, $outsiderSessionId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$suffix = $ownerId.Substring(0, 8)

function New-SessionSecret {
    $bytes = [byte[]]::new(32); [Security.Cryptography.RandomNumberGenerator]::Fill($bytes)
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $digest = [Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($raw))
    [pscustomobject]@{ Raw = $raw; Hash = [Convert]::ToHexString($digest).ToLowerInvariant() }
}

function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('--', 'env', 'PGPASSWORD=lms_local_only_change_me', 'psql', $databaseUrl, '-v', 'ON_ERROR_STOP=1', '-q')
    if ($Scalar) { $arguments += @('-A', '-t') }; $arguments += @('-c', $Sql)
    $output = & wsl @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    return $output
}

function Invoke-JsonRequest([string]$Method, [string]$Uri, [string]$Cookie = '', [string]$Csrf = '') {
    $headers = @{ Accept = 'application/json' }
    if ($Cookie) { $headers.Cookie = $Cookie }
    if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }
    $response = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Method $Method -Uri $Uri -Headers $headers
    $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{
        Status = [int]$response.StatusCode
        Payload = $payload
        Raw = [string]$response.Content
        CacheControl = [string]$response.Headers['Cache-Control']
        SetCookie = [string]$response.Headers['Set-Cookie']
    }
}

function Assert-Status($Response, [int[]]$Expected, [string]$Step) {
    if ($Expected -notcontains $Response.Status) { throw "$Step returned $($Response.Status): $($Response.Raw)" }
}

$currentToken = New-SessionSecret; $currentCsrf = New-SessionSecret
$otherToken = New-SessionSecret; $otherCsrf = New-SessionSecret
$outsiderToken = New-SessionSecret; $outsiderCsrf = New-SessionSecret
$cookie = "lms_session_v3=$($currentToken.Raw); lms_csrf_v3=$($currentCsrf.Raw)"

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
('$ownerId'::uuid,'session-owner-$suffix@example.test','Sécurité sessions runtime','active',true),
('$outsiderId'::uuid,'session-outsider-$suffix@example.test','Compte externe runtime','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$ownerId'::uuid,1),('$outsiderId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,last_seen_at,expires_at) VALUES
('$currentId'::uuid,'$ownerId'::uuid,decode('$($currentToken.Hash)','hex'),decode('$($currentCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$otherId'::uuid,'$ownerId'::uuid,decode('$($otherToken.Hash)','hex'),decode('$($otherCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP-INTERVAL '1 minute',CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$outsiderSessionId'::uuid,'$outsiderId'::uuid,decode('$($outsiderToken.Hash)','hex'),decode('$($outsiderCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP-INTERVAL '2 minutes',CURRENT_TIMESTAMP+INTERVAL '30 minutes');
"@ | Out-Null

    $anonymous = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/auth/sessions"
    $sessions = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/auth/sessions" $cookie
    Assert-Status $sessions @(200) 'list sessions'
    $items = @($sessions.Payload.data.items)
    if ($items.Count -ne 2 -or -not [bool]$items[0].current -or [string]$items[0].public_id -ne $currentId) { throw 'Current session is not listed first.' }
    $panel = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/security/sessions" -Headers @{ Cookie = $cookie }
    $revoke = Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/auth/sessions/$otherId" $cookie $currentCsrf.Raw
    Assert-Status $revoke @(200) 'revoke owned session'
    $replay = Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/auth/sessions/$otherId" $cookie $currentCsrf.Raw
    $foreign = Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/auth/sessions/$outsiderSessionId" $cookie $currentCsrf.Raw
    $after = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/auth/sessions" $cookie
    $databaseProof = Invoke-Database "SELECT (SELECT count(*) FROM identity.sessions WHERE id='$otherId'::uuid AND revoked_at IS NOT NULL)::text||'|'||(SELECT count(*) FROM identity.sessions WHERE id='$outsiderSessionId'::uuid AND revoked_at IS NULL)::text||'|'||(SELECT count(*) FROM identity.authentication_events WHERE account_id='$ownerId'::uuid AND reason='session_revoked')::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$ownerId'::uuid AND action='identity.session.revoke')::text;" -Scalar

    [ordered]@{
        anonymous_status = $anonymous.Status
        list_status = $sessions.Status
        sessions_count = $items.Count
        current_first = [bool]$items[0].current
        private_no_store = $sessions.CacheControl.Contains('private') -and $sessions.CacheControl.Contains('no-store')
        response_hides_secrets = -not $sessions.Raw.Contains($currentToken.Raw) -and -not $sessions.Raw.Contains($currentCsrf.Raw) -and -not $sessions.Raw.Contains('token_hash') -and -not $sessions.Raw.Contains('ip_hash')
        panel_status = [int]$panel.StatusCode
        panel_renders_security = $panel.Content.Contains('account-security') -and $panel.Content.Contains('Appareils et sessions')
        revoke_status = $revoke.Status
        revoke_current = [bool]$revoke.Payload.data.current
        replay_status = $replay.Status
        foreign_status = $foreign.Status
        remaining_sessions = @($after.Payload.data.items).Count
        database_proof = $databaseProof
    } | ConvertTo-Json -Depth 8
}
finally {
    Invoke-Database "DELETE FROM platform.audit_events WHERE actor_public_id IN ('$ownerId'::uuid,'$outsiderId'::uuid); DELETE FROM identity.authentication_events WHERE account_id IN ('$ownerId'::uuid,'$outsiderId'::uuid); DELETE FROM identity.accounts WHERE id IN ('$ownerId'::uuid,'$outsiderId'::uuid);" | Out-Null
}
