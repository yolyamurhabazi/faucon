param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$learnerId = '01bc6bcd-bb5e-4a43-80e0-b5d57057cdf8'
$instructorId = '75476db1-8794-4de5-8a84-230da6fab23f'
$prerequisiteCourseId = 'b2600000-0000-4000-8000-000000000001'
$targetCourseId = 'b2600000-0000-4000-8000-000000000002'
$prerequisiteRelationId = 'b2600000-0000-4000-8000-000000000003'
$prerequisiteEnrollmentId = 'b2600000-0000-4000-8000-000000000004'
$learnerSessionId = 'b2600000-0000-4000-8000-000000000011'
$requestKey = 'b2600000-0000-4000-8000-000000000021'
$anonymousKey = 'b2600000-0000-4000-8000-000000000022'
$prerequisiteSlug = 'qa-free-prerequisite-runtime'
$targetSlug = 'qa-free-enrollment-runtime'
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

function Invoke-JsonRequest {
    param(
        [Parameter(Mandatory)][string]$Method,
        [Parameter(Mandatory)][string]$Uri,
        [string]$Cookie = '',
        [string]$Csrf = '',
        [string]$Key = ''
    )
    $headers = @{ Accept = 'application/json' }
    if ($Cookie) { $headers.Cookie = $Cookie }
    if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }
    if ($Key) { $headers['Idempotency-Key'] = $Key }
    $response = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Method $Method -Uri $Uri -Headers $headers -ContentType 'application/json' -Body '{}'
    $payload = $null
    if ($response.Content) { $payload = $response.Content | ConvertFrom-Json }
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload }
}

$learnerSession = New-SessionSecret
$learnerCsrf = New-SessionSecret

try {
    $originalVerification = Invoke-Database "SELECT contact_verified::text FROM identity.accounts WHERE id = '$learnerId'::uuid;" -Scalar
    Invoke-Database @"
DELETE FROM platform.audit_events WHERE resource_type = 'learning_enrollment' AND context->>'course_public_id' IN ('$prerequisiteCourseId', '$targetCourseId');
DELETE FROM platform.outbox_events WHERE aggregate_type = 'learning_enrollment' AND payload->>'course_public_id' IN ('$prerequisiteCourseId', '$targetCourseId');
DELETE FROM platform.idempotency_keys WHERE idempotency_key IN ('$requestKey', '$anonymousKey');
DELETE FROM learning.enrollments WHERE course_id IN ('$prerequisiteCourseId'::uuid, '$targetCourseId'::uuid);
DELETE FROM learning.course_prerequisites WHERE course_id IN ('$prerequisiteCourseId'::uuid, '$targetCourseId'::uuid) OR prerequisite_course_id IN ('$prerequisiteCourseId'::uuid, '$targetCourseId'::uuid);
DELETE FROM learning.courses WHERE id IN ('$prerequisiteCourseId'::uuid, '$targetCourseId'::uuid);
DELETE FROM identity.sessions WHERE id = '$learnerSessionId'::uuid;
UPDATE identity.accounts SET contact_verified = true WHERE id = '$learnerId'::uuid;

INSERT INTO learning.courses (id, legacy_id, creator_id, teacher_id, slug, type, status, duration_minutes, price_minor, currency, created_at, updated_at)
VALUES ('$prerequisiteCourseId'::uuid, -9260001, '$instructorId'::uuid, '$instructorId'::uuid, '$prerequisiteSlug', 'course', 'active', 30, 0, 'USD', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
INSERT INTO learning.course_translations (legacy_id, course_id, locale, title, summary)
VALUES (-9260001, '$prerequisiteCourseId'::uuid, 'fr', 'Prérequis runtime contrôlé', 'Cours requis avant l’inscription gratuite.');

INSERT INTO learning.courses (id, legacy_id, creator_id, teacher_id, slug, type, status, access_days, capacity, duration_minutes, price_minor, currency, created_at, updated_at)
VALUES ('$targetCourseId'::uuid, -9260002, '$instructorId'::uuid, '$instructorId'::uuid, '$targetSlug', 'course', 'active', 10, 2, 60, 0, 'USD', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
INSERT INTO learning.course_translations (legacy_id, course_id, locale, title, summary, description)
VALUES (-9260002, '$targetCourseId'::uuid, 'fr', 'Inscription gratuite autoritaire', 'Cours gratuit de validation runtime.', 'Cette fiche prouve le parcours complet sans vente fictive.');
INSERT INTO learning.course_prerequisites (id, course_id, prerequisite_course_id, required, display_order)
VALUES ('$prerequisiteRelationId'::uuid, '$targetCourseId'::uuid, '$prerequisiteCourseId'::uuid, true, 1);

INSERT INTO identity.sessions (id, account_id, token_hash, csrf_hash, auth_version, expires_at)
SELECT '$learnerSessionId'::uuid, '$learnerId'::uuid, decode('$($learnerSession.Hash)', 'hex'), decode('$($learnerCsrf.Hash)', 'hex'), auth_version, CURRENT_TIMESTAMP + INTERVAL '30 minutes'
FROM identity.account_credentials WHERE account_id = '$learnerId'::uuid;
"@ | Out-Null

    $cookie = "lms_session_v3=$($learnerSession.Raw); lms_csrf_v3=$($learnerCsrf.Raw)"
    $page = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/course/$targetSlug" -Headers @{ Cookie = $cookie }
    $endpoint = "$WebBaseUrl/api/v3/courses/$targetSlug/enroll-free"
    $blocked = Invoke-JsonRequest -Method POST -Uri $endpoint -Cookie $cookie -Csrf $learnerCsrf.Raw -Key $requestKey

    Invoke-Database @"
INSERT INTO learning.enrollments (id, account_id, course_id, source_kind, status, access_granted_at, status_changed_at)
VALUES ('$prerequisiteEnrollmentId'::uuid, '$learnerId'::uuid, '$prerequisiteCourseId'::uuid, 'manual', 'active', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
"@ | Out-Null

    $created = Invoke-JsonRequest -Method POST -Uri $endpoint -Cookie $cookie -Csrf $learnerCsrf.Raw -Key $requestKey
    $replayed = Invoke-JsonRequest -Method POST -Uri $endpoint -Cookie $cookie -Csrf $learnerCsrf.Raw -Key $requestKey
    $courses = Invoke-RestMethod -Uri "$WebBaseUrl/api/v3/learning/me/courses" -Headers @{ Cookie = $cookie; Accept = 'application/json' }
    $learningPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/course/$targetSlug/learning" -Headers @{ Cookie = $cookie }
    $anonymous = Invoke-JsonRequest -Method POST -Uri $endpoint -Key $anonymousKey

    $trace = Invoke-Database "SELECT (SELECT count(*) FROM learning.enrollments WHERE account_id='$learnerId'::uuid AND course_id='$targetCourseId'::uuid)::text || '|' || COALESCE((SELECT source_kind FROM learning.enrollments WHERE account_id='$learnerId'::uuid AND course_id='$targetCourseId'::uuid LIMIT 1), '') || '|' || (SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='learning_enrollment' AND payload->>'course_public_id'='$targetCourseId')::text || '|' || (SELECT count(*) FROM platform.audit_events WHERE resource_type='learning_enrollment' AND context->>'course_public_id'='$targetCourseId')::text || '|' || (SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema='finance' AND table_name IN ('sales', 'sale')))::text;" -Scalar
    $counts = $trace.Split('|')
    $expiresAt = [DateTimeOffset]::Parse(
        $created.Payload.data.enrollment.expires_at,
        [Globalization.CultureInfo]::InvariantCulture,
        [Globalization.DateTimeStyles]::RoundtripKind
    )
    [pscustomobject]@{
        page_status = [int]$page.StatusCode
        page_contains_free_action = $page.Content.Contains("S’inscrire gratuitement")
        page_contains_required_prerequisite = $page.Content.Contains('Prérequis runtime contrôlé') -and $page.Content.Contains('Obligatoire')
        missing_prerequisite_status = $blocked.Status
        missing_prerequisite_code = $blocked.Payload.error.code
        created_status = $created.Status
        enrollment_state = $created.Payload.data.enrollment.status
        learning_path = $created.Payload.data.learning_path
        access_expires_at = $created.Payload.data.enrollment.expires_at
        observed_utc = [DateTimeOffset]::UtcNow.ToString('o')
        access_duration_days = [Math]::Round(($expiresAt - [DateTimeOffset]::UtcNow).TotalDays)
        idempotent_replay_same_id = $replayed.Payload.data.enrollment.public_id -eq $created.Payload.data.enrollment.public_id
        enrollment_row_count = [int]$counts[0]
        enrollment_source = $counts[1]
        learner_course_visible = @($courses.data | Where-Object { $_.course_public_id -eq $targetCourseId }).Count
        learning_page_status = [int]$learningPage.StatusCode
        learning_page_contains_course = $learningPage.Content.Contains('Inscription gratuite autoritaire')
        outbox_events = [int]$counts[2]
        audit_events = [int]$counts[3]
        finance_sale_table_present = [bool]::Parse($counts[4])
        anonymous_status = $anonymous.Status
    } | ConvertTo-Json -Depth 6
}
finally {
    Invoke-Database @"
DELETE FROM platform.audit_events WHERE resource_type = 'learning_enrollment' AND context->>'course_public_id' IN ('$prerequisiteCourseId', '$targetCourseId');
DELETE FROM platform.outbox_events WHERE aggregate_type = 'learning_enrollment' AND payload->>'course_public_id' IN ('$prerequisiteCourseId', '$targetCourseId');
DELETE FROM platform.idempotency_keys WHERE idempotency_key IN ('$requestKey', '$anonymousKey');
DELETE FROM learning.enrollments WHERE course_id IN ('$prerequisiteCourseId'::uuid, '$targetCourseId'::uuid);
DELETE FROM learning.course_prerequisites WHERE course_id IN ('$prerequisiteCourseId'::uuid, '$targetCourseId'::uuid) OR prerequisite_course_id IN ('$prerequisiteCourseId'::uuid, '$targetCourseId'::uuid);
DELETE FROM learning.courses WHERE id IN ('$prerequisiteCourseId'::uuid, '$targetCourseId'::uuid);
DELETE FROM identity.sessions WHERE id = '$learnerSessionId'::uuid;
"@ | Out-Null
    if ($originalVerification) { Invoke-Database "UPDATE identity.accounts SET contact_verified = $originalVerification WHERE id = '$learnerId'::uuid;" | Out-Null }
}
