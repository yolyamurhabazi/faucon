param([string]$WebBaseUrl = 'http://localhost:3000')

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$templateAccount = '01bc6bcd-bb5e-4a43-80e0-b5d57057cdf8'
$clientId = [guid]::NewGuid().ToString()
$freelancerId = [guid]::NewGuid().ToString()
$clientSessionId = [guid]::NewGuid().ToString()
$freelancerSessionId = [guid]::NewGuid().ToString()
$missionId = $null
$serviceId = $null
$proposalId = $null
$contractId = $null
$milestoneId = $null
$missionTitle = "Mission HTTP $($clientId.Substring(0, 8))"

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
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = $response.Content }
}

function Assert-Status($Response, [int[]]$Expected, [string]$Step) {
    if ($Expected -notcontains $Response.Status) { throw "$Step returned $($Response.Status): $($Response.Raw)" }
}

$clientSession = New-SessionSecret
$clientCsrf = New-SessionSecret
$freelancerSession = New-SessionSecret
$freelancerCsrf = New-SessionSecret
$clientCookie = "lms_session_v3=$($clientSession.Raw); lms_csrf_v3=$($clientCsrf.Raw)"
$freelancerCookie = "lms_session_v3=$($freelancerSession.Raw); lms_csrf_v3=$($freelancerCsrf.Raw)"

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,display_name,status,contact_verified) VALUES
('$clientId'::uuid,'Client Freelance QA','active',true),('$freelancerId'::uuid,'Freelancer QA','active',true);
INSERT INTO identity.account_roles(account_id,role_id,is_primary)
SELECT '$clientId'::uuid,role_id,is_primary FROM identity.account_roles WHERE account_id='$templateAccount'::uuid;
INSERT INTO identity.account_roles(account_id,role_id,is_primary)
SELECT '$freelancerId'::uuid,role_id,is_primary FROM identity.account_roles WHERE account_id='$templateAccount'::uuid;
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$clientId'::uuid,1),('$freelancerId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$clientSessionId'::uuid,'$clientId'::uuid,decode('$($clientSession.Hash)','hex'),decode('$($clientCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$freelancerSessionId'::uuid,'$freelancerId'::uuid,decode('$($freelancerSession.Hash)','hex'),decode('$($freelancerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
"@ | Out-Null

    $anonymous = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/freelance"
    $initial = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/freelance" -Cookie $clientCookie
    Assert-Status $initial @(200) 'initial workspace'

    $missionBody = @{ title = $missionTitle; description = 'Créer une application démontrable avec documentation et tests.'; budget_min_minor = 20000; budget_max_minor = 40000; currency = 'USD'; budget_type = 'fixed'; deadline = ''; visibility = 'public' } | ConvertTo-Json -Compress
    $missingCsrf = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/freelance/missions" -Cookie $clientCookie -Key ([guid]::NewGuid().ToString()) -Body $missionBody
    $missionKey = [guid]::NewGuid().ToString()
    $mission = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/freelance/missions" -Cookie $clientCookie -Csrf $clientCsrf.Raw -Key $missionKey -Body $missionBody
    Assert-Status $mission @(201) 'mission create'
    $missionId = [string]$mission.Payload.data.public_id
    $missionReplay = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/freelance/missions" -Cookie $clientCookie -Csrf $clientCsrf.Raw -Key $missionKey -Body $missionBody
    $missionDivergent = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/freelance/missions" -Cookie $clientCookie -Csrf $clientCsrf.Raw -Key $missionKey -Body ($missionBody.Replace($missionTitle, 'Mission divergente'))

    $serviceBody = @{ title = 'Service HTTP QA'; description = 'Développement et livraison d une interface professionnelle.'; cover_path = ''; tier = 'basic'; package_title = 'Essentiel'; package_description = 'Livraison vérifiée'; price_minor = 15000; currency = 'USD'; delivery_days = 5; revisions = 2; deliverables = @('Code', 'Documentation') } | ConvertTo-Json -Compress
    $service = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/freelance/services" -Cookie $freelancerCookie -Csrf $freelancerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $serviceBody
    Assert-Status $service @(201) 'service create'
    $serviceId = [string]$service.Payload.data.public_id

    $proposalBody = @{ amount_minor = 30000; delivery_days = 6; cover_letter = 'Je peux réaliser cette mission avec tests et documentation.' } | ConvertTo-Json -Compress
    $proposal = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/freelance/missions/$missionId/proposals" -Cookie $freelancerCookie -Csrf $freelancerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $proposalBody
    Assert-Status $proposal @(201) 'proposal submit'
    $proposalId = [string]$proposal.Payload.data.public_id
    $clientWorkspace = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/freelance" -Cookie $clientCookie

    $contract = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/freelance/proposals/$proposalId/accept" -Cookie $clientCookie -Csrf $clientCsrf.Raw -Key ([guid]::NewGuid().ToString())
    Assert-Status $contract @(201) 'proposal accept'
    $contractId = [string]$contract.Payload.data.public_id
    $contractAccept = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/freelance/contracts/$contractId/accept" -Cookie $freelancerCookie -Csrf $freelancerCsrf.Raw -Key ([guid]::NewGuid().ToString())
    Assert-Status $contractAccept @(201) 'contract accept'

    $milestoneBody = @{ title = 'Livraison finale'; description = 'Version testée'; amount_minor = 30000; due_date = '' } | ConvertTo-Json -Compress
    $milestone = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/freelance/contracts/$contractId/milestones" -Cookie $clientCookie -Csrf $clientCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $milestoneBody
    Assert-Status $milestone @(201) 'milestone create'
    $milestoneId = [string]$milestone.Payload.data.public_id
    $delivery = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/freelance/contracts/$contractId/milestones/$milestoneId/submit" -Cookie $freelancerCookie -Csrf $freelancerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{ delivery_note = 'Livraison disponible pour validation.'; delivery_url = 'https://example.test/delivery' } | ConvertTo-Json -Compress)
    Assert-Status $delivery @(201) 'milestone submit'
    $review = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/freelance/contracts/$contractId/milestones/$milestoneId/review" -Cookie $clientCookie -Csrf $clientCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{ action = 'approve'; note = 'Validé' } | ConvertTo-Json -Compress)
    Assert-Status $review @(201) 'milestone review'

    $finalClient = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/freelance" -Cookie $clientCookie
    $finalFreelancer = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/freelance" -Cookie $freelancerCookie
    $panel = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/freelance?qa=1" -Headers @{ Cookie = $freelancerCookie }
    $databaseCounts = Invoke-Database "SELECT (SELECT count(*) FROM professional.freelance_missions WHERE client_id='$clientId'::uuid)::text||'|'||(SELECT count(*) FROM professional.freelance_services WHERE freelancer_id='$freelancerId'::uuid)::text||'|'||(SELECT count(*) FROM professional.freelance_proposals WHERE freelancer_id='$freelancerId'::uuid)::text||'|'||(SELECT count(*) FROM professional.freelance_contracts WHERE client_id='$clientId'::uuid)::text||'|'||(SELECT count(*) FROM professional.freelance_milestones WHERE id='$milestoneId'::uuid)::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE payload->>'actor_public_id' IN ('$clientId','$freelancerId'))::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id IN ('$clientId'::uuid,'$freelancerId'::uuid))::text;" -Scalar

    [ordered]@{
        anonymous_status = $anonymous.Status
        initial_workspace_status = $initial.Status
        missing_csrf_status = $missingCsrf.Status
        mission_status = $mission.Status
        mission_replay_status = $missionReplay.Status
        mission_replay_reused = [bool]$missionReplay.Payload.data.reused
        divergent_replay_status = $missionDivergent.Status
        service_status = $service.Status
        proposal_status = $proposal.Status
        client_received_proposal = @($clientWorkspace.Payload.data.received_proposals | Where-Object public_id -eq $proposalId).Count -eq 1
        contract_status = $contract.Status
        contract_accept_state = [string]$contractAccept.Payload.data.status
        milestone_submit_state = [string]$delivery.Payload.data.status
        milestone_review_state = [string]$review.Payload.data.status
        client_contract_active = @($finalClient.Payload.data.contracts | Where-Object { $_.public_id -eq $contractId -and $_.status -eq 'active' }).Count -eq 1
        freelancer_service_visible = @($finalFreelancer.Payload.data.my_services | Where-Object public_id -eq $serviceId).Count -eq 1
        panel_page_status = [int]$panel.StatusCode
        panel_renders_workspace = $panel.Content -like '*Espace freelance*'
        database_counts = $databaseCounts
    } | ConvertTo-Json
}
finally {
    Invoke-Database @"
DELETE FROM professional.conversations WHERE created_by='$clientId'::uuid AND title='$missionTitle';
DELETE FROM professional.freelance_contracts WHERE client_id='$clientId'::uuid OR freelancer_id='$freelancerId'::uuid;
DELETE FROM professional.freelance_missions WHERE client_id='$clientId'::uuid;
DELETE FROM professional.freelance_services WHERE freelancer_id='$freelancerId'::uuid;
DELETE FROM platform.outbox_events WHERE payload->>'actor_public_id' IN ('$clientId','$freelancerId');
DELETE FROM platform.audit_events WHERE actor_public_id IN ('$clientId'::uuid,'$freelancerId'::uuid);
DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$clientId'::uuid,'$freelancerId'::uuid);
DELETE FROM identity.accounts WHERE id IN ('$clientId'::uuid,'$freelancerId'::uuid);
"@ | Out-Null
}
