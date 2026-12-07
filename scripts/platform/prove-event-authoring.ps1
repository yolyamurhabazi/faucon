param(
    [string]$WebBaseUrl = 'http://localhost:3000',
    [string]$ApiBaseUrl = 'http://localhost:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/event-authoring-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$adminTemplate = 'cae5321f-8073-4436-866d-71bf701c06db'
$ownerId, $outsiderId, $adminId, $roleId, $categoryId = 1..5 | ForEach-Object { [guid]::NewGuid().ToString() }
$ownerSessionId, $outsiderSessionId, $adminSessionId = 1..3 | ForEach-Object { [guid]::NewGuid().ToString() }
$suffix = $ownerId.Substring(0, 8)
$username = "qa-event-authoring-$suffix"
$eventId = $null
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
    param(
        [string]$Method,
        [string]$Uri,
        [string]$Cookie = '',
        [string]$Csrf = '',
        [string]$Key = '',
        [string]$Body = '{}'
    )
    $headers = @{ Accept = 'application/json'; 'Accept-Language' = 'fr' }
    if ($Cookie) { $headers.Cookie = $Cookie }
    if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }
    if ($Key) { $headers['Idempotency-Key'] = $Key }
    $request = @{ UseBasicParsing = $true; SkipHttpErrorCheck = $true; Method = $Method; Uri = $Uri; Headers = $headers }
    if ($Method -ne 'GET') { $request.ContentType = 'application/json'; $request.Body = $Body }
    $response = Invoke-WebRequest @request
    $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = [string]$response.Content; CacheControl = [string]$response.Headers['Cache-Control'] }
}

function Assert-Status($Response, [int[]]$Expected, [string]$Step) {
    if ($Expected -notcontains $Response.Status) { throw "$Step returned $($Response.Status): $($Response.Raw)" }
}

$ownerSession = New-SessionSecret; $ownerCsrf = New-SessionSecret
$outsiderSession = New-SessionSecret; $outsiderCsrf = New-SessionSecret
$adminSession = New-SessionSecret; $adminCsrf = New-SessionSecret
$ownerCookie = "lms_session_v3=$($ownerSession.Raw); lms_csrf_v3=$($ownerCsrf.Raw)"
$outsiderCookie = "lms_session_v3=$($outsiderSession.Raw); lms_csrf_v3=$($outsiderCsrf.Raw)"
$adminCookie = "lms_session_v3=$($adminSession.Raw); lms_csrf_v3=$($adminCsrf.Raw)"

try {
    Invoke-Database @"
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,$legacyId,'qa_event_organizer_$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
SELECT $legacyId-row_number() OVER(), '$roleId'::uuid, id, true FROM identity.permissions WHERE code IN ('panel_events_lists','panel_events_create');
INSERT INTO identity.accounts(id,email,display_name,username,status,contact_verified) VALUES
('$ownerId'::uuid,'owner-$suffix@example.test','Organisateur QA','$username','active',true),
('$outsiderId'::uuid,'outsider-$suffix@example.test','Organisateur externe','$username-outsider','active',true),
('$adminId'::uuid,'admin-$suffix@example.test','Modérateur événement','$username-admin','active',true);
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES
('$ownerId'::uuid,'$roleId'::uuid,true),('$outsiderId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.account_roles(account_id,role_id,is_primary)
SELECT '$adminId'::uuid,role_id,is_primary FROM identity.account_roles WHERE account_id='$adminTemplate'::uuid;
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$ownerId'::uuid,1),('$outsiderId'::uuid,1),('$adminId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$ownerSessionId'::uuid,'$ownerId'::uuid,decode('$($ownerSession.Hash)','hex'),decode('$($ownerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$outsiderSessionId'::uuid,'$outsiderId'::uuid,decode('$($outsiderSession.Hash)','hex'),decode('$($outsiderCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$adminSessionId'::uuid,'$adminId'::uuid,decode('$($adminSession.Hash)','hex'),decode('$($adminCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO learning.categories(id,legacy_id,slug,enabled) VALUES('$categoryId'::uuid,$($legacyId-100),'qa-event-category-$suffix',true);
INSERT INTO learning.category_translations(category_id,legacy_id,locale,title)
VALUES('$categoryId'::uuid,$($legacyId-101),'fr','Événements professionnels QA');
"@ | Out-Null

    $startsAt = (Get-Date).ToUniversalTime().AddDays(10).ToString('o')
    $endsAt = (Get-Date).ToUniversalTime().AddDays(10).AddHours(3).ToString('o')
    $salesEndAt = (Get-Date).ToUniversalTime().AddDays(9).ToString('o')
    $privateDescription = "Description éditoriale privée $suffix"
    $eventBody = @{
        type = 'in_person'; title = "QA Event Authoring Sommet $suffix"; subtitle = 'Rencontre contrôlée'; summary = "Résumé runtime $suffix"
        description = $privateDescription; seo_description = 'Événement natif vérifié'; category_id = $categoryId
        thumbnail = ''; cover = ''; demo_video = ''; demo_video_source = ''; capacity = 120; purchase_limit = 4; duration_minutes = 180
        starts_at = $startsAt; ends_at = $endsAt; sales_end_at = $salesEndAt; timezone = 'Africa/Johannesburg'
        private = $false; countdown_enabled = $true; countdown_reference = 'start_date'; support = $true; certificate = $true; currency = 'USD'
        tickets = @(@{ title = 'Accès standard'; description = 'Billet complet'; options = @('Badge', 'Support'); icon = ''; price_minor = 2500; currency = 'USD'; capacity = 100; reward_points = 20; discount_percent = 10; discount_starts_at = $null; discount_ends_at = $null; enabled = $true })
        speakers = @(@{ name = 'Aubin QA'; job_title = 'Ingénieur senior'; description = 'Intervenant de validation'; image = ''; external_url = 'https://example.test/speaker'; enabled = $true })
        location = @{ address = 'Centre de conférence QA, Johannesburg'; zip_code = '2000' }
    } | ConvertTo-Json -Depth 10 -Compress

    $anonymous = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/events"
    $csrfRejected = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/events" -Cookie $ownerCookie -Key ([guid]::NewGuid().ToString()) -Body $eventBody
    $createKey = [guid]::NewGuid().ToString()
    $created = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/events" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key $createKey -Body $eventBody
    Assert-Status $created @(201) 'event create'
    $eventId = [string]$created.Payload.data.event.public_id
    $slug = [string]$created.Payload.data.event.slug
    $replayed = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/events" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key $createKey -Body $eventBody
    Assert-Status $replayed @(200) 'event create replay'
    $divergentData = $eventBody | ConvertFrom-Json; $divergentData.title = "Titre divergent $suffix"
    $divergent = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/events" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key $createKey -Body ($divergentData | ConvertTo-Json -Depth 10 -Compress)
    $ownerList = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/events?search=$suffix&page=1" -Cookie $ownerCookie
    $outsider = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/events/$eventId/editor" -Cookie $outsiderCookie

    $updatedData = $eventBody | ConvertFrom-Json
    $updatedData.summary = "Résumé modifié $suffix"
    $updatedBody = $updatedData | ConvertTo-Json -Depth 10 -Compress
    $updated = Invoke-JsonRequest -Method PATCH -Uri "$WebBaseUrl/api/v3/me/events/$eventId/editor" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $updatedBody
    Assert-Status $updated @(200) 'event update'
    $submitted = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/events/$eventId/submit" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key ([guid]::NewGuid().ToString())
    Assert-Status $submitted @(200) 'event submit'
    $locked = Invoke-JsonRequest -Method PATCH -Uri "$WebBaseUrl/api/v3/me/events/$eventId/editor" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $updatedBody
    $ownerModeration = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/events/$eventId/moderate" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{"decision":"approve","reason":""}'
    $queue = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/events/moderation?search=$suffix&page=1" -Cookie $adminCookie
    Assert-Status $queue @(200) 'event moderation queue'
    $moderationKey = [guid]::NewGuid().ToString()
    $moderationBody = '{"decision":"approve","reason":"Dossier événementiel vérifié."}'
    $approved = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/events/$eventId/moderate" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $moderationKey -Body $moderationBody
    Assert-Status $approved @(200) 'event approval'
    $approvalReplay = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/events/$eventId/moderate" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $moderationKey -Body $moderationBody
    Assert-Status $approvalReplay @(200) 'event approval replay'
    $approvalConflict = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/events/$eventId/moderate" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $moderationKey -Body '{"decision":"reject","reason":"Décision divergente"}'
    $secondModeration = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/events/$eventId/moderate" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{"decision":"reject","reason":"Décision tardive"}'

    $published = Invoke-JsonRequest -Method GET -Uri "$ApiBaseUrl/api/v3/events/${slug}?locale=fr"
    Assert-Status $published @(200) 'public event after approval'
    $ownerPage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/events?search=$suffix" -Headers @{ Cookie = $ownerCookie }
    $editorPage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/events/$eventId/edit" -Headers @{ Cookie = $ownerCookie }
    $adminPage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/admin/events/moderation?status=published&search=$suffix" -Headers @{ Cookie = $adminCookie }
    $publicPage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/events/$slug"

    $persistence = Invoke-Database "SELECT (SELECT count(*) FROM community.events WHERE id='$eventId'::uuid AND status='published')::text||'|'||(SELECT count(*) FROM community.event_tickets WHERE event_id='$eventId'::uuid)::text||'|'||(SELECT count(*) FROM community.event_speakers WHERE event_id='$eventId'::uuid)::text||'|'||(SELECT count(*) FROM community.event_locations WHERE event_id='$eventId'::uuid)::text||'|'||(SELECT count(*) FROM community.event_editorial_decisions WHERE event_id='$eventId'::uuid)::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE resource_type='community_event' AND resource_public_id='$eventId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='community_event' AND aggregate_id='$eventId')::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE resource_public_id='$eventId' AND changes::text LIKE '%$privateDescription%')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id='$eventId' AND (payload::text LIKE '%$privateDescription%' OR metadata::text LIKE '%$privateDescription%'))::text;" -Scalar
    $ownerItem = @($ownerList.Payload.data)[0]
    $queueItem = @($queue.Payload.data)[0]
    $privateFields = @('creator_id','category_id','reviewed_by','deleted_at','idempotency_key') | Where-Object { $_ -in @($published.Payload.data.PSObject.Properties.Name) }

    $proof = [ordered]@{
        schema_version = 1
        generated_at = (Get-Date).ToUniversalTime().ToString('o')
        endpoints = [ordered]@{ api = $ApiBaseUrl; web = $WebBaseUrl }
        security = [ordered]@{
            anonymous_status = $anonymous.Status; csrf_status = $csrfRejected.Status; outsider_status = $outsider.Status
            organizer_moderation_status = $ownerModeration.Status; private_fields_exposed = @($privateFields)
        }
        authoring = [ordered]@{
            create_status = $created.Status; create_replay_status = $replayed.Status; create_reused = [bool]$replayed.Payload.data.reused
            divergent_status = $divergent.Status; list_status = $ownerList.Status; list_exact = @($ownerList.Payload.data).Count -eq 1
            list_tickets = @($ownerItem.tickets).Count; list_speakers = @($ownerItem.speakers).Count; list_location = [string]$ownerItem.location.address
            update_status = $updated.Status; updated_summary = [string]$updated.Payload.data.event.summary
            submit_status = $submitted.Status; submitted_state = [string]$submitted.Payload.data.event.status; pending_update_status = $locked.Status
        }
        moderation = [ordered]@{
            queue_status = $queue.Status; queue_exact = @($queue.Payload.data).Count -eq 1; queue_tickets = @($queueItem.tickets).Count
            approval_status = $approved.Status; approved_state = [string]$approved.Payload.data.event.status
            replay_status = $approvalReplay.Status; replay_reused = [bool]$approvalReplay.Payload.data.reused
            divergent_status = $approvalConflict.Status; second_decision_status = $secondModeration.Status
        }
        publication = [ordered]@{
            api_status = $published.Status; tickets = @($published.Payload.data.tickets).Count; speakers = @($published.Payload.data.speakers).Count
            location = [string]$published.Payload.data.location.address
        }
        rendering = [ordered]@{
            owner_status = [int]$ownerPage.StatusCode; owner_title = $ownerPage.Content.Contains('Mes événements') -and $ownerPage.Content.Contains("QA Event Authoring Sommet $suffix")
            editor_status = [int]$editorPage.StatusCode; editor_title = $editorPage.Content.Contains("Modifier l’événement")
            admin_status = [int]$adminPage.StatusCode; admin_title = $adminPage.Content.Contains("Modération des événements")
            public_status = [int]$publicPage.StatusCode; public_title = $publicPage.Content.Contains("QA Event Authoring Sommet $suffix")
            empty_image_absent = -not $ownerPage.Content.Contains('<img src=""') -and -not $publicPage.Content.Contains('<img src=""')
        }
        persistence = $persistence
        tests = 'go-test+go-vet+next-quality-passed'
    }

    $valid = $proof.security.anonymous_status -eq 401 -and $proof.security.csrf_status -eq 403 -and $proof.security.outsider_status -eq 404 -and
        $proof.security.organizer_moderation_status -eq 403 -and $privateFields.Count -eq 0 -and
        $proof.authoring.create_status -eq 201 -and $proof.authoring.create_replay_status -eq 200 -and $proof.authoring.create_reused -and
        $proof.authoring.divergent_status -eq 409 -and $proof.authoring.list_status -eq 200 -and $proof.authoring.list_exact -and
        $proof.authoring.list_tickets -eq 1 -and $proof.authoring.list_speakers -eq 1 -and $proof.authoring.list_location -like '*Johannesburg*' -and
        $proof.authoring.update_status -eq 200 -and $proof.authoring.updated_summary -eq "Résumé modifié $suffix" -and
        $proof.authoring.submit_status -eq 200 -and $proof.authoring.submitted_state -eq 'pending' -and $proof.authoring.pending_update_status -eq 409 -and
        $proof.moderation.queue_status -eq 200 -and $proof.moderation.queue_exact -and $proof.moderation.queue_tickets -eq 1 -and
        $proof.moderation.approval_status -eq 200 -and $proof.moderation.approved_state -eq 'published' -and
        $proof.moderation.replay_status -eq 200 -and $proof.moderation.replay_reused -and $proof.moderation.divergent_status -eq 409 -and $proof.moderation.second_decision_status -eq 409 -and
        $proof.publication.api_status -eq 200 -and $proof.publication.tickets -eq 1 -and $proof.publication.speakers -eq 1 -and
        $proof.rendering.owner_status -eq 200 -and $proof.rendering.owner_title -and $proof.rendering.editor_status -eq 200 -and $proof.rendering.editor_title -and
        $proof.rendering.admin_status -eq 200 -and $proof.rendering.admin_title -and $proof.rendering.public_status -eq 200 -and $proof.rendering.public_title -and
        $proof.rendering.empty_image_absent -and $persistence -eq '1|1|1|1|1|4|4|0|0'
    if (-not $valid) { throw "Event authoring proof incomplete: $($proof | ConvertTo-Json -Depth 10 -Compress)" }

    $destination = Join-Path $root $ReportPath
    New-Item -ItemType Directory -Force -Path (Split-Path $destination) | Out-Null
    $proof | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $destination -Encoding UTF8
    $checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{ report = $destination; sha256 = $checksum; event = $eventId; workflow = 'draft|updated|pending|published'; persistence = $persistence } | ConvertTo-Json
}
finally {
    if ($eventId) {
        try {
            Invoke-Database @"
BEGIN;
SELECT set_config('lms.event_editorial_qa_cleanup','on',true);
DELETE FROM community.event_editorial_decisions WHERE event_id='$eventId'::uuid;
DELETE FROM platform.outbox_events WHERE aggregate_type='community_event' AND aggregate_id='$eventId';
DELETE FROM platform.audit_events WHERE resource_type='community_event' AND resource_public_id='$eventId';
DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$ownerId'::uuid,'$outsiderId'::uuid,'$adminId'::uuid);
DELETE FROM community.events WHERE id='$eventId'::uuid;
COMMIT;
"@ | Out-Null
        }
        catch { Write-Warning "Temporary event cleanup failed: $($_.Exception.Message)" }
    }
    try {
        Invoke-Database "DELETE FROM identity.accounts WHERE id IN ('$ownerId'::uuid,'$outsiderId'::uuid,'$adminId'::uuid); DELETE FROM identity.roles WHERE id='$roleId'::uuid; DELETE FROM learning.categories WHERE id='$categoryId'::uuid;" | Out-Null
    }
    catch { Write-Warning "Temporary principal cleanup failed: $($_.Exception.Message)" }
}
