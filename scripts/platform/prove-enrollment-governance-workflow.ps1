param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$adminId = 'cae5321f-8073-4436-866d-71bf701c06db'
$learnerId = '01bc6bcd-bb5e-4a43-80e0-b5d57057cdf8'
$instructorId = '75476db1-8794-4de5-8a84-230da6fab23f'
$courseId = 'b2500000-0000-4000-8000-000000000001'
$adminSessionId = 'b2500000-0000-4000-8000-000000000011'
$learnerSessionId = 'b2500000-0000-4000-8000-000000000012'
$createKey = 'b2500000-0000-4000-8000-000000000021'
$accessKey = 'b2500000-0000-4000-8000-000000000022'
$revokeKey = 'b2500000-0000-4000-8000-000000000023'
$restoreKey = 'b2500000-0000-4000-8000-000000000024'
$originalVerification = $null

function New-SessionSecret {
    $bytes = [byte[]]::new(32)
    [Security.Cryptography.RandomNumberGenerator]::Fill($bytes)
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $digest = [Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($raw))
    [pscustomobject]@{ Raw = $raw; Hash = [Convert]::ToHexString($digest).ToLowerInvariant() }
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

function Get-Status([string]$Uri, [string]$Cookie = '') {
    try {
        $headers = @{}
        if ($Cookie) { $headers.Cookie = $Cookie }
        $response = Invoke-WebRequest -UseBasicParsing -Uri $Uri -Headers $headers -ErrorAction Stop
        return [int]$response.StatusCode
    }
    catch { return [int]$_.Exception.Response.StatusCode }
}

function Invoke-Mutation([string]$Method, [string]$Uri, [string]$Cookie, [string]$Csrf, [string]$Key, [hashtable]$Body) {
    Invoke-RestMethod -Method $Method -Uri $Uri -Headers @{ Cookie = $Cookie; 'X-CSRF-Token' = $Csrf; 'Idempotency-Key' = $Key; Accept = 'application/json' } -ContentType 'application/json' -Body ($Body | ConvertTo-Json -Compress)
}

$adminSession = New-SessionSecret
$adminCsrf = New-SessionSecret
$learnerSession = New-SessionSecret
$learnerCsrf = New-SessionSecret

try {
    $originalVerification = Invoke-Database "SELECT string_agg(id::text || ':' || contact_verified::text, ',' ORDER BY id::text) FROM identity.accounts WHERE id IN ('$adminId'::uuid, '$learnerId'::uuid, '$instructorId'::uuid);" -Scalar
    Invoke-Database @"
DELETE FROM platform.audit_events WHERE resource_type = 'learning_enrollment' AND context->>'course_public_id' = '$courseId';
DELETE FROM platform.outbox_events WHERE aggregate_type = 'learning_enrollment' AND payload->>'course_public_id' = '$courseId';
DELETE FROM platform.idempotency_keys WHERE idempotency_key IN ('$createKey', '$accessKey', '$revokeKey', '$restoreKey');
DELETE FROM learning.enrollments WHERE course_id = '$courseId'::uuid;
DELETE FROM learning.courses WHERE id = '$courseId'::uuid;
DELETE FROM identity.sessions WHERE id IN ('$adminSessionId'::uuid, '$learnerSessionId'::uuid);
UPDATE identity.accounts SET contact_verified = true WHERE id IN ('$adminId'::uuid, '$learnerId'::uuid, '$instructorId'::uuid);

INSERT INTO learning.courses (id, legacy_id, creator_id, teacher_id, slug, type, status, access_days, duration_minutes, price_minor, currency, created_at, updated_at)
VALUES ('$courseId'::uuid, -9250001, '$instructorId'::uuid, '$instructorId'::uuid, 'qa-enrollment-governance-runtime', 'course', 'active', 30, 45, 0, 'USD', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
INSERT INTO learning.course_translations (legacy_id, course_id, locale, title)
VALUES (-9250001, '$courseId'::uuid, 'fr', 'Inscription administrée contrôlée');

INSERT INTO identity.sessions (id, account_id, token_hash, csrf_hash, auth_version, expires_at)
SELECT '$adminSessionId'::uuid, '$adminId'::uuid, decode('$($adminSession.Hash)', 'hex'), decode('$($adminCsrf.Hash)', 'hex'), auth_version, CURRENT_TIMESTAMP + INTERVAL '30 minutes'
FROM identity.account_credentials WHERE account_id = '$adminId'::uuid;
INSERT INTO identity.sessions (id, account_id, token_hash, csrf_hash, auth_version, expires_at)
SELECT '$learnerSessionId'::uuid, '$learnerId'::uuid, decode('$($learnerSession.Hash)', 'hex'), decode('$($learnerCsrf.Hash)', 'hex'), auth_version, CURRENT_TIMESTAMP + INTERVAL '30 minutes'
FROM identity.account_credentials WHERE account_id = '$learnerId'::uuid;
"@ | Out-Null

    $adminCookie = "lms_session_v3=$($adminSession.Raw); lms_csrf_v3=$($adminCsrf.Raw)"
    $learnerCookie = "lms_session_v3=$($learnerSession.Raw); lms_csrf_v3=$($learnerCsrf.Raw)"
    $endpoint = "$WebBaseUrl/api/v3/admin/enrollments"
    $createBody = @{ course_public_id = $courseId; learner_public_id = $learnerId }
    $created = Invoke-Mutation -Method POST -Uri $endpoint -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $createKey -Body $createBody
    $replayed = Invoke-Mutation -Method POST -Uri $endpoint -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $createKey -Body $createBody
    $enrollmentId = $created.data.public_id
    $listed = Invoke-RestMethod -Uri "$endpoint`?course=$courseId&status=active&source=manual" -Headers @{ Cookie = $adminCookie; Accept = 'application/json' }
    $options = Invoke-RestMethod -Uri "$endpoint/options?kind=courses&search=Inscription%20administr%C3%A9e" -Headers @{ Cookie = $adminCookie; Accept = 'application/json' }
    $page = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/enrollments?course=$courseId" -Headers @{ Cookie = $adminCookie }
    $beforeRevoke = Invoke-RestMethod -Uri "$WebBaseUrl/api/v3/learning/me/courses" -Headers @{ Cookie = $learnerCookie; Accept = 'application/json' }

    $future = (Get-Date).ToUniversalTime().AddDays(60).ToString('o')
    $updated = Invoke-Mutation -Method PATCH -Uri "$endpoint/$enrollmentId/access" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $accessKey -Body @{ unlimited = $false; access_expires_at = $future }
    $revoked = Invoke-Mutation -Method POST -Uri "$endpoint/$enrollmentId/revoke" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $revokeKey -Body @{ reason = 'Contrôle runtime de révocation' }
    $afterRevoke = Invoke-RestMethod -Uri "$WebBaseUrl/api/v3/learning/me/courses" -Headers @{ Cookie = $learnerCookie; Accept = 'application/json' }
    $restored = Invoke-Mutation -Method POST -Uri "$endpoint/$enrollmentId/restore" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $restoreKey -Body @{}
    $afterRestore = Invoke-RestMethod -Uri "$WebBaseUrl/api/v3/learning/me/courses" -Headers @{ Cookie = $learnerCookie; Accept = 'application/json' }

    $trace = Invoke-Database "SELECT (SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='learning_enrollment' AND aggregate_id='$enrollmentId')::text || '|' || (SELECT count(*) FROM platform.audit_events WHERE resource_type='learning_enrollment' AND resource_public_id='$enrollmentId')::text;" -Scalar
    $counts = $trace.Split('|')
    [pscustomobject]@{
        page_status = [int]$page.StatusCode
        page_contains_workspace = $page.Content.Contains('Gestion des inscriptions') -and $page.Content.Contains('Inscription administrée contrôlée')
        created_status = $created.data.status
        idempotent_replay_same_id = $replayed.data.public_id -eq $enrollmentId
        filtered_count = @($listed.data).Count
        option_count = @($options.data).Count
        learner_access_before_revoke = @($beforeRevoke.data | Where-Object { $_.course_public_id -eq $courseId }).Count
        access_expiry_updated = [bool]$updated.data.access_expires_at
        revoked_status = $revoked.data.status
        learner_access_after_revoke = @($afterRevoke.data | Where-Object { $_.course_public_id -eq $courseId }).Count
        restored_status = $restored.data.status
        learner_access_after_restore = @($afterRestore.data | Where-Object { $_.course_public_id -eq $courseId }).Count
        outbox_events = [int]$counts[0]
        audit_events = [int]$counts[1]
        learner_admin_status = Get-Status -Uri $endpoint -Cookie $learnerCookie
        anonymous_admin_status = Get-Status -Uri $endpoint
    } | ConvertTo-Json -Depth 5
}
finally {
    Invoke-Database @"
DELETE FROM platform.audit_events WHERE resource_type = 'learning_enrollment' AND context->>'course_public_id' = '$courseId';
DELETE FROM platform.outbox_events WHERE aggregate_type = 'learning_enrollment' AND payload->>'course_public_id' = '$courseId';
DELETE FROM platform.idempotency_keys WHERE idempotency_key IN ('$createKey', '$accessKey', '$revokeKey', '$restoreKey');
DELETE FROM learning.enrollments WHERE course_id = '$courseId'::uuid;
DELETE FROM learning.courses WHERE id = '$courseId'::uuid;
DELETE FROM identity.sessions WHERE id IN ('$adminSessionId'::uuid, '$learnerSessionId'::uuid);
"@ | Out-Null
    if ($originalVerification) {
        foreach ($entry in $originalVerification.Split(',')) {
            $parts = $entry.Split(':')
            if ($parts.Count -eq 2) { Invoke-Database "UPDATE identity.accounts SET contact_verified = $($parts[1]) WHERE id = '$($parts[0])'::uuid;" | Out-Null }
        }
    }
}
