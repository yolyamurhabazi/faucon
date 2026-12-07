param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$candidateId = '01bc6bcd-bb5e-4a43-80e0-b5d57057cdf8'
$recruiterId = '75476db1-8794-4de5-8a84-230da6fab23f'
$jobId = 'c3000000-0000-4000-8000-000000000001'
$candidateSessionId = 'c3000000-0000-4000-8000-000000000011'
$recruiterSessionId = 'c3000000-0000-4000-8000-000000000012'
$submissionKey = 'c3000000-0000-4000-8000-000000000021'
$slug = 'qa-job-application-runtime'
$candidateVerification = $null
$recruiterVerification = $null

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
    param([string]$Method, [string]$Uri, [string]$Cookie = '', [string]$Csrf = '', [string]$Key = '', [string]$Body = '{}')
    $headers = @{ Accept = 'application/json' }
    if ($Cookie) { $headers.Cookie = $Cookie }
    if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }
    if ($Key) { $headers['Idempotency-Key'] = $Key }
    $response = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Method $Method -Uri $Uri -Headers $headers -ContentType 'application/json' -Body $Body
    $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = $response.Content }
}

$candidateSession = New-SessionSecret
$candidateCsrf = New-SessionSecret
$recruiterSession = New-SessionSecret
$recruiterCsrf = New-SessionSecret

try {
    $candidateVerification = Invoke-Database "SELECT contact_verified::text FROM identity.accounts WHERE id='$candidateId'::uuid;" -Scalar
    $recruiterVerification = Invoke-Database "SELECT contact_verified::text FROM identity.accounts WHERE id='$recruiterId'::uuid;" -Scalar
    Invoke-Database @"
DELETE FROM professional.job_interviews WHERE application_id IN (SELECT id FROM professional.job_applications WHERE job_id='$jobId'::uuid);
DELETE FROM professional.job_application_events WHERE application_id IN (SELECT id FROM professional.job_applications WHERE job_id='$jobId'::uuid);
DELETE FROM professional.job_applications WHERE job_id='$jobId'::uuid;
DELETE FROM professional.job_translations WHERE job_id='$jobId'::uuid;
DELETE FROM professional.jobs WHERE id='$jobId'::uuid;
DELETE FROM identity.sessions WHERE id IN ('$candidateSessionId'::uuid,'$recruiterSessionId'::uuid);
UPDATE identity.accounts SET contact_verified=true WHERE id IN ('$candidateId'::uuid,'$recruiterId'::uuid);
INSERT INTO professional.jobs(id,creator_id,slug,hiring_end_at,status,is_private,work_arrangement,payment_type,created_at,updated_at)
VALUES('$jobId'::uuid,'$recruiterId'::uuid,'$slug',CURRENT_TIMESTAMP+INTERVAL '7 days','published',false,'remote','negotiable',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO professional.job_translations(job_id,locale,title,summary,description)
VALUES('$jobId'::uuid,'fr','Candidature runtime vérifiée','Tester le pipeline natif','Une offre temporaire pour la preuve de bout en bout.');
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at)
SELECT '$candidateSessionId'::uuid,'$candidateId'::uuid,decode('$($candidateSession.Hash)','hex'),decode('$($candidateCsrf.Hash)','hex'),auth_version,CURRENT_TIMESTAMP+INTERVAL '30 minutes' FROM identity.account_credentials WHERE account_id='$candidateId'::uuid;
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at)
SELECT '$recruiterSessionId'::uuid,'$recruiterId'::uuid,decode('$($recruiterSession.Hash)','hex'),decode('$($recruiterCsrf.Hash)','hex'),auth_version,CURRENT_TIMESTAMP+INTERVAL '30 minutes' FROM identity.account_credentials WHERE account_id='$recruiterId'::uuid;
"@ | Out-Null

    $candidateCookie = "lms_session_v3=$($candidateSession.Raw); lms_csrf_v3=$($candidateCsrf.Raw)"
    $recruiterCookie = "lms_session_v3=$($recruiterSession.Raw); lms_csrf_v3=$($recruiterCsrf.Raw)"
    $anonymous = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/api/v3/me/jobs/$slug/application"
    $initial = Invoke-RestMethod -Uri "$WebBaseUrl/api/v3/me/jobs/$slug/application" -Headers @{ Cookie = $candidateCookie; Accept = 'application/json' }
    $created = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/jobs/$slug/applications" -Cookie $candidateCookie -Csrf $candidateCsrf.Raw -Key $submissionKey -Body '{"cover_letter":"Je souhaite contribuer à cette mission."}'
    $replayed = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/jobs/$slug/applications" -Cookie $candidateCookie -Csrf $candidateCsrf.Raw -Key $submissionKey -Body '{"cover_letter":"Ce texte ne doit pas remplacer le premier."}'
    $applicationId = [string]$created.Payload.data.application.public_id
    $recruiterList = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/recruiter/jobs/$slug/applications" -Cookie $recruiterCookie
    $pipelineBody = @{ status = 'shortlisted'; private_notes = 'Ne pas exposer au candidat'; note = 'Profil pertinent'; version = 1 } | ConvertTo-Json -Compress
    $pipeline = Invoke-JsonRequest -Method PATCH -Uri "$WebBaseUrl/api/v3/recruiter/jobs/$slug/applications/$applicationId" -Cookie $recruiterCookie -Csrf $recruiterCsrf.Raw -Body $pipelineBody
    $stale = Invoke-JsonRequest -Method PATCH -Uri "$WebBaseUrl/api/v3/recruiter/jobs/$slug/applications/$applicationId" -Cookie $recruiterCookie -Csrf $recruiterCsrf.Raw -Body $pipelineBody
    $scheduledAt = [DateTimeOffset]::UtcNow.AddDays(1).ToString('o')
    $unsafeInterviewBody = @{ scheduled_at = $scheduledAt; duration_minutes = 45; mode = 'video'; meeting_url = 'javascript:alert(1)'; version = 2 } | ConvertTo-Json -Compress
    $unsafeInterview = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/recruiter/jobs/$slug/applications/$applicationId/interviews" -Cookie $recruiterCookie -Csrf $recruiterCsrf.Raw -Body $unsafeInterviewBody
    $interviewBody = @{ scheduled_at = $scheduledAt; duration_minutes = 45; mode = 'video'; meeting_url = 'https://meet.example.test/runtime'; candidate_note = 'Préparez un exemple concret.'; private_note = 'Note interne secrète'; version = 2 } | ConvertTo-Json -Compress
    $interview = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/recruiter/jobs/$slug/applications/$applicationId/interviews" -Cookie $recruiterCookie -Csrf $recruiterCsrf.Raw -Body $interviewBody
    $candidateList = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/job-applications" -Cookie $candidateCookie
    $applyPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/jobs/$slug/apply" -Headers @{ Cookie = $candidateCookie }
    $candidatePage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/jobs/applications" -Headers @{ Cookie = $candidateCookie }
    $recruiterPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/jobs/$slug/applications" -Headers @{ Cookie = $recruiterCookie }
    $withdraw = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/job-applications/$applicationId/withdraw" -Cookie $candidateCookie -Csrf $candidateCsrf.Raw -Body '{"version":3}'
    $trace = Invoke-Database "SELECT (SELECT count(*) FROM professional.job_applications WHERE job_id='$jobId'::uuid)::text||'|'||(SELECT count(*) FROM professional.job_application_events event JOIN professional.job_applications application ON application.id=event.application_id WHERE application.job_id='$jobId'::uuid)::text||'|'||(SELECT count(*) FROM professional.job_interviews interview JOIN professional.job_applications application ON application.id=interview.application_id WHERE application.job_id='$jobId'::uuid)::text;" -Scalar
    $counts = $trace.Split('|')
    [pscustomobject]@{
        anonymous_context_status = [int]$anonymous.StatusCode
        initial_can_apply = [bool]$initial.data.can_apply
        create_status = $created.Status
        created_received = $created.Payload.data.application.status -eq 'received'
        idempotent_replay_status = $replayed.Status
        idempotent_replay_same_application = $replayed.Payload.data.application.public_id -eq $applicationId
        replay_preserved_original_letter = $replayed.Payload.data.application.cover_letter -eq 'Je souhaite contribuer à cette mission.'
        recruiter_list_status = $recruiterList.Status
        recruiter_sees_candidate = [bool]$recruiterList.Payload.data[0].applicant.public_id
        pipeline_status = $pipeline.Status
        pipeline_shortlisted = $pipeline.Payload.data.status -eq 'shortlisted'
        stale_update_status = $stale.Status
        unsafe_interview_url_status = $unsafeInterview.Status
        interview_status = $interview.Status
        pipeline_interview = $interview.Payload.data.status -eq 'interview'
        candidate_list_status = $candidateList.Status
        candidate_receives_interview = @($candidateList.Payload.data[0].interviews).Count -eq 1
        candidate_private_notes_hidden = -not $candidateList.Raw.Contains('Ne pas exposer au candidat') -and -not $candidateList.Raw.Contains('Note interne secrète')
        apply_page_status = [int]$applyPage.StatusCode
        applicant_panel_status = [int]$candidatePage.StatusCode
        recruiter_panel_status = [int]$recruiterPage.StatusCode
        pages_render_job = $applyPage.Content.Contains('Candidature runtime vérifiée') -and $candidatePage.Content.Contains('Candidature runtime vérifiée') -and $recruiterPage.Content.Contains('Pipeline des candidatures')
        withdraw_status = $withdraw.Status
        withdrawn = $withdraw.Payload.data.status -eq 'withdrawn'
        database_applications = [int]$counts[0]
        database_events = [int]$counts[1]
        database_interviews = [int]$counts[2]
    } | ConvertTo-Json -Depth 8
}
finally {
    Invoke-Database @"
DELETE FROM professional.job_interviews WHERE application_id IN (SELECT id FROM professional.job_applications WHERE job_id='$jobId'::uuid);
DELETE FROM professional.job_application_events WHERE application_id IN (SELECT id FROM professional.job_applications WHERE job_id='$jobId'::uuid);
DELETE FROM professional.job_applications WHERE job_id='$jobId'::uuid;
DELETE FROM professional.job_translations WHERE job_id='$jobId'::uuid;
DELETE FROM professional.jobs WHERE id='$jobId'::uuid;
DELETE FROM identity.sessions WHERE id IN ('$candidateSessionId'::uuid,'$recruiterSessionId'::uuid);
"@ | Out-Null
    if ($candidateVerification) { Invoke-Database "UPDATE identity.accounts SET contact_verified=$candidateVerification WHERE id='$candidateId'::uuid;" | Out-Null }
    if ($recruiterVerification) { Invoke-Database "UPDATE identity.accounts SET contact_verified=$recruiterVerification WHERE id='$recruiterId'::uuid;" | Out-Null }
}
