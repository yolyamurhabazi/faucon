param(
    [string]$WebBaseUrl = 'http://localhost:3000',
    [string]$ReportPath = 'docs/migration-v3/reports/notifications-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$accountId, $outsiderId, $roleId, $sessionId, $firstId, $secondId, $foreignId = 1..7 | ForEach-Object { [guid]::NewGuid().ToString() }
$suffix = $accountId.Substring(0, 8)
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()

function New-SessionSecret {
    $bytes = [byte[]]::new(32)
    [Security.Cryptography.RandomNumberGenerator]::Fill($bytes)
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $digest = [Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($raw))
    [pscustomobject]@{ Raw = $raw; Hash = [Convert]::ToHexString($digest).ToLowerInvariant() }
}

function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('-d', 'Ubuntu', '--', 'env', 'PGPASSWORD=lms_local_only_change_me', '/usr/bin/psql', $databaseUrl, '-v', 'ON_ERROR_STOP=1', '-q')
    if ($Scalar) { $arguments += @('-A', '-t') }
    $arguments += @('-c', $Sql)
    $output = & wsl @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    return $output
}

function Invoke-JsonRequest {
    param([string]$Method, [string]$Uri, [string]$Cookie = '', [string]$Csrf = '')
    $headers = @{ Accept = 'application/json'; 'Accept-Language' = 'fr' }
    if ($Cookie) { $headers.Cookie = $Cookie }
    if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }
    $request = @{ UseBasicParsing = $true; SkipHttpErrorCheck = $true; Method = $Method; Uri = $Uri; Headers = $headers }
    if ($Method -ne 'GET') { $request.ContentType = 'application/json'; $request.Body = '{}' }
    $response = Invoke-WebRequest @request
    $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = [string]$response.Content }
}

function Assert-Status($Response, [int]$Expected, [string]$Step) {
    if ($Response.Status -ne $Expected) { throw "$Step returned $($Response.Status): $($Response.Raw)" }
}

$session = New-SessionSecret
$csrf = New-SessionSecret
$cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"

try {
    $importCommand = "cd /mnt/c/laragon/www/lms/apps/backend && LMS_POSTGRES_URL='$databaseUrl' /usr/local/go/bin/go run ./cmd/import-notifications --strict-counts=true"
    & wsl -d Ubuntu -- sh -lc $importCommand | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'First notification import failed.' }
    & wsl -d Ubuntu -- sh -lc $importCommand | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Idempotent notification import failed.' }
    $legacyParity = Invoke-Database "SELECT (SELECT count(*) FROM migration.active_source_rows row JOIN migration.runs run ON run.id=row.run_id WHERE run.status IN ('loaded','reconciled') AND row.table_name='notifications' AND row.payload->>'type'='single' AND NULLIF(row.payload->>'user_id','') IS NOT NULL AND run.id=(SELECT id FROM migration.runs WHERE status IN ('loaded','reconciled') ORDER BY started_at DESC LIMIT 1))::text||'|'||(SELECT count(*) FROM platform.notifications WHERE legacy_id IS NOT NULL)::text;" -Scalar

    Invoke-Database @"
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,$legacyId,'qa_notification_admin_$suffix',true);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
SELECT $($legacyId-1),'$roleId'::uuid,id,true
FROM identity.permissions
WHERE code='panel_notifications_lists';
INSERT INTO identity.accounts(id,legacy_id,email,display_name,username,status,contact_verified) VALUES
('$accountId'::uuid,$($legacyId-10),'notification-$suffix@example.test','Notification QA','qa-notification-$suffix','active',true),
('$outsiderId'::uuid,$($legacyId-11),'notification-outsider-$suffix@example.test','Notification Outsider QA','qa-notification-outsider-$suffix','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$accountId'::uuid,1);
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$accountId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$sessionId'::uuid,'$accountId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO platform.notifications(id,recipient_id,category,title_i18n,body_i18n,action_url,resource_type,resource_public_id,created_at) VALUES
('$firstId'::uuid,'$accountId'::uuid,'learning','{"fr":"Cours disponible","en":"Course available"}'::jsonb,'{"fr":"Votre nouveau cours est prêt.","en":"Your new course is ready."}'::jsonb,'/panel/courses','course','course-qa',CURRENT_TIMESTAMP-INTERVAL '1 minute'),
('$secondId'::uuid,'$accountId'::uuid,'research','{"fr":"Nouvelle réponse","en":"New reply"}'::jsonb,'{"fr":"Une discussion a reçu une réponse.","en":"A discussion received a reply."}'::jsonb,'/research','research_record','research-qa',CURRENT_TIMESTAMP),
('$foreignId'::uuid,'$outsiderId'::uuid,'security','{"fr":"other-secret","en":"other-secret"}'::jsonb,'{"fr":"other-secret","en":"other-secret"}'::jsonb,'/panel/security/sessions','account','foreign-qa',CURRENT_TIMESTAMP);
"@ | Out-Null

    $anonymous = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/notifications"
    $initial = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/notifications?status=all&page=1&per_page=12" -Cookie $cookie
    Assert-Status $initial 200 'notification list'
    $unread = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/notifications/unread-count" -Cookie $cookie
    Assert-Status $unread 200 'unread count'
    $missingCsrf = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/notifications/$firstId/read" -Cookie $cookie
    $read = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/notifications/$firstId/read" -Cookie $cookie -Csrf $csrf.Raw
    Assert-Status $read 200 'read notification'
    $afterRead = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/notifications/unread-count" -Cookie $cookie
    $readAll = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/notifications/read-all" -Cookie $cookie -Csrf $csrf.Raw
    Assert-Status $readAll 200 'read all notifications'
    $dismiss = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/notifications/$secondId/dismiss" -Cookie $cookie -Csrf $csrf.Raw
    Assert-Status $dismiss 200 'dismiss notification'
    $foreign = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/notifications/$foreignId/read" -Cookie $cookie -Csrf $csrf.Raw
    $final = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/notifications?status=all" -Cookie $cookie
    Assert-Status $final 200 'final notification list'
    $page = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/notifications" -Headers @{ Cookie = $cookie; 'Accept-Language' = 'fr' }
    $persistence = Invoke-Database "SELECT (SELECT count(*) FROM platform.notification_receipts WHERE account_id='$accountId'::uuid)::text||'|'||(SELECT count(*) FROM platform.notification_receipts WHERE account_id='$accountId'::uuid AND read_at IS NOT NULL)::text||'|'||(SELECT count(*) FROM platform.notification_receipts WHERE account_id='$accountId'::uuid AND dismissed_at IS NOT NULL)::text;" -Scalar

    $initialRaw = [string]$initial.Raw
    $proof = [ordered]@{
        schema_version = 1
        generated_at = (Get-Date).ToUniversalTime().ToString('o')
        migration = [ordered]@{ parity = $legacyParity; idempotent = $legacyParity -eq '2|2' }
        security = [ordered]@{
            anonymous = $anonymous.Status
            missing_csrf = $missingCsrf.Status
            foreign_notification = $foreign.Status
            foreign_content_leaks = $initialRaw.Contains('other-secret')
        }
        workflow = [ordered]@{
            initial_list = $initial.Status
            initial_total = [int]$initial.Payload.meta.pagination.total
            initial_unread = [int]$unread.Payload.data.unread
            read = $read.Status
            unread_after_read = [int]$afterRead.Payload.data.unread
            read_all = $readAll.Status
            dismiss = $dismiss.Status
            final_total = [int]$final.Payload.meta.pagination.total
            final_unread = [int]$final.Payload.meta.unread
        }
        rendering = [ordered]@{
            page = [int]$page.StatusCode
            native_workspace = $page.Content.Contains('notification-workspace')
            first_title = $page.Content.Contains('Cours disponible')
        }
        persistence = $persistence
    }
    $valid = $proof.migration.idempotent -and $proof.security.anonymous -eq 401 -and $proof.security.missing_csrf -eq 403 -and $proof.security.foreign_notification -eq 404 -and -not $proof.security.foreign_content_leaks -and
        $proof.workflow.initial_list -eq 200 -and $proof.workflow.initial_total -eq 2 -and $proof.workflow.initial_unread -eq 2 -and $proof.workflow.read -eq 200 -and $proof.workflow.unread_after_read -eq 1 -and
        $proof.workflow.read_all -eq 200 -and $proof.workflow.dismiss -eq 200 -and $proof.workflow.final_total -eq 1 -and $proof.workflow.final_unread -eq 0 -and
        $proof.rendering.page -eq 200 -and $proof.rendering.native_workspace -and $proof.rendering.first_title -and $proof.persistence -eq '2|2|1'
    if (-not $valid) { throw "Notification proof incomplete: $($proof | ConvertTo-Json -Depth 10 -Compress)" }
    $destination = Join-Path $root $ReportPath
    New-Item -ItemType Directory -Force -Path (Split-Path $destination) | Out-Null
    $proof | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $destination -Encoding UTF8
    $checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{ report = $destination; sha256 = $checksum; migration = $legacyParity; security = 'session|csrf|recipient-isolation'; persistence = $persistence } | ConvertTo-Json
}
finally {
    try {
        Invoke-Database "DELETE FROM platform.notifications WHERE id IN ('$firstId'::uuid,'$secondId'::uuid,'$foreignId'::uuid); DELETE FROM identity.sessions WHERE id='$sessionId'::uuid; DELETE FROM identity.accounts WHERE id IN ('$accountId'::uuid,'$outsiderId'::uuid); DELETE FROM identity.roles WHERE id='$roleId'::uuid;" | Out-Null
    }
    catch { Write-Warning "Notification fixture cleanup failed: $($_.Exception.Message)" }
}
