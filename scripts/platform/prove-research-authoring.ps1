param(
    [string]$WebBaseUrl = 'http://localhost:3000',
    [string]$ApiBaseUrl = 'http://localhost:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/research-authoring-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$adminTemplate = 'cae5321f-8073-4436-866d-71bf701c06db'
$ownerId, $outsiderId, $adminId, $roleId, $subjectId = 1..5 | ForEach-Object { [guid]::NewGuid().ToString() }
$ownerSessionId, $outsiderSessionId, $adminSessionId = 1..3 | ForEach-Object { [guid]::NewGuid().ToString() }
$suffix = $ownerId.Substring(0, 8)
$username = "qa-research-authoring-$suffix"
$recordId = $null
$slug = $null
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
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = [string]$response.Content }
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
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,$legacyId,'qa_research_author_$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
SELECT $legacyId-row_number() OVER(), '$roleId'::uuid, id, true FROM identity.permissions
WHERE code IN ('panel_research','panel_research_create','panel_research_manage');
INSERT INTO identity.accounts(id,email,display_name,username,status,contact_verified) VALUES
('$ownerId'::uuid,'owner-$suffix@example.test','Chercheuse QA','$username','active',true),
('$outsiderId'::uuid,'outsider-$suffix@example.test','Chercheur externe','$username-outsider','active',true),
('$adminId'::uuid,'admin-$suffix@example.test','Modératrice recherche','$username-admin','active',true);
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES
('$ownerId'::uuid,'$roleId'::uuid,true),('$outsiderId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.account_roles(account_id,role_id,is_primary)
SELECT '$adminId'::uuid,role_id,is_primary FROM identity.account_roles WHERE account_id='$adminTemplate'::uuid;
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$ownerId'::uuid,1),('$outsiderId'::uuid,1),('$adminId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$ownerSessionId'::uuid,'$ownerId'::uuid,decode('$($ownerSession.Hash)','hex'),decode('$($ownerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$outsiderSessionId'::uuid,'$outsiderId'::uuid,decode('$($outsiderSession.Hash)','hex'),decode('$($outsiderCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$adminSessionId'::uuid,'$adminId'::uuid,decode('$($adminSession.Hash)','hex'),decode('$($adminCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO research.subjects(id,legacy_id,slug,synonyms,active,created_at,updated_at)
VALUES('$subjectId'::uuid,$($legacyId-100),'qa-impact-$suffix','["innovation","impact"]'::jsonb,true,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO research.subject_translations(legacy_id,subject_id,locale,title,description)
VALUES($($legacyId-101),'$subjectId'::uuid,'fr','Innovation et impact QA','Domaine isolé pour la preuve runtime');
"@ | Out-Null

    $privateDescription = "Protocole documentaire privé $suffix"
    $title = "QA Research Authoring Impact $suffix"
    $input = [ordered]@{
        type = 'journal_article'; language = 'fr'; locale = 'fr'; title = $title
        abstract = "Résumé scientifique initial $suffix"; description = $privateDescription
        methodology = 'Méthode reproductible et contrôlée.'; results = 'Résultats observables.'
        limitations = 'Échantillon de validation technique.'; context = 'Validation de la migration V3.'
        publication_claim = 'external_publication'; access_level = 'public'; rights_confirmed = $true
        license_code = 'CC-BY-4.0'; license_url = 'https://creativecommons.org/licenses/by/4.0/'
        publication_date = '2026-10-01'; embargo_until = $null; journal_title = 'Revue QA'; volume = '12'; issue = '3'; page_range = '10-24'
        publisher = 'LMS QA'; edition = ''; institution = 'Université QA'; degree = ''; conference_name = ''; country = 'CD'
        external_url = 'https://example.test/research'; subject_ids = @($subjectId); keywords = @('innovation', 'apprentissage')
        contributors = @([ordered]@{
            display_name = 'Aubin Chercheur'; given_name = 'Aubin'; family_name = 'Chercheur'; role = 'author'
            orcid = '0000-0002-1825-0097'; is_corresponding = $true
            affiliations = @([ordered]@{ name = 'Université QA'; department = 'Laboratoire Impact'; country = 'CD'; ror_id = '03yrm5c26' })
        })
        identifiers = @([ordered]@{ scheme = 'doi'; value = "10.5555/qa.$suffix" })
    }
    $body = $input | ConvertTo-Json -Depth 12 -Compress

    $anonymous = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/research"
    $csrfRejected = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/research" -Cookie $ownerCookie -Key ([guid]::NewGuid().ToString()) -Body $body
    $createKey = [guid]::NewGuid().ToString()
    $created = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/research" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key $createKey -Body $body
    Assert-Status $created @(201) 'research create'
    $recordId = [string]$created.Payload.data.record.public_id
    $slug = [string]$created.Payload.data.record.slug
    $replayed = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/research" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key $createKey -Body $body
    Assert-Status $replayed @(200) 'research create replay'
    $divergentInput = $body | ConvertFrom-Json; $divergentInput.title = "Titre divergent $suffix"
    $divergent = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/research" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key $createKey -Body ($divergentInput | ConvertTo-Json -Depth 12 -Compress)
    $ownerList = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/research?search=$suffix&page=1" -Cookie $ownerCookie
    $outsider = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/research/$recordId/editor" -Cookie $outsiderCookie

    $input.abstract = "Résumé scientifique modifié $suffix"
    $updatedBody = $input | ConvertTo-Json -Depth 12 -Compress
    $updated = Invoke-JsonRequest -Method PATCH -Uri "$WebBaseUrl/api/v3/me/research/$recordId/editor" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $updatedBody
    Assert-Status $updated @(200) 'research update'
    $submitted = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/research/$recordId/submit" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key ([guid]::NewGuid().ToString())
    Assert-Status $submitted @(200) 'research submit'
    $locked = Invoke-JsonRequest -Method PATCH -Uri "$WebBaseUrl/api/v3/me/research/$recordId/editor" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body $updatedBody
    $ownerModeration = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/research/$recordId/moderate" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{"decision":"approve","reason":""}'
    $queue = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/admin/research/moderation?search=$suffix&page=1" -Cookie $adminCookie
    Assert-Status $queue @(200) 'research moderation queue'

    $moderationKey = [guid]::NewGuid().ToString()
    $moderationBody = '{"decision":"approve","reason":"Métadonnées et droits vérifiés."}'
    $approved = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/research/$recordId/moderate" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $moderationKey -Body $moderationBody
    Assert-Status $approved @(200) 'research approval'
    $approvalReplay = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/research/$recordId/moderate" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $moderationKey -Body $moderationBody
    Assert-Status $approvalReplay @(200) 'research approval replay'
    $approvalConflict = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/research/$recordId/moderate" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key $moderationKey -Body '{"decision":"reject","reason":"Décision divergente"}'
    $secondModeration = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/admin/research/$recordId/moderate" -Cookie $adminCookie -Csrf $adminCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body '{"decision":"reject","reason":"Décision tardive"}'

    $published = Invoke-JsonRequest -Method GET -Uri "$ApiBaseUrl/api/v3/research/${recordId}?locale=fr"
    Assert-Status $published @(200) 'public research after approval'
    $ownerPage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/research?search=$suffix" -Headers @{ Cookie = $ownerCookie }
    $editorPage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/research/$recordId/edit" -Headers @{ Cookie = $ownerCookie }
    $adminPage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/admin/research/moderation?status=published&search=$suffix" -Headers @{ Cookie = $adminCookie }
    $publicPage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/research/$recordId/$slug"

    $persistence = Invoke-Database "SELECT (SELECT count(*) FROM research.records WHERE id='$recordId'::uuid AND status='published')::text||'|'||(SELECT count(*) FROM research.record_subjects WHERE record_id='$recordId'::uuid)::text||'|'||(SELECT count(*) FROM research.keywords WHERE record_id='$recordId'::uuid)::text||'|'||(SELECT count(*) FROM research.contributors WHERE record_id='$recordId'::uuid)::text||'|'||(SELECT count(*) FROM research.affiliations WHERE contributor_id IN (SELECT id FROM research.contributors WHERE record_id='$recordId'::uuid))::text||'|'||(SELECT count(*) FROM research.identifiers WHERE record_id='$recordId'::uuid)::text||'|'||(SELECT count(*) FROM research.versions WHERE record_id='$recordId'::uuid)::text||'|'||(SELECT count(*) FROM research.editorial_decisions WHERE record_id='$recordId'::uuid)::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE resource_type='research_record' AND resource_public_id='$recordId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='research_record' AND aggregate_id='$recordId')::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE resource_public_id='$recordId' AND changes::text LIKE '%$privateDescription%')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_id='$recordId' AND (payload::text LIKE '%$privateDescription%' OR metadata::text LIKE '%$privateDescription%'))::text;" -Scalar
    $ownerItem = @($ownerList.Payload.data)[0]
    $queueItem = @($queue.Payload.data)[0]
    $privateFields = @('owner_id','reviewed_by','deleted_at','idempotency_key') | Where-Object { $_ -in @($published.Payload.data.PSObject.Properties.Name) }

    $proof = [ordered]@{
        schema_version = 1; generated_at = (Get-Date).ToUniversalTime().ToString('o')
        endpoints = [ordered]@{ api = $ApiBaseUrl; web = $WebBaseUrl }
        security = [ordered]@{
            anonymous_status = $anonymous.Status; csrf_status = $csrfRejected.Status; outsider_status = $outsider.Status
            author_moderation_status = $ownerModeration.Status; private_fields_exposed = @($privateFields)
        }
        authoring = [ordered]@{
            create_status = $created.Status; create_replay_status = $replayed.Status; create_reused = [bool]$replayed.Payload.data.reused
            divergent_status = $divergent.Status; list_status = $ownerList.Status; list_exact = @($ownerList.Payload.data).Count -eq 1
            list_subjects = @($ownerItem.subjects).Count; list_keywords = @($ownerItem.keywords).Count
            list_contributors = @($ownerItem.contributors).Count; given_name = [string]$ownerItem.contributors[0].given_name
            list_identifiers = @($ownerItem.identifiers).Count; update_status = $updated.Status
            updated_abstract = [string]$updated.Payload.data.record.abstract; submit_status = $submitted.Status
            submitted_state = [string]$submitted.Payload.data.record.status; submitted_update_status = $locked.Status
        }
        moderation = [ordered]@{
            queue_status = $queue.Status; queue_exact = @($queue.Payload.data).Count -eq 1; queue_subjects = @($queueItem.subjects).Count
            approval_status = $approved.Status; approved_state = [string]$approved.Payload.data.record.status
            replay_status = $approvalReplay.Status; replay_reused = [bool]$approvalReplay.Payload.data.reused
            divergent_status = $approvalConflict.Status; second_decision_status = $secondModeration.Status
        }
        publication = [ordered]@{
            api_status = $published.Status; title = [string]$published.Payload.data.title
            subjects = @($published.Payload.data.subjects).Count; contributors = @($published.Payload.data.contributors).Count
            identifiers = @($published.Payload.data.identifiers).Count
        }
        rendering = [ordered]@{
            owner_status = [int]$ownerPage.StatusCode; owner_title = $ownerPage.Content.Contains('Mes recherches') -and $ownerPage.Content.Contains($title)
            editor_status = [int]$editorPage.StatusCode; editor_title = $editorPage.Content.Contains('Modifier la publication')
            admin_status = [int]$adminPage.StatusCode; admin_title = $adminPage.Content.Contains('Modération des recherches')
            public_status = [int]$publicPage.StatusCode; public_title = $publicPage.Content.Contains($title)
            empty_image_absent = -not $ownerPage.Content.Contains('<img src=""') -and -not $publicPage.Content.Contains('<img src=""')
        }
        persistence = $persistence; tests = 'go-test+go-vet+next-quality-passed'
    }

    $valid = $proof.security.anonymous_status -eq 401 -and $proof.security.csrf_status -eq 403 -and $proof.security.outsider_status -eq 404 -and
        $proof.security.author_moderation_status -eq 403 -and $privateFields.Count -eq 0 -and
        $proof.authoring.create_status -eq 201 -and $proof.authoring.create_replay_status -eq 200 -and $proof.authoring.create_reused -and
        $proof.authoring.divergent_status -eq 409 -and $proof.authoring.list_status -eq 200 -and $proof.authoring.list_exact -and
        $proof.authoring.list_subjects -eq 1 -and $proof.authoring.list_keywords -eq 2 -and $proof.authoring.list_contributors -eq 1 -and
        $proof.authoring.given_name -eq 'Aubin' -and $proof.authoring.list_identifiers -eq 1 -and $proof.authoring.update_status -eq 200 -and
        $proof.authoring.updated_abstract -eq "Résumé scientifique modifié $suffix" -and $proof.authoring.submit_status -eq 200 -and
        $proof.authoring.submitted_state -eq 'submitted' -and $proof.authoring.submitted_update_status -eq 409 -and
        $proof.moderation.queue_status -eq 200 -and $proof.moderation.queue_exact -and $proof.moderation.queue_subjects -eq 1 -and
        $proof.moderation.approval_status -eq 200 -and $proof.moderation.approved_state -eq 'published' -and
        $proof.moderation.replay_status -eq 200 -and $proof.moderation.replay_reused -and $proof.moderation.divergent_status -eq 409 -and
        $proof.moderation.second_decision_status -eq 409 -and $proof.publication.api_status -eq 200 -and $proof.publication.title -eq $title -and
        $proof.publication.subjects -eq 1 -and $proof.publication.contributors -eq 1 -and $proof.publication.identifiers -eq 1 -and
        $proof.rendering.owner_status -eq 200 -and $proof.rendering.owner_title -and $proof.rendering.editor_status -eq 200 -and
        $proof.rendering.editor_title -and $proof.rendering.admin_status -eq 200 -and $proof.rendering.admin_title -and
        $proof.rendering.public_status -eq 200 -and $proof.rendering.public_title -and $proof.rendering.empty_image_absent -and
        $persistence -eq '1|1|2|1|1|1|1|2|4|4|0|0'
    if (-not $valid) { throw "Research authoring proof incomplete: $($proof | ConvertTo-Json -Depth 12 -Compress)" }

    $destination = Join-Path $root $ReportPath
    New-Item -ItemType Directory -Force -Path (Split-Path $destination) | Out-Null
    $proof | ConvertTo-Json -Depth 12 | Set-Content -LiteralPath $destination -Encoding UTF8
    $checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{ report = $destination; sha256 = $checksum; record = $recordId; workflow = 'draft|updated|submitted|published'; persistence = $persistence } | ConvertTo-Json
}
finally {
    if ($recordId) {
        try {
            Invoke-Database @"
BEGIN;
SELECT set_config('lms.research_editorial_qa_cleanup','on',true);
DELETE FROM research.editorial_decisions WHERE record_id='$recordId'::uuid;
DELETE FROM platform.outbox_events WHERE aggregate_type='research_record' AND aggregate_id='$recordId';
DELETE FROM platform.audit_events WHERE resource_type='research_record' AND resource_public_id='$recordId';
DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$ownerId'::uuid,'$outsiderId'::uuid,'$adminId'::uuid);
DELETE FROM research.records WHERE id='$recordId'::uuid;
COMMIT;
"@ | Out-Null
        }
        catch { Write-Warning "Temporary research cleanup failed: $($_.Exception.Message)" }
    }
    try {
        Invoke-Database "DELETE FROM identity.accounts WHERE id IN ('$ownerId'::uuid,'$outsiderId'::uuid,'$adminId'::uuid); DELETE FROM identity.roles WHERE id='$roleId'::uuid; DELETE FROM research.subjects WHERE id='$subjectId'::uuid;" | Out-Null
    }
    catch { Write-Warning "Temporary principal cleanup failed: $($_.Exception.Message)" }
}
