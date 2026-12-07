param(
    [string]$WebBaseUrl = 'http://localhost:3000',
    [string]$ReportPath = 'docs/migration-v3/reports/legacy-notification-routes-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$accountId, $outsiderId, $roleId, $sessionId, $firstId, $secondId, $foreignId = 1..7 | ForEach-Object { [guid]::NewGuid().ToString() }
$suffix = $accountId.Substring(0, 8)
$epoch = [DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$accountLegacyId = -$epoch
$firstLegacyId = $epoch
$secondLegacyId = $epoch + 1
$foreignLegacyId = $epoch + 2
$origin = ([Uri]$WebBaseUrl).GetLeftPart([System.UriPartial]::Authority)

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

function Invoke-LegacyRequest {
    param(
        [string]$Uri,
        [string]$Cookie = '',
        [switch]$Ajax,
        [string]$RequestOrigin = ''
    )
    $headers = @{ Accept = 'application/json'; 'Accept-Language' = 'fr' }
    if ($Cookie) { $headers.Cookie = $Cookie }
    if ($Ajax) {
        $headers['X-Requested-With'] = 'XMLHttpRequest'
        $headers['Sec-Fetch-Site'] = 'same-origin'
    }
    if ($RequestOrigin) { $headers.Origin = $RequestOrigin }
    $response = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Method GET -Uri $Uri -Headers $headers
    $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{
        Status = [int]$response.StatusCode
        Payload = $payload
        Raw = [string]$response.Content
        Cache = [string]$response.Headers['Cache-Control']
        Adapter = [string]$response.Headers['X-LMS-Legacy-Adapter']
    }
}

function Invoke-ApiRequest {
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
$sessionOnlyCookie = "lms_session_v3=$($session.Raw)"

try {
    Invoke-Database @"
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,$accountLegacyId,'qa_legacy_notification_$suffix',true);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
SELECT $($accountLegacyId-1),'$roleId'::uuid,id,true FROM identity.permissions WHERE code='panel_notifications_lists';
INSERT INTO identity.accounts(id,legacy_id,email,display_name,username,status,contact_verified) VALUES
('$accountId'::uuid,$($accountLegacyId-10),'legacy-notification-$suffix@example.test','Legacy Notification QA','qa-legacy-notification-$suffix','active',true),
('$outsiderId'::uuid,$($accountLegacyId-11),'legacy-notification-outsider-$suffix@example.test','Legacy Notification Outsider','qa-legacy-notification-outsider-$suffix','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$accountId'::uuid,1);
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$accountId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$sessionId'::uuid,'$accountId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO platform.notifications(id,legacy_id,recipient_id,category,title_i18n,body_i18n,created_at) VALUES
('$firstId'::uuid,$firstLegacyId,'$accountId'::uuid,'general','{"fr":"Première notification"}'::jsonb,'{"fr":"Première preuve"}'::jsonb,CURRENT_TIMESTAMP-INTERVAL '1 minute'),
('$secondId'::uuid,$secondLegacyId,'$accountId'::uuid,'general','{"fr":"Deuxième notification"}'::jsonb,'{"fr":"Deuxième preuve"}'::jsonb,CURRENT_TIMESTAMP),
('$foreignId'::uuid,$foreignLegacyId,'$outsiderId'::uuid,'security','{"fr":"Notification privée"}'::jsonb,'{"fr":"Ne doit pas être visible"}'::jsonb,CURRENT_TIMESTAMP);
"@ | Out-Null

    $initial = Invoke-ApiRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/notifications/unread-count" -Cookie $cookie
    Assert-Status $initial 200 'initial unread count'

    $direct = Invoke-LegacyRequest -Uri "$WebBaseUrl/panel/notifications/$firstLegacyId/saveStatus" -Cookie $cookie
    $missingCsrf = Invoke-LegacyRequest -Uri "$WebBaseUrl/panel/notifications/$firstLegacyId/saveStatus" -Cookie $sessionOnlyCookie -Ajax -RequestOrigin $origin
    $foreignOrigin = Invoke-LegacyRequest -Uri "$WebBaseUrl/panel/notifications/$firstLegacyId/saveStatus" -Cookie $cookie -Ajax -RequestOrigin 'https://attacker.example'
    $foreignNotification = Invoke-LegacyRequest -Uri "$WebBaseUrl/panel/notifications/$foreignLegacyId/saveStatus" -Cookie $cookie -Ajax -RequestOrigin $origin

    $read = Invoke-LegacyRequest -Uri "$WebBaseUrl/panel/notifications/$firstLegacyId/saveStatus" -Cookie $cookie -Ajax -RequestOrigin $origin
    Assert-Status $read 200 'legacy read notification'
    $readPersistence = Invoke-Database "SELECT count(*)::text||'|'||count(*) FILTER (WHERE read_at IS NOT NULL)::text FROM platform.notification_receipts WHERE account_id='$accountId'::uuid AND notification_id='$firstId'::uuid;" -Scalar
    $replay = Invoke-LegacyRequest -Uri "$WebBaseUrl/panel/notifications/$firstLegacyId/saveStatus" -Cookie $cookie -Ajax -RequestOrigin $origin
    Assert-Status $replay 200 'legacy read replay'
    $replayPersistence = Invoke-Database "SELECT count(*)::text FROM platform.notification_receipts WHERE account_id='$accountId'::uuid AND notification_id='$firstId'::uuid;" -Scalar

    $bareLegacyApi = Invoke-ApiRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/notifications/$firstLegacyId/read" -Cookie $cookie -Csrf $csrf.Raw
    $markAll = Invoke-LegacyRequest -Uri "$WebBaseUrl/panel/notifications/mark-all-as-read" -Cookie $cookie -Ajax -RequestOrigin $origin
    Assert-Status $markAll 200 'legacy mark all notifications'
    $final = Invoke-ApiRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/notifications/unread-count" -Cookie $cookie
    Assert-Status $final 200 'final unread count'
    $persistence = Invoke-Database "SELECT count(*)::text||'|'||count(*) FILTER (WHERE read_at IS NOT NULL)::text FROM platform.notification_receipts WHERE account_id='$accountId'::uuid;" -Scalar

    $proof = [ordered]@{
        schema_version = 1
        generated_at = (Get-Date).ToUniversalTime().ToString('o')
        routes = [ordered]@{
            read = "/panel/notifications/{id}/saveStatus"
            read_all = '/panel/notifications/mark-all-as-read'
            authority = 'nextjs_to_go_to_postgresql'
            laravel_runtime_dependency = $false
        }
        security = [ordered]@{
            direct_navigation = $direct.Status
            missing_csrf_cookie = $missingCsrf.Status
            foreign_origin = $foreignOrigin.Status
            foreign_notification = $foreignNotification.Status
            bare_legacy_api_identifier = $bareLegacyApi.Status
        }
        workflow = [ordered]@{
            initial_unread = [int]$initial.Payload.data.unread
            read = $read.Status
            read_body = $read.Raw
            read_adapter = $read.Adapter
            replay = $replay.Status
            mark_all = $markAll.Status
            mark_all_code = [int]$markAll.Payload.code
            final_unread = [int]$final.Payload.data.unread
        }
        persistence = [ordered]@{
            read = $readPersistence
            replay_receipts = $replayPersistence
            final = $persistence
        }
        cache_control = [ordered]@{ read = $read.Cache; read_all = $markAll.Cache }
    }

    $valid = $proof.security.direct_navigation -eq 403 -and $proof.security.missing_csrf_cookie -eq 403 -and
        $proof.security.foreign_origin -eq 403 -and $proof.security.foreign_notification -eq 404 -and $proof.security.bare_legacy_api_identifier -eq 404 -and
        $proof.workflow.initial_unread -eq 2 -and $proof.workflow.read -eq 200 -and $proof.workflow.read_body -eq '[]' -and
        $proof.workflow.read_adapter -eq 'notifications-v1' -and $proof.workflow.replay -eq 200 -and $proof.workflow.mark_all -eq 200 -and
        $proof.workflow.mark_all_code -eq 200 -and $proof.workflow.final_unread -eq 0 -and
        $proof.persistence.read -eq '1|1' -and $proof.persistence.replay_receipts -eq '1' -and $proof.persistence.final -eq '2|2' -and
        $proof.cache_control.read.Contains('no-store') -and $proof.cache_control.read_all.Contains('no-store')
    if (-not $valid) { throw "Legacy notification proof incomplete: $($proof | ConvertTo-Json -Depth 10 -Compress)" }

    $destination = Join-Path $root $ReportPath
    New-Item -ItemType Directory -Force -Path (Split-Path $destination) | Out-Null
    $proof | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $destination -Encoding UTF8
    $checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{ report = $destination; sha256 = $checksum; assertions = 20; security = 'same-origin-ajax|csrf|recipient-isolation'; persistence = $persistence } | ConvertTo-Json
}
finally {
    try {
        Invoke-Database "DELETE FROM platform.notifications WHERE id IN ('$firstId'::uuid,'$secondId'::uuid,'$foreignId'::uuid); DELETE FROM identity.sessions WHERE id='$sessionId'::uuid; DELETE FROM identity.accounts WHERE id IN ('$accountId'::uuid,'$outsiderId'::uuid); DELETE FROM identity.roles WHERE id='$roleId'::uuid;" | Out-Null
    }
    catch { Write-Warning "Legacy notification fixture cleanup failed: $($_.Exception.Message)" }
}
