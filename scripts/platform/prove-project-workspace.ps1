param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$accountId = '01bc6bcd-bb5e-4a43-80e0-b5d57057cdf8'
$sessionId = [guid]::NewGuid().ToString()
$projectKey = [guid]::NewGuid().ToString()
$projectId = $null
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
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = $response.Content }
}

$session = New-SessionSecret
$csrf = New-SessionSecret
$body = @{ title = 'Projet runtime natif'; summary = 'Preuve PostgreSQL et Go'; description = 'Projet temporaire créé par la preuve automatisée.'; cover_image = ''; demo_url = 'https://example.org/demo'; repository_url = 'https://example.org/code'; visibility = 'public'; looking_for_collaborators = $true } | ConvertTo-Json -Compress

try {
    $verification = Invoke-Database "SELECT contact_verified::text FROM identity.accounts WHERE id='$accountId'::uuid;" -Scalar
    Invoke-Database @"
DELETE FROM identity.sessions WHERE id='$sessionId'::uuid;
UPDATE identity.accounts SET contact_verified=true WHERE id='$accountId'::uuid;
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at)
SELECT '$sessionId'::uuid,'$accountId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),auth_version,CURRENT_TIMESTAMP+INTERVAL '30 minutes' FROM identity.account_credentials WHERE account_id='$accountId'::uuid;
"@ | Out-Null
    $cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"

    $anonymous = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/projects"
    $workspaceBefore = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/projects?page=1&per_page=12" -Cookie $cookie
    $missingCsrf = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/projects" -Cookie $cookie -Key ([guid]::NewGuid().ToString()) -Body $body
    $created = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/projects" -Cookie $cookie -Csrf $csrf.Raw -Key $projectKey -Body $body
    $projectId = [string]$created.Payload.data.project.public_id
    $replayed = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/projects" -Cookie $cookie -Csrf $csrf.Raw -Key $projectKey -Body $body
    $divergentBody = @{ title = 'Projet divergent'; visibility = 'public'; looking_for_collaborators = $false } | ConvertTo-Json -Compress
    $conflict = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/projects" -Cookie $cookie -Csrf $csrf.Raw -Key $projectKey -Body $divergentBody
    $unsafe = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/projects" -Cookie $cookie -Csrf $csrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{"title":"Projet dangereux","visibility":"public","demo_url":"javascript:alert(1)"}'
    $workspaceAfter = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/projects?page=1&per_page=12" -Cookie $cookie
    $panelPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/professional/projects" -Headers @{ Cookie = $cookie }
    $publicPage = Invoke-WebRequest -UseBasicParsing -Uri ([string]$created.Payload.data.project.public_url)
    $trace = Invoke-Database "SELECT (SELECT count(*) FROM professional.projects WHERE id='$projectId'::uuid)::text||'|'||(SELECT count(*) FROM platform.idempotency_keys WHERE scope='professional.project.create' AND idempotency_key='$projectKey')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='professional_project' AND aggregate_id='$projectId')::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE resource_type='professional_project' AND resource_public_id='$projectId')::text;" -Scalar
    $counts = $trace.Split('|')
    [pscustomobject]@{
        anonymous_status = $anonymous.Status
        workspace_before_status = $workspaceBefore.Status
        imported_project_visible = @($workspaceBefore.Payload.data | Where-Object { $_.slug -eq 'learning-progress-tracker-demo' }).Count -eq 1
        missing_csrf_status = $missingCsrf.Status
        create_status = $created.Status
        project_created = $projectId -match '^[0-9a-f-]{36}$'
        created_is_public = $created.Payload.data.project.visibility -eq 'public'
        collaborators_preserved = [bool]$created.Payload.data.project.looking_for_collaborators
        replay_status = $replayed.Status
        replay_reused = [bool]$replayed.Payload.data.reused
        replay_same_project = $replayed.Payload.data.project.public_id -eq $projectId
        divergent_replay_status = $conflict.Status
        unsafe_url_status = $unsafe.Status
        workspace_after_status = $workspaceAfter.Status
        created_visible_in_workspace = @($workspaceAfter.Payload.data | Where-Object { $_.public_id -eq $projectId }).Count -eq 1
        panel_page_status = [int]$panelPage.StatusCode
        panel_renders_workspace = $panelPage.Content.Contains('Mes projets') -and $panelPage.Content.Contains('project-workspace')
        public_page_status = [int]$publicPage.StatusCode
        public_page_renders_project = $publicPage.Content.Contains('Projet runtime natif')
        database_projects = [int]$counts[0]
        database_idempotency_keys = [int]$counts[1]
        database_outbox_events = [int]$counts[2]
        database_audit_events = [int]$counts[3]
    } | ConvertTo-Json -Depth 8
}
finally {
    Invoke-Database "DELETE FROM identity.sessions WHERE id='$sessionId'::uuid;" | Out-Null
    if ($projectId) {
        Invoke-Database "DELETE FROM platform.outbox_events WHERE aggregate_type='professional_project' AND aggregate_id='$projectId'; DELETE FROM platform.audit_events WHERE resource_type='professional_project' AND resource_public_id='$projectId'; DELETE FROM professional.projects WHERE id='$projectId'::uuid;" | Out-Null
    }
    Invoke-Database "DELETE FROM platform.idempotency_keys WHERE scope='professional.project.create' AND idempotency_key='$projectKey';" | Out-Null
    if ($verification) { Invoke-Database "UPDATE identity.accounts SET contact_verified=$verification WHERE id='$accountId'::uuid;" | Out-Null }
}
