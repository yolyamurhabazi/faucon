param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$templateAccount = '01bc6bcd-bb5e-4a43-80e0-b5d57057cdf8'
$ownerId = [guid]::NewGuid().ToString()
$memberId = [guid]::NewGuid().ToString()
$mentorId = [guid]::NewGuid().ToString()
$ownerSessionId = [guid]::NewGuid().ToString()
$memberSessionId = [guid]::NewGuid().ToString()
$mentorSessionId = [guid]::NewGuid().ToString()
$memberEmail = "startup-member-$($memberId.Substring(0, 8))@example.test"
$mentorEmail = "startup-mentor-$($mentorId.Substring(0, 8))@example.test"
$startupId = $null

function New-SessionSecret {
    $bytes = [byte[]]::new(32); $random = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $random.GetBytes($bytes) } finally { $random.Dispose() }
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $sha = [Security.Cryptography.SHA256]::Create(); try { $digest = $sha.ComputeHash([Text.Encoding]::UTF8.GetBytes($raw)) } finally { $sha.Dispose() }
    [pscustomobject]@{ Raw = $raw; Hash = ([BitConverter]::ToString($digest) -replace '-', '').ToLowerInvariant() }
}

function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('--', 'env', 'PGPASSWORD=lms_local_only_change_me', 'psql', $databaseUrl, '-v', 'ON_ERROR_STOP=1', '-q')
    if ($Scalar) { $arguments += @('-A', '-t') }; $arguments += @('-c', $Sql)
    $output = & wsl @arguments; if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }; return $output
}

function Invoke-JsonRequest {
    param([string]$Method, [string]$Uri, [string]$Cookie = '', [string]$Csrf = '', [string]$Key = '', [string]$Body = '{}')
    $headers = @{ Accept = 'application/json' }; if ($Cookie) { $headers.Cookie = $Cookie }; if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }; if ($Key) { $headers['Idempotency-Key'] = $Key }
    $request = @{ UseBasicParsing = $true; SkipHttpErrorCheck = $true; Method = $Method; Uri = $Uri; Headers = $headers }
    if ($Method -ne 'GET') { $request.ContentType = 'application/json'; $request.Body = $Body }
    $response = Invoke-WebRequest @request; $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = $response.Content; CacheControl = [string]$response.Headers['Cache-Control'] }
}

function Assert-Status($Response, [int[]]$Expected, [string]$Step) { if ($Expected -notcontains $Response.Status) { throw "$Step returned $($Response.Status): $($Response.Raw)" } }

$ownerSession = New-SessionSecret; $ownerCsrf = New-SessionSecret; $memberSession = New-SessionSecret; $memberCsrf = New-SessionSecret; $mentorSession = New-SessionSecret; $mentorCsrf = New-SessionSecret
$ownerCookie = "lms_session_v3=$($ownerSession.Raw); lms_csrf_v3=$($ownerCsrf.Raw)"; $memberCookie = "lms_session_v3=$($memberSession.Raw); lms_csrf_v3=$($memberCsrf.Raw)"
$mentorCookie = "lms_session_v3=$($mentorSession.Raw); lms_csrf_v3=$($mentorCsrf.Raw)"

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
('$ownerId'::uuid,'startup-owner-$($ownerId.Substring(0,8))@example.test','Startup Owner QA','active',true),
('$memberId'::uuid,'$memberEmail','Startup Member QA','active',true),
('$mentorId'::uuid,'$mentorEmail','Startup Mentor QA','active',true);
INSERT INTO identity.account_roles(account_id,role_id,is_primary) SELECT '$ownerId'::uuid,role_id,is_primary FROM identity.account_roles WHERE account_id='$templateAccount'::uuid;
INSERT INTO identity.account_roles(account_id,role_id,is_primary) SELECT '$memberId'::uuid,role_id,is_primary FROM identity.account_roles WHERE account_id='$templateAccount'::uuid;
INSERT INTO identity.account_roles(account_id,role_id,is_primary) SELECT '$mentorId'::uuid,role_id,is_primary FROM identity.account_roles WHERE account_id='$templateAccount'::uuid;
INSERT INTO identity.account_roles(account_id,role_id,is_primary) SELECT '$ownerId'::uuid,id,false FROM identity.roles WHERE code='organization' ON CONFLICT DO NOTHING;
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$ownerId'::uuid,1),('$memberId'::uuid,1),('$mentorId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$ownerSessionId'::uuid,'$ownerId'::uuid,decode('$($ownerSession.Hash)','hex'),decode('$($ownerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$memberSessionId'::uuid,'$memberId'::uuid,decode('$($memberSession.Hash)','hex'),decode('$($memberCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$mentorSessionId'::uuid,'$mentorId'::uuid,decode('$($mentorSession.Hash)','hex'),decode('$($mentorCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
"@ | Out-Null

    $anonymous = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/startups"
    $initial = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/startups" -Cookie $ownerCookie; Assert-Status $initial @(200) 'initial workspace'
    $createBody = @{ name = 'Faucon Impact QA'; tagline = 'Apprendre et agir'; pitch = 'Une startup temporaire pour valider le parcours complet.'; sector = 'EdTech'; stage = 'mvp'; country = 'CD'; website = 'https://example.test'; logo = ''; cover_image = '' } | ConvertTo-Json -Compress
    $missingCsrf = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/startups" -Cookie $ownerCookie -Key ([guid]::NewGuid().ToString()) -Body $createBody
    $createKey = [guid]::NewGuid().ToString(); $created = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/startups" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key $createKey -Body $createBody; Assert-Status $created @(201) 'startup create'
    $startupId = [string]$created.Payload.data.public_id
    $replayed = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/startups" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key $createKey -Body $createBody
    $divergent = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/startups" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key $createKey -Body ($createBody.Replace('Faucon Impact QA', 'Nom divergent'))
    $invited = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/startups/$startupId/invitations" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{ email = $memberEmail; role = 'editor'; title = 'CTO' } | ConvertTo-Json -Compress); Assert-Status $invited @(201) 'member invite'
    $memberBefore = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/startups" -Cookie $memberCookie
    $accepted = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/startups/$startupId/invitation-response" -Cookie $memberCookie -Csrf $memberCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{ action = 'accept' } | ConvertTo-Json -Compress); Assert-Status $accepted @(201) 'invitation accept'
    $milestone = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/startups/$startupId/milestones" -Cookie $memberCookie -Csrf $memberCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{ title = 'MVP validé'; description = 'Version testée'; target_date = '2027-01-15'; status = 'completed' } | ConvertTo-Json -Compress); Assert-Status $milestone @(201) 'milestone create'
    $program = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/startups/programs" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{ title = 'Accélérateur HTTP QA'; description = 'Programme temporaire vérifié.'; applications_open_at = '2026-01-01'; applications_close_at = '2027-12-31'; starts_at = '2028-01-01'; ends_at = '2028-06-30'; capacity = 12 } | ConvertTo-Json -Compress); Assert-Status $program @(201) 'program create'
    $programId = [string]$program.Payload.data.public_id
    $application = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/startups/programs/$programId/applications" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{ startup_id = $startupId; motivation = 'Créer un impact professionnel vérifiable.' } | ConvertTo-Json -Compress); Assert-Status $application @(201) 'program application'
    $applicationId = [string]$application.Payload.data.public_id
    $decision = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/startups/programs/$programId/applications/$applicationId/decision" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{ status = 'accepted' } | ConvertTo-Json -Compress); Assert-Status $decision @(201) 'application decision'
    $mentorship = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/startups/$startupId/mentorship-sessions" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{ program_id = $programId; mentor_email = $mentorEmail; scheduled_at = '2030-06-01T10:00:00Z'; duration_minutes = 60; meeting_link = 'https://meet.example.test/session'; agenda = 'Valider la stratégie produit.' } | ConvertTo-Json -Compress); Assert-Status $mentorship @(201) 'mentorship schedule'
    $mentorshipId = [string]$mentorship.Payload.data.public_id
    $mentorshipCompleted = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/startups/mentorship-sessions/$mentorshipId/status" -Cookie $mentorCookie -Csrf $mentorCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{ status = 'completed'; notes = 'Objectifs atteints.' } | ConvertTo-Json -Compress); Assert-Status $mentorshipCompleted @(201) 'mentorship complete'
    $ownerFinal = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/startups" -Cookie $ownerCookie
    $memberFinal = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/startups" -Cookie $memberCookie
    $mentorFinal = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/startups" -Cookie $mentorCookie
    $panel = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/startups" -Headers @{ Cookie = $ownerCookie }
    $databaseCounts = Invoke-Database "SELECT (SELECT count(*) FROM professional.startups WHERE id='$startupId'::uuid)::text||'|'||(SELECT count(*) FROM professional.startup_members WHERE startup_id='$startupId'::uuid)::text||'|'||(SELECT count(*) FROM professional.startup_milestones WHERE startup_id='$startupId'::uuid)::text||'|'||(SELECT count(*) FROM professional.incubation_programs WHERE id='$programId'::uuid)::text||'|'||(SELECT count(*) FROM professional.incubation_applications WHERE program_id='$programId'::uuid)::text||'|'||(SELECT count(*) FROM professional.mentorship_sessions WHERE id='$mentorshipId'::uuid)::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE resource_public_id IN ('$startupId','$programId','$mentorshipId'))::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id IN ('$startupId','$programId','$mentorshipId'))::text;" -Scalar
    $ownerStartup = @($ownerFinal.Payload.data.startups | Where-Object public_id -eq $startupId); $memberStartup = @($memberFinal.Payload.data.startups | Where-Object public_id -eq $startupId)
    $ownerProgram = @($ownerFinal.Payload.data.programs | Where-Object public_id -eq $programId); $memberProgram = @($memberFinal.Payload.data.programs | Where-Object public_id -eq $programId)
    [ordered]@{
        anonymous_status = $anonymous.Status; initial_status = $initial.Status; private_no_store = $initial.CacheControl.Contains('private') -and $initial.CacheControl.Contains('no-store')
        missing_csrf_status = $missingCsrf.Status; create_status = $created.Status; replay_status = $replayed.Status; replay_reused = [bool]$replayed.Payload.data.reused; divergent_status = $divergent.Status
        invite_status = $invited.Status; invitation_visible = @($memberBefore.Payload.data.invitations | Where-Object public_id -eq $startupId).Count -eq 1; accept_status = $accepted.Status; milestone_status = $milestone.Status; program_status = $program.Status; application_status = $application.Status; decision_status = $decision.Status; mentorship_status = $mentorship.Status; mentorship_complete_status = $mentorshipCompleted.Status
        owner_members = if ($ownerStartup.Count) { @($ownerStartup[0].members).Count } else { 0 }; member_role = if ($memberStartup.Count) { [string]$memberStartup[0].role } else { '' }; completed_milestone = $ownerStartup.Count -eq 1 -and @($ownerStartup[0].milestones | Where-Object status -eq 'completed').Count -eq 1
        application_motivation_visible_to_organizer = $ownerProgram.Count -eq 1 -and [string](@($ownerProgram[0].applications | Where-Object public_id -eq $applicationId)[0].motivation) -eq 'Créer un impact professionnel vérifiable.'; application_details_hidden_from_editor = $memberProgram.Count -eq 1 -and @($memberProgram[0].applications).Count -eq 0
        mentorship_visible_to_owner = @($ownerFinal.Payload.data.mentorship_sessions | Where-Object public_id -eq $mentorshipId).Count -eq 1; mentorship_visible_to_mentor = @($mentorFinal.Payload.data.mentorship_sessions | Where-Object public_id -eq $mentorshipId).Count -eq 1; mentorship_notes_private = [string](@($mentorFinal.Payload.data.mentorship_sessions | Where-Object public_id -eq $mentorshipId)[0].notes) -eq 'Objectifs atteints.'
        panel_status = [int]$panel.StatusCode; panel_renders_workspace = $panel.Content.Contains('startup-workspace') -and $panel.Content.Contains('Mes startups'); database_counts = $databaseCounts
    } | ConvertTo-Json
}
finally {
    if ($startupId) {
        Invoke-Database @"
DELETE FROM platform.outbox_events WHERE aggregate_type='professional_startup' AND aggregate_id='$startupId';
DELETE FROM platform.audit_events WHERE resource_type='professional_startup' AND resource_public_id='$startupId';
DELETE FROM platform.outbox_events WHERE aggregate_type='incubation_program' AND payload->>'actor_public_id'='$ownerId';
DELETE FROM platform.audit_events WHERE resource_type='incubation_program' AND actor_public_id='$ownerId'::uuid;
DELETE FROM platform.outbox_events WHERE aggregate_type='mentorship_session' AND payload->>'actor_public_id' IN ('$ownerId','$mentorId');
DELETE FROM platform.audit_events WHERE resource_type='mentorship_session' AND actor_public_id IN ('$ownerId'::uuid,'$mentorId'::uuid);
DELETE FROM professional.incubation_programs WHERE organization_id='$ownerId'::uuid;
DELETE FROM professional.startups WHERE id='$startupId'::uuid;
"@ | Out-Null
    }
    Invoke-Database @"
DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$ownerId'::uuid,'$memberId'::uuid,'$mentorId'::uuid);
DELETE FROM identity.accounts WHERE id IN ('$ownerId'::uuid,'$memberId'::uuid,'$mentorId'::uuid);
"@ | Out-Null
}
