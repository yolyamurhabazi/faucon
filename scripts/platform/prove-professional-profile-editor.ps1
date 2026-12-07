param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$templateAccount = '01bc6bcd-bb5e-4a43-80e0-b5d57057cdf8'
$accountId = [guid]::NewGuid().ToString()
$sessionId = [guid]::NewGuid().ToString()
$slug = "portfolio-qa-$($accountId.Substring(0, 8))"

function New-SessionSecret {
    $bytes = [byte[]]::new(32)
    $random = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $random.GetBytes($bytes) } finally { $random.Dispose() }
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $sha = [Security.Cryptography.SHA256]::Create()
    try { $digest = $sha.ComputeHash([Text.Encoding]::UTF8.GetBytes($raw)) } finally { $sha.Dispose() }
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

function Invoke-JsonRequest {
    param([string]$Method, [string]$Uri, [string]$Cookie = '', [string]$Csrf = '', [string]$Key = '', [string]$Body = '{}')
    $headers = @{ Accept = 'application/json' }
    if ($Cookie) { $headers.Cookie = $Cookie }
    if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }
    if ($Key) { $headers['Idempotency-Key'] = $Key }
    $request = @{ UseBasicParsing = $true; SkipHttpErrorCheck = $true; Method = $Method; Uri = $Uri; Headers = $headers }
    if ($Method -ne 'GET') { $request.ContentType = 'application/json'; $request.Body = $Body }
    $response = Invoke-WebRequest @request
    $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = $response.Content; CacheControl = [string]$response.Headers['Cache-Control'] }
}

function Assert-Status($Response, [int[]]$Expected, [string]$Step) {
    if ($Expected -notcontains $Response.Status) { throw "$Step returned $($Response.Status): $($Response.Raw)" }
}

$session = New-SessionSecret
$csrf = New-SessionSecret
$cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,username,display_name,status,contact_verified)
VALUES('$accountId'::uuid,'$slug','Portfolio QA','active',true);
INSERT INTO identity.account_roles(account_id,role_id,is_primary)
SELECT '$accountId'::uuid,role_id,is_primary FROM identity.account_roles WHERE account_id='$templateAccount'::uuid;
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$accountId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at)
VALUES('$sessionId'::uuid,'$accountId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
"@ | Out-Null

    $skillId = Invoke-Database "SELECT id::text FROM professional.skills WHERE active ORDER BY created_at,id LIMIT 1;" -Scalar
    if (-not $skillId) { throw 'No active professional skill is available for the proof.' }

    $anonymous = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/professional/profile"
    $initial = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/professional/profile" -Cookie $cookie
    Assert-Status $initial @(200) 'initial editor'

    $profileBody = @{
        slug = $slug
        professional_title = 'Ingénieur logiciel QA'
        summary = 'Portfolio de validation automatique, sans données personnelles privées.'
        availability = 'open_to_both'
        location = 'Kinshasa, RDC'
        preferred_work_arrangement = 'remote'
        preferred_currency = 'USD'
        is_public = $true
        analytics_consent = $true
    } | ConvertTo-Json -Compress

    $missingCsrf = Invoke-JsonRequest -Method PUT -Uri "$WebBaseUrl/api/v3/me/professional/profile" -Cookie $cookie -Key ([guid]::NewGuid().ToString()) -Body $profileBody
    $profileKey = [guid]::NewGuid().ToString()
    $profile = Invoke-JsonRequest -Method PUT -Uri "$WebBaseUrl/api/v3/me/professional/profile" -Cookie $cookie -Csrf $csrf.Raw -Key $profileKey -Body $profileBody
    Assert-Status $profile @(201) 'profile create'
    $profileReplay = Invoke-JsonRequest -Method PUT -Uri "$WebBaseUrl/api/v3/me/professional/profile" -Cookie $cookie -Csrf $csrf.Raw -Key $profileKey -Body $profileBody
    $profileDivergent = Invoke-JsonRequest -Method PUT -Uri "$WebBaseUrl/api/v3/me/professional/profile" -Cookie $cookie -Csrf $csrf.Raw -Key $profileKey -Body ($profileBody.Replace('Ingénieur logiciel QA', 'Titre divergent'))

    $skillBody = @{ skill_id = $skillId; level = 2; status = 'learning' } | ConvertTo-Json -Compress
    $skill = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/professional/skills" -Cookie $cookie -Csrf $csrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $skillBody
    Assert-Status $skill @(201) 'skill add'
    $visibility = Invoke-JsonRequest -Method PUT -Uri "$WebBaseUrl/api/v3/me/professional/skills/$skillId/visibility" -Cookie $cookie -Csrf $csrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{ visible = $false } | ConvertTo-Json -Compress)
    Assert-Status $visibility @(201) 'skill visibility'

    $final = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/professional/profile" -Cookie $cookie
    Assert-Status $final @(200) 'final editor'
    $panel = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/professional/portfolio" -Headers @{ Cookie = $cookie }
    $databaseCounts = Invoke-Database "SELECT (SELECT count(*) FROM professional.profiles WHERE account_id='$accountId'::uuid)::text||'|'||(SELECT count(*) FROM professional.user_skills WHERE account_id='$accountId'::uuid)::text||'|'||(SELECT count(*) FROM professional.skill_evidences WHERE account_id='$accountId'::uuid)::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$accountId'::uuid)::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE payload->>'actor_public_id'='$accountId')::text;" -Scalar
    $managedSkill = @($final.Payload.data.skills | Where-Object public_id -eq $skillId)

    [ordered]@{
        anonymous_status = $anonymous.Status
        initial_status = $initial.Status
        initial_private_no_store = $initial.CacheControl.Contains('private') -and $initial.CacheControl.Contains('no-store')
        missing_csrf_status = $missingCsrf.Status
        profile_status = $profile.Status
        profile_replay_status = $profileReplay.Status
        profile_replay_reused = [bool]$profileReplay.Payload.data.reused
        divergent_replay_status = $profileDivergent.Status
        skill_status = $skill.Status
        visibility_status = $visibility.Status
        profile_persisted = [bool]$final.Payload.data.profile.exists -and $final.Payload.data.profile.slug -eq $slug
        public_identifier_only = [string]$final.Payload.data.profile.public_id -match '^[0-9a-f-]{36}$'
        skill_hidden = $managedSkill.Count -eq 1 -and -not [bool]$managedSkill[0].visible
        declarative_evidence_not_verified = $managedSkill.Count -eq 1 -and -not [bool]$managedSkill[0].verified
        panel_page_status = [int]$panel.StatusCode
        panel_renders_editor = $panel.Content.Contains('profile-editor') -and $panel.Content.Contains('Mon portfolio')
        database_counts = $databaseCounts
    } | ConvertTo-Json
}
finally {
    Invoke-Database @"
DELETE FROM platform.outbox_events WHERE payload->>'actor_public_id'='$accountId';
DELETE FROM platform.audit_events WHERE actor_public_id='$accountId'::uuid;
DELETE FROM platform.idempotency_keys WHERE owner_public_id='$accountId'::uuid;
DELETE FROM professional.skill_evidences WHERE account_id='$accountId'::uuid;
DELETE FROM professional.user_skills WHERE account_id='$accountId'::uuid;
DELETE FROM professional.profiles WHERE account_id='$accountId'::uuid;
DELETE FROM identity.accounts WHERE id='$accountId'::uuid;
"@ | Out-Null
}
