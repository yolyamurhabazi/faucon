param(
    [string]$WindowsApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$LinuxApiBaseUrl = '',
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$TestDatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3_test?sslmode=disable',
    [string]$ReportPath = 'docs/migration-v3/reports/meeting-booking-lifecycle-v3.json'
)

$ErrorActionPreference = 'Stop'
$workspace = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
if ([string]::IsNullOrWhiteSpace($LinuxApiBaseUrl)) {
    $wslAddress = ((wsl.exe -d Ubuntu -- hostname -I).Trim() -split '\s+')[0]
    $LinuxApiBaseUrl = "http://${wslAddress}:8081"
}

function New-Secret {
    $bytes = [byte[]]::new(32)
    [Security.Cryptography.RandomNumberGenerator]::Fill($bytes)
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $digest = [Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($raw))
    [pscustomobject]@{ Raw = $raw; Hash = ([BitConverter]::ToString($digest) -replace '-', '').ToLowerInvariant() }
}

function New-TestSession([string]$AccountId) {
    $sessionId = [guid]::NewGuid().ToString()
    $session = New-Secret
    $csrf = New-Secret
    Invoke-Database "INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$AccountId'::uuid,1); INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES('$sessionId'::uuid,'$AccountId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');" | Out-Null
    [pscustomobject]@{ Cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"; Csrf = $csrf.Raw }
}

function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('--', 'env', 'PGPASSWORD=lms_local_only_change_me', 'psql', $databaseUrl, '-v', 'ON_ERROR_STOP=1', '-q')
    if ($Scalar) { $arguments += @('-A', '-t') }
    $arguments += @('-c', $Sql)
    $output = & wsl.exe @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    return $output
}

function Invoke-JsonRequest {
    param([string]$Method, [string]$Uri, [string]$Cookie = '', [string]$Csrf = '', [string]$Key = '', [string]$Body = '')
    $headers = @{ Accept = 'application/json' }
    if ($Cookie) { $headers.Cookie = $Cookie }
    if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }
    if ($Key) { $headers['Idempotency-Key'] = $Key }
    $request = @{ UseBasicParsing = $true; SkipHttpErrorCheck = $true; TimeoutSec = 30; Method = $Method; Uri = $Uri; Headers = $headers }
    if ($Body) { $request.ContentType = 'application/json'; $request.Body = $Body }
    $response = Invoke-WebRequest @request
    $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = [string]$response.Content }
}

function Assert-Status($Response, [int[]]$Expected, [string]$Step) {
    if ($Expected -notcontains $Response.Status) { throw "$Step returned $($Response.Status): $($Response.Raw)" }
}

Push-Location (Join-Path $workspace 'apps/backend')
try {
    & wsl.exe -d Ubuntu env "LMS_TEST_POSTGRES_URL=$TestDatabaseUrl" /usr/local/go/bin/go test -p 1 ./internal/meetingbookings ./cmd/import-meeting-bookings -count=1
    if ($LASTEXITCODE -ne 0) { throw 'Meeting booking lifecycle integration tests failed.' }
}
finally { Pop-Location }

$teacherId, $learnerId, $outsiderId = [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString()
$meetingId, $slotId, $bookingId = [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString()
$configureKey, $finishKey = [guid]::NewGuid().ToString(), [guid]::NewGuid().ToString()
$meetingLink, $meetingPassword = 'https://meet.example.test/secure-proof-room', 'proof-9427'

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,username,display_name,status,contact_verified,banned) VALUES
('$teacherId'::uuid,'meeting-teacher-$($teacherId.Substring(0,8))','Meeting Teacher QA','active',true,false),
('$learnerId'::uuid,'meeting-learner-$($learnerId.Substring(0,8))','Meeting Learner QA','active',true,false),
('$outsiderId'::uuid,'meeting-outsider-$($outsiderId.Substring(0,8))','Meeting Outsider QA','active',true,false);
INSERT INTO identity.account_roles(account_id,role_id,is_primary)
SELECT account.id,role.id,true FROM identity.accounts account CROSS JOIN identity.roles role
WHERE account.id IN ('$teacherId'::uuid,'$learnerId'::uuid,'$outsiderId'::uuid) AND role.code='admin';
INSERT INTO learning.instructor_meetings(id,creator_id,currency,online_amount_minor,disabled,created_at,updated_at)
VALUES('$meetingId'::uuid,'$teacherId'::uuid,'USD',2500,false,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO learning.instructor_meeting_times(id,meeting_id,meeting_type,day_label,time_label,starts_at,ends_at,created_at,updated_at)
VALUES('$slotId'::uuid,'$meetingId'::uuid,'online','friday','14:00-15:00','14:00','15:00',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO learning.meeting_bookings(id,meeting_time_id,learner_id,booking_date,starts_at,ends_at,currency,paid_amount_minor,meeting_type,participant_count,status,reserved_at,created_at,updated_at)
VALUES('$bookingId'::uuid,'$slotId'::uuid,'$learnerId'::uuid,CURRENT_DATE,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP+INTERVAL '1 hour','USD',2500,'online',1,'pending',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
"@ | Out-Null
    $teacher = New-TestSession $teacherId
    $learner = New-TestSession $learnerId
    $outsider = New-TestSession $outsiderId

    $anonymousWindows = Invoke-JsonRequest GET "$WindowsApiBaseUrl/api/v3/me/meeting-bookings/requests/$bookingId/access"
    $anonymousLinux = Invoke-JsonRequest GET "$LinuxApiBaseUrl/api/v3/me/meeting-bookings/reservations/$bookingId/access"
    $teacherBefore = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/me/meeting-bookings/requests" -Cookie $teacher.Cookie
    Assert-Status $teacherBefore @(200) 'teacher booking list before access'

    $accessBody = @{ link = $meetingLink; password = $meetingPassword } | ConvertTo-Json -Compress
    $missingCsrf = Invoke-JsonRequest PUT "$WebBaseUrl/api/v3/me/meeting-bookings/requests/$bookingId/access" -Cookie $teacher.Cookie -Key ([guid]::NewGuid().ToString()) -Body $accessBody
    $configured = Invoke-JsonRequest PUT "$WebBaseUrl/api/v3/me/meeting-bookings/requests/$bookingId/access" -Cookie $teacher.Cookie -Csrf $teacher.Csrf -Key $configureKey -Body $accessBody
    Assert-Status $configured @(200) 'configure meeting access'
    $configureReplay = Invoke-JsonRequest PUT "$LinuxApiBaseUrl/api/v3/me/meeting-bookings/requests/$bookingId/access" -Cookie $teacher.Cookie -Csrf $teacher.Csrf -Key $configureKey -Body $accessBody
    Assert-Status $configureReplay @(200) 'replay meeting access configuration'
    $configureConflict = Invoke-JsonRequest PUT "$WindowsApiBaseUrl/api/v3/me/meeting-bookings/requests/$bookingId/access" -Cookie $teacher.Cookie -Csrf $teacher.Csrf -Key $configureKey -Body ($accessBody.Replace($meetingPassword, 'different-code'))

    $teacherAccess = Invoke-JsonRequest GET "$LinuxApiBaseUrl/api/v3/me/meeting-bookings/requests/$bookingId/access" -Cookie $teacher.Cookie
    $learnerAccess = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/me/meeting-bookings/reservations/$bookingId/access" -Cookie $learner.Cookie
    $outsiderAccess = Invoke-JsonRequest GET "$WindowsApiBaseUrl/api/v3/me/meeting-bookings/reservations/$bookingId/access" -Cookie $outsider.Cookie
    $teacherWindows = Invoke-JsonRequest GET "$WindowsApiBaseUrl/api/v3/me/meeting-bookings/requests" -Cookie $teacher.Cookie
    $teacherLinux = Invoke-JsonRequest GET "$LinuxApiBaseUrl/api/v3/me/meeting-bookings/requests" -Cookie $teacher.Cookie
    $panel = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -TimeoutSec 30 -Uri "$WebBaseUrl/panel/meetings/requests" -Headers @{ Cookie = $teacher.Cookie }

    $missingFinishCsrf = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/me/meeting-bookings/reservations/$bookingId/finish" -Cookie $learner.Cookie -Key ([guid]::NewGuid().ToString()) -Body '{}'
    $finished = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/me/meeting-bookings/reservations/$bookingId/finish" -Cookie $learner.Cookie -Csrf $learner.Csrf -Key $finishKey -Body '{}'
    Assert-Status $finished @(200) 'finish meeting'
    $finishReplay = Invoke-JsonRequest POST "$WindowsApiBaseUrl/api/v3/me/meeting-bookings/reservations/$bookingId/finish" -Cookie $learner.Cookie -Csrf $learner.Csrf -Key $finishKey -Body '{}'
    Assert-Status $finishReplay @(200) 'replay meeting finish'
    $secondFinish = Invoke-JsonRequest POST "$LinuxApiBaseUrl/api/v3/me/meeting-bookings/reservations/$bookingId/finish" -Cookie $learner.Cookie -Csrf $learner.Csrf -Key ([guid]::NewGuid().ToString()) -Body '{}'
    $accessAfterFinish = Invoke-JsonRequest GET "$WindowsApiBaseUrl/api/v3/me/meeting-bookings/reservations/$bookingId/access" -Cookie $learner.Cookie

    $persistence = Invoke-Database "SELECT status||'|'||(access_details_encrypted IS NOT NULL)::text||'|'||(access_details_digest IS NOT NULL)::text||'|'||(finished_by='$learnerId'::uuid)::text||'|'||(finished_at IS NOT NULL)::text FROM learning.meeting_bookings WHERE id='$bookingId'::uuid;" -Scalar
    $secretLeaks = Invoke-Database "SELECT (SELECT count(*) FROM learning.meeting_bookings WHERE id='$bookingId'::uuid AND encode(access_details_encrypted,'escape') LIKE '%$meetingPassword%')+(SELECT count(*) FROM platform.audit_events WHERE resource_public_id='$bookingId' AND changes::text LIKE '%$meetingPassword%')+(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id='$bookingId' AND payload::text LIKE '%$meetingPassword%');" -Scalar
    $audit = Invoke-Database "SELECT (SELECT count(*) FROM platform.audit_events WHERE resource_public_id='$bookingId' AND action='learning.meeting_booking.access_configured')::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE resource_public_id='$bookingId' AND action='learning.meeting_booking.access_viewed')::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE resource_public_id='$bookingId' AND action='learning.meeting_booking.finished')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id='$bookingId')::text;" -Scalar
    $openapi = Get-Content -Raw (Join-Path $workspace 'apps/backend/api/openapi.v3.json') | ConvertFrom-Json
    $teacherItem = @($teacherWindows.Payload.data.items)[0]
    $assertions = [ordered]@{
        migration_version_86 = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar) -ge 86
        windows_and_linux_require_session = $anonymousWindows.Status -eq 401 -and $anonymousLinux.Status -eq 401
        pending_capabilities_are_safe = $teacherBefore.Status -eq 200 -and [bool]@($teacherBefore.Payload.data.items)[0].capabilities.can_configure_access -and -not [bool]@($teacherBefore.Payload.data.items)[0].capabilities.can_join
        csrf_required_for_access = $missingCsrf.Status -eq 403
        access_configured = $configured.Status -eq 200 -and $configured.Payload.data.status -eq 'open' -and [bool]$configured.Payload.data.access_configured
        access_replay_idempotent = $configureReplay.Status -eq 200 -and [bool]$configureReplay.Payload.data.reused
        divergent_access_replay_rejected = $configureConflict.Status -eq 409 -and $configureConflict.Payload.error.code -eq 'idempotency_conflict'
        both_participants_receive_access = $teacherAccess.Status -eq 200 -and $learnerAccess.Status -eq 200 -and $teacherAccess.Payload.data.link -eq $meetingLink -and $learnerAccess.Payload.data.password -eq $meetingPassword
        outsider_cannot_discover_booking = $outsiderAccess.Status -eq 404
        lists_never_expose_secret = -not $teacherWindows.Raw.Contains($meetingLink) -and -not $teacherWindows.Raw.Contains($meetingPassword) -and [bool]$teacherItem.capabilities.can_join
        windows_linux_contract_equal = ($teacherWindows.Payload.data | ConvertTo-Json -Depth 8 -Compress) -eq ($teacherLinux.Payload.data | ConvertTo-Json -Depth 8 -Compress)
        native_page_has_lifecycle_actions = [int]$panel.StatusCode -eq 200 -and $panel.Content.Contains("Configurer l’accès à la séance") -and $panel.Content.Contains('Terminer le rendez-vous')
        csrf_required_for_finish = $missingFinishCsrf.Status -eq 403
        finish_and_replay_are_idempotent = $finished.Status -eq 200 -and $finished.Payload.data.status -eq 'finished' -and $finishReplay.Status -eq 200 -and [bool]$finishReplay.Payload.data.reused
        invalid_second_finish_rejected = $secondFinish.Status -eq 409 -and $secondFinish.Payload.error.code -eq 'invalid_transition'
        access_revoked_after_finish = $accessAfterFinish.Status -eq 409 -and $accessAfterFinish.Payload.error.code -eq 'access_unavailable'
        encrypted_persistence_and_actor = $persistence -eq 'finished|true|true|true|true' -and [int]$secretLeaks -eq 0
        lifecycle_is_audited = $audit -eq '1|2|1|2'
        openapi_five_operations = $null -ne $openapi.paths.'/api/v3/me/meeting-bookings/reservations/{identifier}/access'.get -and $null -ne $openapi.paths.'/api/v3/me/meeting-bookings/requests/{identifier}/access'.get -and $null -ne $openapi.paths.'/api/v3/me/meeting-bookings/requests/{identifier}/access'.put -and $null -ne $openapi.paths.'/api/v3/me/meeting-bookings/reservations/{identifier}/finish'.post -and $null -ne $openapi.paths.'/api/v3/me/meeting-bookings/requests/{identifier}/finish'.post
        repository_security_tests = $true
    }
    $passed = @($assertions.Values | Where-Object { $_ -ne $true }).Count -eq 0
    $report = [ordered]@{ schema_version = 1; generated_at = (Get-Date).ToUniversalTime().ToString('o'); assertions = $assertions; evidence = [ordered]@{ booking_public_id = $bookingId; persistence = $persistence; audit = $audit; secret_leaks = [int]$secretLeaks }; result = if ($passed) { 'passed' } else { 'failed' } }
    $destination = Join-Path $workspace $ReportPath
    $report | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $destination -Encoding utf8
    $report | ConvertTo-Json -Depth 8
    if (-not $passed) { exit 1 }
}
finally {
    Invoke-Database @"
DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$teacherId'::uuid,'$learnerId'::uuid,'$outsiderId'::uuid);
DELETE FROM platform.audit_events WHERE actor_public_id IN ('$teacherId'::uuid,'$learnerId'::uuid,'$outsiderId'::uuid);
DELETE FROM platform.outbox_events WHERE aggregate_id='$bookingId';
DELETE FROM learning.meeting_bookings WHERE id='$bookingId'::uuid;
DELETE FROM learning.instructor_meeting_times WHERE id='$slotId'::uuid;
DELETE FROM learning.instructor_meetings WHERE id='$meetingId'::uuid;
DELETE FROM identity.accounts WHERE id IN ('$teacherId'::uuid,'$learnerId'::uuid,'$outsiderId'::uuid);
"@ | Out-Null
}
