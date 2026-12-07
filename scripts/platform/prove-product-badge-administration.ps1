param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/product-badge-administration-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath
$adminId, $roleId, $sessionId, $courseId = 1..4 | ForEach-Object { [guid]::NewGuid().ToString() }
$keys = 1..9 | ForEach-Object { [guid]::NewGuid().ToString() }
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$suffix = $adminId.Substring(0, 8)
$badgeId, $contentId = '', ''

function New-SessionSecret {
    $bytes = [byte[]]::new(32); $random = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $random.GetBytes($bytes) } finally { $random.Dispose() }
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+','-').Replace('/','_')
    $digest = [Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($raw))
    [pscustomobject]@{ Raw=$raw; Hash=([BitConverter]::ToString($digest)-replace'-','').ToLowerInvariant() }
}
function Invoke-Database([string]$Sql,[switch]$Scalar) {
    $arguments = @('-d','Ubuntu','--','env','PGPASSWORD=lms_local_only_change_me','psql','-h','127.0.0.1','-p','54320','-U','lms','-d','lms_v3','-v','ON_ERROR_STOP=1','-q')
    if ($Scalar) { $arguments += @('-A','-t') }; $arguments += @('-c',$Sql)
    $output = & wsl.exe @arguments; if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }; $output
}
function Invoke-JsonRequest {
    param([string]$Method,[string]$Uri,[string]$Cookie='',[string]$Csrf='',[string]$Key='',[string]$Body='')
    $headers = @{ Accept='application/json' }; if ($Cookie) { $headers.Cookie=$Cookie }; if ($Csrf) { $headers['X-CSRF-Token']=$Csrf }; if ($Key) { $headers['Idempotency-Key']=$Key }
    $request = @{ UseBasicParsing=$true; Method=$Method; Uri=$Uri; Headers=$headers }; if ($Body) { $request.ContentType='application/json'; $request.Body=$Body }
    try { $response=Invoke-WebRequest @request; $status=[int]$response.StatusCode; $raw=[string]$response.Content }
    catch { if (-not $_.Exception.Response) { throw }; $status=[int]$_.Exception.Response.StatusCode; $raw=if ($_.ErrorDetails.Message) { [string]$_.ErrorDetails.Message } else { '' } }
    $payload=if ($raw) { $raw | ConvertFrom-Json } else { $null }; [pscustomobject]@{ Status=$status; Payload=$payload; Raw=$raw }
}
function New-BadgeBody([string]$Title,[long]$Version=0,[string]$Background='#1F6BFF') {
    $body=[ordered]@{ title=$Title; icon='ticket'; color='#FFFFFF'; background=$Background; enabled=$true; locale='fr'; starts_at=$null; ends_at=$null }
    if ($Version -gt 0) { $body.version=$Version }; $body | ConvertTo-Json -Compress
}

$session, $csrf = (New-SessionSecret), (New-SessionSecret)
$cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"
try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES('$adminId'::uuid,'product-badge-admin-$suffix@example.test','Administrateur Badges Produits QA','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$adminId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,$legacyId,'qa_product_badges_$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed) SELECT $legacyId-row_number() OVER(), '$roleId'::uuid,id,true FROM identity.permissions WHERE code IN ('admin_product_badges_lists','admin_product_badges_create','admin_product_badges_edit','admin_product_badges_delete');
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$adminId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES('$sessionId'::uuid,'$adminId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO learning.courses(id,legacy_id,creator_id,teacher_id,slug,type,status,currency,created_at,updated_at) VALUES('$courseId'::uuid,$($legacyId-10),'$adminId'::uuid,'$adminId'::uuid,'qa-product-badge-$suffix','course','active','USD',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO learning.course_translations(course_id,legacy_id,locale,title) VALUES('$courseId'::uuid,$($legacyId-11),'fr','Cours badge $suffix');
"@ | Out-Null

    $anonymous=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/product-badges"
    $initial=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/product-badges?page=1" -Cookie $cookie
    $page=Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/product-badges" -Headers @{Cookie=$cookie}
    $created=Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/product-badges" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] -Body (New-BadgeBody "Sélection $suffix")
    $badgeId=[string]$created.Payload.data.badge.public_id; $version=[long]$created.Payload.data.badge.version
    $createReplay=Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/product-badges" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] -Body (New-BadgeBody "Sélection $suffix")
    $conflict=Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/product-badges" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] -Body (New-BadgeBody 'Autre sélection')
    $filtered=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/product-badges?search=$suffix&enabled=true&page=1" -Cookie $cookie
    $options=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/product-badges/content-options?type=course&search=$suffix" -Cookie $cookie
    $associationBody=@{type='course';target_public_id=$courseId}|ConvertTo-Json -Compress
    $attached=Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/product-badges/$badgeId/contents" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[1] -Body $associationBody
    $contentId=[string]$attached.Payload.data.content.public_id
    $attachReplay=Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/product-badges/$badgeId/contents" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[1] -Body $associationBody
    $duplicate=Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/product-badges/$badgeId/contents" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[2] -Body $associationBody
    $detail=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/product-badges/$badgeId" -Cookie $cookie
    $updated=Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/product-badges/$badgeId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[3] -Body (New-BadgeBody "Sélection prioritaire $suffix" $version '#111827')
    $updatedVersion=[long]$updated.Payload.data.badge.version
    $updateReplay=Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/product-badges/$badgeId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[3] -Body (New-BadgeBody "Sélection prioritaire $suffix" $version '#111827')
    $stale=Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/product-badges/$badgeId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[4] -Body (New-BadgeBody 'Version périmée' $version)
    $removed=Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/admin/product-badges/$badgeId/contents/$contentId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[5]
    $removeReplay=Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/product-badges/$badgeId/contents/$contentId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[5]
    $deleted=Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/admin/product-badges/$badgeId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[6] -Body (@{version=$updatedVersion}|ConvertTo-Json -Compress)
    $deleteReplay=Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/product-badges/$badgeId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[6] -Body (@{version=$updatedVersion}|ConvertTo-Json -Compress)
    $missing=Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/product-badges/$badgeId" -Cookie $cookie
    $journal=Invoke-Database "SELECT (SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type='product_badge')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='product_badge' AND aggregate_id='$badgeId')::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type='product_badge_content')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='product_badge_content' AND payload->>'product_badge_public_id'='$badgeId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE ((aggregate_type='product_badge' AND aggregate_id='$badgeId') OR (aggregate_type='product_badge_content' AND payload->>'product_badge_public_id'='$badgeId')) AND (payload::text ILIKE '%title%' OR payload::text ILIKE '%icon%' OR payload::text ILIKE '%color%'))::text;" -Scalar
    $journalParts=$journal-split'\|'
    $legacyResult=(& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/product-badges"|Out-String).Trim(); $legacyParts=$legacyResult-split'\|',2
    $legacyEdit=(& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/product-badges/$badgeId/edit"|Out-String).Trim(); $legacyEditParts=$legacyEdit-split'\|',2
    $migrationVersion=[int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)
    $assertions=[ordered]@{
        migration_102_applied=$migrationVersion-ge 102
        anonymous_administration_rejected=$anonymous.Status-eq 401
        empty_catalog_and_types_are_available=$initial.Status-eq 200-and @($initial.Payload.meta.content_types).Count-eq 6
        next_admin_page_preserves_current_design=[int]$page.StatusCode-eq 200-and $page.Content.Contains('Badges produits')-and $page.Content.Contains('MISE EN AVANT DU CATALOGUE')
        badge_is_created_and_active=$created.Status-eq 201-and $version-eq 1-and [bool]$created.Payload.data.badge.active
        exact_create_replay_is_idempotent=$createReplay.Status-eq 201-and [bool]$createReplay.Payload.data.reused-and [string]$createReplay.Payload.data.badge.public_id-eq$badgeId
        conflicting_replay_is_rejected=$conflict.Status-eq 409-and [string]$conflict.Payload.error.code-eq'idempotency_conflict'
        filters_are_shareable=$filtered.Status-eq 200-and @($filtered.Payload.data).Count-eq 1-and [string]$filtered.Payload.data[0].public_id-eq$badgeId
        native_content_options_are_searchable=$options.Status-eq 200-and @($options.Payload.data).Count-eq 1-and [string]$options.Payload.data[0].public_id-eq$courseId
        content_is_attached_without_reload=$attached.Status-eq 201-and [string]$attached.Payload.data.content.target_public_id-eq$courseId
        exact_attach_replay_and_duplicate_rules_work=$attachReplay.Status-eq 201-and [bool]$attachReplay.Payload.data.reused-and $duplicate.Status-eq 409-and [string]$duplicate.Payload.error.code-eq'duplicate_content'
        detail_resolves_content_in_one_catalog=$detail.Status-eq 200-and @($detail.Payload.data.contents).Count-eq 1-and [string]$detail.Payload.data.contents[0].title-eq"Cours badge $suffix"
        update_is_versioned_and_replay_safe=$updated.Status-eq 200-and $updatedVersion-eq 2-and $updateReplay.Status-eq 200-and [bool]$updateReplay.Payload.data.reused
        stale_version_is_rejected=$stale.Status-eq 409-and [string]$stale.Payload.error.code-eq'version_conflict'
        content_removal_and_replay_are_exact=$removed.Status-eq 200-and [string]$removed.Payload.data.content_id-eq$contentId-and $removeReplay.Status-eq 200-and [bool]$removeReplay.Payload.data.reused
        deletion_and_replay_are_exact=$deleted.Status-eq 200-and [string]$deleted.Payload.data.badge_id-eq$badgeId-and $deleteReplay.Status-eq 200-and [bool]$deleteReplay.Payload.data.reused-and $missing.Status-eq 404
        audit_and_safe_outbox_are_complete=[int]$journalParts[0]-eq 3-and [int]$journalParts[1]-eq 3-and [int]$journalParts[2]-eq 2-and [int]$journalParts[3]-eq 2-and [int]$journalParts[4]-eq 0
        legacy_routes_redirect_safely=[int]$legacyParts[0]-eq 308-and [string]$legacyParts[1]-eq"$WebBaseUrl/panel/admin/product-badges"-and [int]$legacyEditParts[0]-eq 308-and [string]$legacyEditParts[1]-eq"$WebBaseUrl/panel/admin/product-badges?badge=$badgeId"
        api_and_web_are_both_live=(Invoke-WebRequest -UseBasicParsing "$ApiBaseUrl/health/live").StatusCode-eq 200-and (Invoke-WebRequest -UseBasicParsing "$WebBaseUrl/api/health").StatusCode-eq 200
    }
    $passed=-not($assertions.Values-contains$false)
    $report=[ordered]@{schema_version=1;generated_at=(Get-Date).ToUniversalTime().ToString('o');passed=$passed;evidence=@{migration_version=$migrationVersion;badge_public_id=$badgeId;content_public_id=$contentId;created_version=$version;updated_version=$updatedVersion;badge_audits=[int]$journalParts[0];badge_outbox_events=[int]$journalParts[1];content_audits=[int]$journalParts[2];content_outbox_events=[int]$journalParts[3]};assertions=$assertions}
    New-Item -ItemType Directory -Force -Path(Split-Path $reportFile -Parent)|Out-Null; $report|ConvertTo-Json -Depth 10|Set-Content $reportFile -Encoding utf8
    $hash=(Get-FileHash $reportFile -Algorithm SHA256).Hash.ToLowerInvariant(); [ordered]@{report=$reportFile;sha256=$hash;passed=$passed;assertions=$assertions}|ConvertTo-Json -Depth 10
    if(-not$passed){exit 1}
}
finally {
    if ($badgeId) { Invoke-Database "DELETE FROM commerce.product_badge_contents WHERE badge_id='$badgeId'::uuid; DELETE FROM platform.outbox_events WHERE (aggregate_type='product_badge' AND aggregate_id='$badgeId') OR (aggregate_type='product_badge_content' AND payload->>'product_badge_public_id'='$badgeId'); DELETE FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type IN ('product_badge','product_badge_content'); DELETE FROM commerce.product_badges WHERE id='$badgeId'::uuid;" | Out-Null }
    Invoke-Database "DELETE FROM platform.idempotency_keys WHERE owner_public_id='$adminId'::uuid; DELETE FROM learning.courses WHERE id='$courseId'::uuid; DELETE FROM identity.accounts WHERE id='$adminId'::uuid; DELETE FROM identity.roles WHERE id='$roleId'::uuid;" | Out-Null
}
