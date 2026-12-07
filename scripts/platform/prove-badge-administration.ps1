param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/badge-administration-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath
$adminId, $recipientId, $authorizationRoleId, $sessionId = ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString()), ([guid]::NewGuid().ToString())
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds(); $suffix = $adminId.Substring(0, 8)
$createKey, $updateKey, $staleKey, $usedKey, $deleteKey, $awardKey, $duplicateAwardKey, $revokeKey = 1..8 | ForEach-Object { [guid]::NewGuid().ToString() }
$createdBadgeId, $awardId = '', ''

function New-SessionSecret {
    $bytes=[byte[]]::new(32);$random=[Security.Cryptography.RandomNumberGenerator]::Create();try{$random.GetBytes($bytes)}finally{$random.Dispose()}
    $raw=[Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+','-').Replace('/','_');$digest=[Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($raw))
    [pscustomobject]@{Raw=$raw;Hash=([BitConverter]::ToString($digest)-replace'-','').ToLowerInvariant()}
}
function Invoke-Database([string]$Sql,[switch]$Scalar){$arguments=@('-d','Ubuntu','--','env','PGPASSWORD=lms_local_only_change_me','psql','-h','127.0.0.1','-p','54320','-U','lms','-d','lms_v3','-v','ON_ERROR_STOP=1','-q');if($Scalar){$arguments+=@('-A','-t')};$arguments+=@('-c',$Sql);$output=& wsl.exe @arguments;if($LASTEXITCODE-ne 0){throw'PostgreSQL command failed.'};if($Scalar){return($output|Out-String).Trim()};$output}
function Invoke-JsonRequest{param([string]$Method,[string]$Uri,[string]$Cookie='',[string]$Csrf='',[string]$Key='',[string]$Body='');$headers=@{Accept='application/json'};if($Cookie){$headers.Cookie=$Cookie};if($Csrf){$headers['X-CSRF-Token']=$Csrf};if($Key){$headers['Idempotency-Key']=$Key};$request=@{UseBasicParsing=$true;Method=$Method;Uri=$Uri;Headers=$headers};if($Body){$request.ContentType='application/json';$request.Body=$Body};try{$response=Invoke-WebRequest @request;$status=[int]$response.StatusCode;$raw=[string]$response.Content}catch{if(-not $_.Exception.Response){throw};$status=[int]$_.Exception.Response.StatusCode;$raw=if($_.ErrorDetails.Message){[string]$_.ErrorDetails.Message}else{''}};$payload=if($raw){$raw|ConvertFrom-Json}else{$null};[pscustomobject]@{Status=$status;Payload=$payload;Raw=$raw}}
function New-BadgeBody([string]$Title,[long]$From,[long]$To,[long]$Version=0){$body=[ordered]@{title=$Title;description="Description contrôlée $suffix";image='/store/default/badge.svg';locale='fr';condition_from=$From;condition_to=$To;reward_score=25};if($Version-gt 0){$body.version=$Version}else{$body=[ordered]@{type='course_count';title=$Title;description="Description contrôlée $suffix";image='/store/default/badge.svg';locale='fr';condition_from=$From;condition_to=$To;reward_score=25}};$body|ConvertTo-Json -Compress}

$session,$csrf=$(New-SessionSecret),$(New-SessionSecret);$cookie="lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"
try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES('$adminId'::uuid,'badge-admin-$suffix@example.test','Administrateur Badges QA','active',true);
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES('$recipientId'::uuid,'badge-recipient-$suffix@example.test','Destinataire Badge QA','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$adminId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$authorizationRoleId'::uuid,$legacyId,'qa_badges_authority_$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed) SELECT $legacyId-row_number() OVER(), '$authorizationRoleId'::uuid,id,true FROM identity.permissions WHERE code IN ('admin_users_badges','admin_users_badges_edit','admin_users_badges_delete','admin_users_edit');
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$adminId'::uuid,'$authorizationRoleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES('$sessionId'::uuid,'$adminId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
"@ | Out-Null
    $anonymous=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/badges"
    $initial=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/badges?page=1" -Cookie $cookie
    $page=Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/badges" -Headers @{Cookie=$cookie}
    $createBody=New-BadgeBody "Badge natif $suffix" 5 9
    $created=Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/badges" -Cookie $cookie -Csrf $csrf.Raw -Key $createKey -Body $createBody
    $createdBadgeId=[string]$created.Payload.data.badge.public_id;$createdVersion=[long]$created.Payload.data.badge.version
    $createReplay=Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/badges" -Cookie $cookie -Csrf $csrf.Raw -Key $createKey -Body $createBody
    $conflict=Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/badges" -Cookie $cookie -Csrf $csrf.Raw -Key $createKey -Body (New-BadgeBody 'Autre badge' 5 9)
    $filtered=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/badges?search=$suffix&type=course_count&page=1" -Cookie $cookie
    $updateBody=New-BadgeBody "Badge modifié $suffix" 10 20 $createdVersion
    $updated=Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/badges/$createdBadgeId" -Cookie $cookie -Csrf $csrf.Raw -Key $updateKey -Body $updateBody;$updatedVersion=[long]$updated.Payload.data.badge.version
    $updateReplay=Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/badges/$createdBadgeId" -Cookie $cookie -Csrf $csrf.Raw -Key $updateKey -Body $updateBody
    $stale=Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/badges/$createdBadgeId" -Cookie $cookie -Csrf $csrf.Raw -Key $staleKey -Body (New-BadgeBody 'Version périmée' 11 21 $createdVersion)
    $beforeAward=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/accounts/$recipientId/badges" -Cookie $cookie
    $awardBody=@{badge_id=$createdBadgeId}|ConvertTo-Json -Compress
    $awarded=Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/accounts/$recipientId/badges" -Cookie $cookie -Csrf $csrf.Raw -Key $awardKey -Body $awardBody
    $awardId=[string]$awarded.Payload.data.award.public_id
    $awardReplay=Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/account-badges/$recipientId" -Cookie $cookie -Csrf $csrf.Raw -Key $awardKey -Body $awardBody
    $duplicateAward=Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/account-badges/$recipientId" -Cookie $cookie -Csrf $csrf.Raw -Key $duplicateAwardKey -Body $awardBody
    $afterAward=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/accounts/$recipientId/badges" -Cookie $cookie
    $inUse=Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/badges/$createdBadgeId" -Cookie $cookie -Csrf $csrf.Raw -Key $usedKey -Body (@{version=$updatedVersion}|ConvertTo-Json -Compress)
    $revoked=Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/admin/accounts/$recipientId/badges/$awardId" -Cookie $cookie -Csrf $csrf.Raw -Key $revokeKey
    $revokeReplay=Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/account-badges/$recipientId/$awardId" -Cookie $cookie -Csrf $csrf.Raw -Key $revokeKey
    $afterRevoke=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/accounts/$recipientId/badges" -Cookie $cookie
    $deleted=Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/admin/badges/$createdBadgeId" -Cookie $cookie -Csrf $csrf.Raw -Key $deleteKey -Body (@{version=$updatedVersion}|ConvertTo-Json -Compress)
    $deleteReplay=Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/badges/$createdBadgeId" -Cookie $cookie -Csrf $csrf.Raw -Key $deleteKey -Body (@{version=$updatedVersion}|ConvertTo-Json -Compress)
    $missing=Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/badges/$createdBadgeId" -Cookie $cookie
    $journal=Invoke-Database "SELECT (SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type='badge_definition' AND resource_public_id='$createdBadgeId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='badge_definition' AND aggregate_id='$createdBadgeId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='badge_definition' AND aggregate_id='$createdBadgeId' AND (payload::text ILIKE '%title%' OR payload::text ILIKE '%description%' OR payload::text ILIKE '%image%'))::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type='account_badge' AND resource_public_id='$awardId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='account_badge' AND aggregate_id='$awardId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='account_badge' AND aggregate_id='$awardId' AND (payload::text ILIKE '%title%' OR payload::text ILIKE '%description%' OR payload::text ILIKE '%image%'))::text||'|'||(SELECT count(*) FROM platform.notifications WHERE recipient_id='$recipientId'::uuid AND template_code='account.badge_awarded')::text;" -Scalar;$journalParts=$journal-split'\|'
    $legacyResult=(& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/users/badges"|Out-String).Trim();$legacyParts=$legacyResult-split'\|',2
    $migrationVersion=[int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)
    $assertions=[ordered]@{
        migration_101_applied=$migrationVersion-ge 101
        anonymous_administration_rejected=$anonymous.Status-eq 401
        empty_catalog_and_types_are_available=$initial.Status-eq 200-and @($initial.Payload.meta.types).Count-eq 10
        next_admin_page_preserves_current_design=[int]$page.StatusCode-eq 200-and $page.Content.Contains('Badges et seuils')-and $page.Content.Contains('RECONNAISSANCE DES PROGR')
        badge_is_created_with_explicit_threshold=$created.Status-eq 201-and $createdVersion-eq 1-and [long]$created.Payload.data.badge.condition_from-eq 5-and [string]$created.Payload.data.badge.type-eq'course_count'
        exact_create_replay_is_idempotent=$createReplay.Status-eq 201-and [bool]$createReplay.Payload.data.reused-and [string]$createReplay.Payload.data.badge.public_id-eq$createdBadgeId
        conflicting_replay_is_rejected=$conflict.Status-eq 409-and [string]$conflict.Payload.error.code-eq'idempotency_conflict'
        filters_are_shareable=$filtered.Status-eq 200-and @($filtered.Payload.data).Count-eq 1-and [string]$filtered.Payload.data[0].public_id-eq$createdBadgeId
        update_is_versioned=$updated.Status-eq 200-and $updatedVersion-eq 2-and [long]$updated.Payload.data.badge.condition_from-eq 10
        exact_update_replay_is_idempotent=$updateReplay.Status-eq 200-and [bool]$updateReplay.Payload.data.reused-and [long]$updateReplay.Payload.data.badge.version-eq 2
        stale_version_is_rejected=$stale.Status-eq 409-and [string]$stale.Payload.error.code-eq'version_conflict'
        account_badge_options_are_scoped=$beforeAward.Status-eq 200-and @($beforeAward.Payload.data.awards).Count-eq 0-and @($beforeAward.Payload.data.available).Count-eq 1
        badge_is_awarded_without_reload=$awarded.Status-eq 201-and [string]$awarded.Payload.data.award.account_id-eq$recipientId-and [string]$awarded.Payload.data.award.badge.public_id-eq$createdBadgeId
        exact_award_replay_is_idempotent=$awardReplay.Status-eq 201-and [bool]$awardReplay.Payload.data.reused-and [string]$awardReplay.Payload.data.award.public_id-eq$awardId
        duplicate_award_is_rejected=$duplicateAward.Status-eq 409-and [string]$duplicateAward.Payload.error.code-eq'already_awarded'
        assigned_and_available_lists_refresh=$afterAward.Status-eq 200-and @($afterAward.Payload.data.awards).Count-eq 1-and @($afterAward.Payload.data.available).Count-eq 0
        awarded_badge_cannot_be_deleted=$inUse.Status-eq 409-and [string]$inUse.Payload.error.code-eq'badge_in_use'
        badge_revocation_and_replay_are_exact=$revoked.Status-eq 200-and [string]$revoked.Payload.data.award_id-eq$awardId-and $revokeReplay.Status-eq 200-and [bool]$revokeReplay.Payload.data.reused-and $afterRevoke.Status-eq 200-and @($afterRevoke.Payload.data.awards).Count-eq 0
        deletion_and_replay_are_exact=$deleted.Status-eq 200-and [string]$deleted.Payload.data.badge_id-eq$createdBadgeId-and $deleteReplay.Status-eq 200-and [bool]$deleteReplay.Payload.data.reused-and $missing.Status-eq 404
        audit_and_safe_outbox_are_recorded=[int]$journalParts[0]-eq 3-and [int]$journalParts[1]-eq 3-and [int]$journalParts[2]-eq 0
        account_badge_governance_is_complete=[int]$journalParts[3]-eq 2-and [int]$journalParts[4]-eq 2-and [int]$journalParts[5]-eq 0-and [int]$journalParts[6]-eq 1
        legacy_badges_redirect_to_next=[int]$legacyParts[0]-eq 308-and [string]$legacyParts[1]-eq"$WebBaseUrl/panel/admin/badges"
        api_and_web_are_both_live=(Invoke-WebRequest -UseBasicParsing "$ApiBaseUrl/health/live").StatusCode-eq 200-and (Invoke-WebRequest -UseBasicParsing "$WebBaseUrl/api/health").StatusCode-eq 200
    }
    $passed=-not($assertions.Values-contains$false);$report=[ordered]@{schema_version=1;generated_at=(Get-Date).ToUniversalTime().ToString('o');passed=$passed;evidence=@{migration_version=$migrationVersion;badge_public_id=$createdBadgeId;award_public_id=$awardId;created_version=$createdVersion;updated_version=$updatedVersion;audit_events=[int]$journalParts[0];outbox_events=[int]$journalParts[1];award_audit_events=[int]$journalParts[3];award_outbox_events=[int]$journalParts[4];award_notifications=[int]$journalParts[6]};assertions=$assertions}
    New-Item -ItemType Directory -Force -Path(Split-Path $reportFile -Parent)|Out-Null;$report|ConvertTo-Json -Depth 10|Set-Content $reportFile -Encoding utf8;$hash=(Get-FileHash $reportFile -Algorithm SHA256).Hash.ToLowerInvariant();[ordered]@{report=$reportFile;sha256=$hash;passed=$passed;assertions=$assertions}|ConvertTo-Json -Depth 10;if(-not$passed){exit 1}
}
finally {
    if($createdBadgeId){Invoke-Database "DELETE FROM identity.account_badges WHERE badge_id='$createdBadgeId'::uuid; DELETE FROM platform.notifications WHERE recipient_id='$recipientId'::uuid AND template_code='account.badge_awarded'; DELETE FROM platform.outbox_events WHERE (aggregate_type='badge_definition' AND aggregate_id='$createdBadgeId') OR (aggregate_type='account_badge' AND payload->>'badge_public_id'='$createdBadgeId'); DELETE FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type IN ('badge_definition','account_badge'); DELETE FROM identity.badge_definitions WHERE id='$createdBadgeId'::uuid;"|Out-Null}
    Invoke-Database "DELETE FROM platform.idempotency_keys WHERE owner_public_id='$adminId'::uuid; DELETE FROM identity.accounts WHERE id IN ('$adminId'::uuid,'$recipientId'::uuid); DELETE FROM identity.roles WHERE id='$authorizationRoleId'::uuid;"|Out-Null
}
