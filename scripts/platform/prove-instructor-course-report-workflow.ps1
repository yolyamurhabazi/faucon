param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$learnerId = '01bc6bcd-bb5e-4a43-80e0-b5d57057cdf8'
$instructorId = '75476db1-8794-4de5-8a84-230da6fab23f'
$courseId = 'a2400000-0000-4000-8000-000000000001'
$chapterId = 'a2400000-0000-4000-8000-000000000002'
$sessionId = 'a2400000-0000-4000-8000-000000000003'
$quizId = 'a2400000-0000-4000-8000-000000000004'
$assignmentId = 'a2400000-0000-4000-8000-000000000005'
$instructorSessionId = 'a2400000-0000-4000-8000-000000000011'
$learnerSessionId = 'a2400000-0000-4000-8000-000000000012'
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

$instructorSession = New-SessionSecret
$instructorCsrf = New-SessionSecret
$learnerSession = New-SessionSecret
$learnerCsrf = New-SessionSecret

try {
    $originalVerification = Invoke-Database "SELECT string_agg(id::text || ':' || contact_verified::text, ',' ORDER BY id::text) FROM identity.accounts WHERE id IN ('$learnerId'::uuid, '$instructorId'::uuid);" -Scalar
    Invoke-Database @"
DELETE FROM learning.quiz_attempts WHERE quiz_item_id = '$quizId'::uuid;
DELETE FROM learning.assignment_attempts WHERE assignment_item_id = '$assignmentId'::uuid;
DELETE FROM learning.item_completions WHERE chapter_item_id IN ('$sessionId'::uuid, '$quizId'::uuid, '$assignmentId'::uuid);
DELETE FROM learning.activity_sessions WHERE course_id = '$courseId'::uuid;
DELETE FROM learning.enrollments WHERE course_id = '$courseId'::uuid;
DELETE FROM learning.courses WHERE id = '$courseId'::uuid;
DELETE FROM identity.sessions WHERE id IN ('$instructorSessionId'::uuid, '$learnerSessionId'::uuid);
UPDATE identity.accounts SET contact_verified = true WHERE id IN ('$learnerId'::uuid, '$instructorId'::uuid);

INSERT INTO learning.courses (id, legacy_id, creator_id, teacher_id, slug, type, status, duration_minutes, price_minor, currency, created_at, updated_at)
VALUES ('$courseId'::uuid, -9240001, '$instructorId'::uuid, '$instructorId'::uuid, 'qa-instructor-report-runtime', 'course', 'active', 120, 0, 'USD', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
INSERT INTO learning.course_translations (legacy_id, course_id, locale, title)
VALUES (-9240001, '$courseId'::uuid, 'fr', 'Rapport pédagogique contrôlé');
INSERT INTO learning.chapters (id, legacy_id, course_id, author_id, status, created_at)
VALUES ('$chapterId'::uuid, -9240002, '$courseId'::uuid, '$instructorId'::uuid, 'active', CURRENT_TIMESTAMP);
INSERT INTO learning.chapter_translations (legacy_id, chapter_id, locale, title)
VALUES (-9240002, '$chapterId'::uuid, 'fr', 'Progression contrôlée');
INSERT INTO learning.chapter_items (id, legacy_id, chapter_id, author_id, item_type, item_legacy_id, display_order, created_at) VALUES
('$sessionId'::uuid, -9240003, '$chapterId'::uuid, '$instructorId'::uuid, 'session', -9240003, 1, CURRENT_TIMESTAMP),
('$quizId'::uuid, -9240004, '$chapterId'::uuid, '$instructorId'::uuid, 'quiz', -9240004, 2, CURRENT_TIMESTAMP),
('$assignmentId'::uuid, -9240005, '$chapterId'::uuid, '$instructorId'::uuid, 'assignment', -9240005, 3, CURRENT_TIMESTAMP);
INSERT INTO learning.live_sessions (chapter_item_id, legacy_id, creator_id, status, scheduled_at, duration_minutes, attendance_enabled, created_at, updated_at)
VALUES ('$sessionId'::uuid, -9240003, '$instructorId'::uuid, 'active', CURRENT_TIMESTAMP + INTERVAL '1 hour', 60, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
INSERT INTO learning.quizzes (chapter_item_id, legacy_id, creator_id, status, pass_mark, total_mark, created_at, updated_at)
VALUES ('$quizId'::uuid, -9240004, '$instructorId'::uuid, 'active', 5, 10, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
INSERT INTO learning.assignments (chapter_item_id, legacy_id, creator_id, status, grade, pass_grade, created_at)
VALUES ('$assignmentId'::uuid, -9240005, '$instructorId'::uuid, 'active', 20, 10, CURRENT_TIMESTAMP);
INSERT INTO learning.enrollments (account_id, course_id, source_kind, status, access_granted_at)
VALUES ('$learnerId'::uuid, '$courseId'::uuid, 'manual', 'active', CURRENT_TIMESTAMP - INTERVAL '1 day');
INSERT INTO learning.item_completions (account_id, chapter_item_id, source_kind, completed_at) VALUES
('$learnerId'::uuid, '$sessionId'::uuid, 'system', CURRENT_TIMESTAMP),
('$learnerId'::uuid, '$quizId'::uuid, 'quiz_passed', CURRENT_TIMESTAMP),
('$learnerId'::uuid, '$assignmentId'::uuid, 'assignment_passed', CURRENT_TIMESTAMP);
INSERT INTO learning.activity_sessions (legacy_id, account_id, course_id, page, entered_at, exited_at, seconds_spent)
VALUES (-9240006, '$learnerId'::uuid, '$courseId'::uuid, 'learning_page', CURRENT_TIMESTAMP - INTERVAL '1 hour', CURRENT_TIMESTAMP, 3600);
INSERT INTO learning.live_session_attendance (session_item_id, account_id, status, source_kind, joined_at)
VALUES ('$sessionId'::uuid, '$learnerId'::uuid, 'present', 'manual', CURRENT_TIMESTAMP);
INSERT INTO learning.quiz_attempts (quiz_item_id, account_id, status, user_grade, submitted_at, attempt_number, started_at, completed_at)
VALUES ('$quizId'::uuid, '$learnerId'::uuid, 'passed', 8, CURRENT_TIMESTAMP, 1, CURRENT_TIMESTAMP - INTERVAL '1 hour', CURRENT_TIMESTAMP);
INSERT INTO learning.assignment_attempts (assignment_item_id, account_id, instructor_id, status, grade, submitted_at, updated_at, graded_at, reviewed_by)
VALUES ('$assignmentId'::uuid, '$learnerId'::uuid, '$instructorId'::uuid, 'passed', 16, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, '$instructorId'::uuid);

INSERT INTO identity.sessions (id, account_id, token_hash, csrf_hash, auth_version, expires_at)
SELECT '$instructorSessionId'::uuid, '$instructorId'::uuid, decode('$($instructorSession.Hash)', 'hex'), decode('$($instructorCsrf.Hash)', 'hex'), auth_version, CURRENT_TIMESTAMP + INTERVAL '30 minutes'
FROM identity.account_credentials WHERE account_id = '$instructorId'::uuid;
INSERT INTO identity.sessions (id, account_id, token_hash, csrf_hash, auth_version, expires_at)
SELECT '$learnerSessionId'::uuid, '$learnerId'::uuid, decode('$($learnerSession.Hash)', 'hex'), decode('$($learnerCsrf.Hash)', 'hex'), auth_version, CURRENT_TIMESTAMP + INTERVAL '30 minutes'
FROM identity.account_credentials WHERE account_id = '$learnerId'::uuid;
"@ | Out-Null

    $instructorCookie = "lms_session_v3=$($instructorSession.Raw); lms_csrf_v3=$($instructorCsrf.Raw)"
    $learnerCookie = "lms_session_v3=$($learnerSession.Raw); lms_csrf_v3=$($learnerCsrf.Raw)"
    $endpoint = "$WebBaseUrl/api/v3/instructor/courses/$courseId/report?sort=progress_high"
    $filteredEndpoint = "$WebBaseUrl/api/v3/instructor/courses/$courseId/report?status=completed"
    $coursesEndpoint = "$WebBaseUrl/api/v3/instructor/courses?search=Rapport%20p%C3%A9dagogique%20contr%C3%B4l%C3%A9&sort=learners_high"
    $owner = Invoke-RestMethod -Uri $endpoint -Headers @{ Cookie = $instructorCookie; Accept = 'application/json' }
    $filtered = Invoke-RestMethod -Uri $filteredEndpoint -Headers @{ Cookie = $instructorCookie; Accept = 'application/json' }
    $courses = Invoke-RestMethod -Uri $coursesEndpoint -Headers @{ Cookie = $instructorCookie; Accept = 'application/json' }
    $learnerCourses = Invoke-RestMethod -Uri $coursesEndpoint -Headers @{ Cookie = $learnerCookie; Accept = 'application/json' }
    $page = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/courses/$courseId/report" -Headers @{ Cookie = $instructorCookie }
    $coursesPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/courses?search=Rapport%20p%C3%A9dagogique%20contr%C3%B4l%C3%A9" -Headers @{ Cookie = $instructorCookie }
    $serialized = $owner.data | ConvertTo-Json -Depth 10 -Compress

    [pscustomobject]@{
        page_status = [int]$page.StatusCode
        page_contains_report = $page.Content.Contains('Rapport du cours') -and $page.Content.Contains('Rapport pédagogique contrôlé')
        api_course_id = $owner.data.course.public_id
        learners_total = $owner.data.summary.learners_total
        completed_learners = $owner.data.summary.completed_learners
        average_progress_percent = $owner.data.summary.average_progress_percent
        learning_minutes = $owner.data.summary.learning_minutes
        quiz_average_percent = $owner.data.summary.quiz_average_percent
        assignment_average_percent = $owner.data.summary.assignment_average_percent
        attendance_present = $owner.data.summary.attendance_present
        filtered_learner_count = @($filtered.data.learners).Count
        private_contacts_hidden = -not $serialized.Contains('email') -and -not $serialized.Contains('mobile') -and -not $serialized.Contains('storage_path')
        learner_status = Get-Status -Uri $endpoint -Cookie $learnerCookie
        anonymous_status = Get-Status -Uri $endpoint
        courses_page_status = [int]$coursesPage.StatusCode
        courses_page_contains_fixture = $coursesPage.Content.Contains('Mes cours') -and $coursesPage.Content.Contains('Rapport pédagogique contrôlé')
        owner_course_count = @($courses.data).Count
        owner_course_learners = $courses.data[0].learners_count
        owner_course_completed = $courses.data[0].completed_learners
        learner_course_count = @($learnerCourses.data).Count
        anonymous_courses_status = Get-Status -Uri $coursesEndpoint
    } | ConvertTo-Json -Depth 5
}
finally {
    Invoke-Database @"
DELETE FROM learning.quiz_attempts WHERE quiz_item_id = '$quizId'::uuid;
DELETE FROM learning.assignment_attempts WHERE assignment_item_id = '$assignmentId'::uuid;
DELETE FROM learning.item_completions WHERE chapter_item_id IN ('$sessionId'::uuid, '$quizId'::uuid, '$assignmentId'::uuid);
DELETE FROM learning.activity_sessions WHERE course_id = '$courseId'::uuid;
DELETE FROM learning.enrollments WHERE course_id = '$courseId'::uuid;
DELETE FROM learning.courses WHERE id = '$courseId'::uuid;
DELETE FROM identity.sessions WHERE id IN ('$instructorSessionId'::uuid, '$learnerSessionId'::uuid);
"@ | Out-Null
    if ($originalVerification) {
        foreach ($entry in $originalVerification.Split(',')) {
            $parts = $entry.Split(':')
            if ($parts.Count -eq 2) { Invoke-Database "UPDATE identity.accounts SET contact_verified = $($parts[1]) WHERE id = '$($parts[0])'::uuid;" | Out-Null }
        }
    }
}
