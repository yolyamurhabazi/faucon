param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/category-administration-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath
$adminId, $roleId, $sessionId = 1..3 | ForEach-Object { [guid]::NewGuid().ToString() }
$keys = 1..14 | ForEach-Object { [guid]::NewGuid().ToString() }
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$suffix = $adminId.Substring(0, 8)
$rootCategoryId, $childCategoryId = '', ''
$importedId = 'dfda0efc-d18d-36c5-fe03-5c2b6fe70970'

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
function New-CategoryBody {
    param([string]$Title,[string]$Slug,[string]$Parent='',[long]$Version=0,[bool]$Enabled=$true)
    $body=[ordered]@{parent_id=$Parent;slug=$Slug;enabled=$Enabled;display_order=0;locale='fr';title=$Title;subtitle="Sous-titre confidentiel $suffix";icon='category-2';secondary_icon='book-1';cover_image="categories/$suffix/cover.webp";overlay_image='';seo_title="SEO $suffix";seo_content="Description SEO $suffix"}
    if($Version-gt 0){$body.version=$Version}; $body|ConvertTo-Json -Compress
}

$session, $csrf = (New-SessionSecret), (New-SessionSecret)
$cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"
$importedBefore = Invoke-Database "SELECT c.id::text||'|'||c.legacy_id::text||'|'||c.slug||'|'||c.enabled::text||'|'||c.display_order::text||'|'||t.locale||'|'||t.title||'|'||(SELECT count(*) FROM learning.courses co WHERE co.category_id=c.id)::text||'|'||c.administration_version::text FROM learning.categories c JOIN learning.category_translations t ON t.category_id=c.id WHERE c.id='$importedId'::uuid AND t.locale='en';" -Scalar
try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES('$adminId'::uuid,'category-admin-$suffix@example.test','Administrateur Catégories QA','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$adminId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,$legacyId,'qa_categories_$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed) SELECT $legacyId-row_number() OVER(), '$roleId'::uuid,id,true FROM identity.permissions WHERE code IN ('admin_categories_list','admin_categories_create','admin_categories_edit','admin_categories_delete');
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$adminId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES('$sessionId'::uuid,'$adminId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
"@ | Out-Null

    $anonymous=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/categories"
    $initial=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/categories?page=1" -Cookie $cookie
    $page=Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/categories" -Headers @{Cookie=$cookie}
    $rootBody=New-CategoryBody "Catégorie racine QA $suffix" "qa-root-$suffix"
    $created=Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/categories" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] -Body $rootBody
    $rootCategoryId=[string]$created.Payload.data.category.public_id; $rootVersion=[long]$created.Payload.data.category.version
    $createReplay=Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/categories" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] -Body $rootBody
    $conflict=Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/categories" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] -Body (New-CategoryBody 'Autre catégorie QA' "other-$suffix")
    $duplicate=Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/categories" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[1] -Body (New-CategoryBody 'Doublon QA' "qa-root-$suffix")
    $childBody=New-CategoryBody "Sous-catégorie QA $suffix" "qa-child-$suffix" $rootCategoryId
    $child=Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/categories" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[2] -Body $childBody
    $childCategoryId=[string]$child.Payload.data.category.public_id; $childVersion=[long]$child.Payload.data.category.version
    $grandchild=Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/categories" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[3] -Body (New-CategoryBody 'Niveau interdit QA' "qa-level-three-$suffix" $childCategoryId)
    $filtered=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/categories?search=$suffix&enabled=true&page=1" -Cookie $cookie
    $detail=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/categories/$childCategoryId" -Cookie $cookie
    $parentOptions=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/categories/parent-options" -Cookie $cookie
    $updatedBody=New-CategoryBody "Sous-catégorie actualisée QA $suffix" "qa-child-updated-$suffix" $rootCategoryId $childVersion
    $updated=Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/categories/$childCategoryId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[4] -Body $updatedBody
    $updatedVersion=[long]$updated.Payload.data.category.version
    $updateReplay=Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/categories/$childCategoryId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[4] -Body $updatedBody
    $stale=Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/categories/$childCategoryId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[5] -Body (New-CategoryBody 'Version périmée QA' "qa-stale-$suffix" $rootCategoryId $childVersion)
    $rootInUse=Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/categories/$rootCategoryId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[6] -Body (@{version=$rootVersion}|ConvertTo-Json -Compress)
    $importedInUse=Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/categories/$importedId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[7] -Body (@{version=1}|ConvertTo-Json -Compress)
    $deleted=Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/admin/categories/$childCategoryId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[8] -Body (@{version=$updatedVersion}|ConvertTo-Json -Compress)
    $deleteReplay=Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/categories/$childCategoryId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[8] -Body (@{version=$updatedVersion}|ConvertTo-Json -Compress)
    $missing=Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/categories/$childCategoryId" -Cookie $cookie
    $rootDeleted=Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/categories/$rootCategoryId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[9] -Body (@{version=$rootVersion}|ConvertTo-Json -Compress)
    $journal=Invoke-Database "SELECT (SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type='learning_category')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='learning_category' AND aggregate_id IN ('$rootCategoryId','$childCategoryId'))::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='learning_category' AND aggregate_id IN ('$rootCategoryId','$childCategoryId') AND (payload::text ILIKE '%title%' OR payload::text ILIKE '%slug%' OR payload::text ILIKE '%icon%' OR payload::text ILIKE '%image%' OR payload::text ILIKE '%seo%'))::text;" -Scalar
    $journalParts=$journal-split'\|'
    $importedAfter=Invoke-Database "SELECT c.id::text||'|'||c.legacy_id::text||'|'||c.slug||'|'||c.enabled::text||'|'||c.display_order::text||'|'||t.locale||'|'||t.title||'|'||(SELECT count(*) FROM learning.courses co WHERE co.category_id=c.id)::text||'|'||c.administration_version::text FROM learning.categories c JOIN learning.category_translations t ON t.category_id=c.id WHERE c.id='$importedId'::uuid AND t.locale='en';" -Scalar
    $legacyList=(& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/categories"|Out-String).Trim()-split'\|',2
    $legacyCreate=(& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/categories/create"|Out-String).Trim()-split'\|',2
    $legacyEdit=(& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/categories/1/edit"|Out-String).Trim()-split'\|',2
    $legacyDelete=(& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/categories/1/delete"|Out-String).Trim()-split'\|',2
    $migrationVersion=[int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)
    $assertions=[ordered]@{
        migration_104_applied=$migrationVersion-ge 104
        anonymous_administration_rejected=$anonymous.Status-eq 401
        native_catalog_is_paginated=$initial.Status-eq 200-and $null-ne$initial.Payload.meta.pagination
        next_admin_page_preserves_current_design=[int]$page.StatusCode-eq 200-and $page.Content.Contains('Catégories et sous-catégories')-and $page.Content.Contains('ARCHITECTURE PÉDAGOGIQUE')
        creation_and_exact_replay_work=$created.Status-eq 201-and $rootVersion-eq 1-and [long]$created.Payload.data.category.legacy_id-lt 0-and $createReplay.Status-eq 201-and [bool]$createReplay.Payload.data.reused-and [string]$createReplay.Payload.data.category.public_id-eq$rootCategoryId
        conflicting_replay_is_rejected=$conflict.Status-eq 409-and [string]$conflict.Payload.error.code-eq'idempotency_conflict'
        duplicate_slug_is_rejected=$duplicate.Status-eq 409-and [string]$duplicate.Payload.error.code-eq'duplicate_slug'
        two_level_hierarchy_is_created=$child.Status-eq 201-and [string]$child.Payload.data.category.parent_id-eq$rootCategoryId
        third_level_hierarchy_is_rejected=$grandchild.Status-eq 422-and [string]$grandchild.Payload.error.code-eq'invalid_parent'
        filters_detail_and_parent_options_are_native=$filtered.Status-eq 200-and @($filtered.Payload.data).Count-eq 2-and [string]$detail.Payload.data.parent_id-eq$rootCategoryId-and @($parentOptions.Payload.data|Where-Object public_id -eq $rootCategoryId).Count-eq 1-and @($parentOptions.Payload.data|Where-Object public_id -eq $childCategoryId).Count-eq 0
        update_is_versioned_and_replay_safe=$updated.Status-eq 200-and $updatedVersion-eq 2-and $updateReplay.Status-eq 200-and [bool]$updateReplay.Payload.data.reused
        stale_version_is_rejected=$stale.Status-eq 409-and [string]$stale.Payload.error.code-eq'version_conflict'
        categories_with_children_or_courses_are_protected=$rootInUse.Status-eq 409-and [string]$rootInUse.Payload.error.code-eq'category_in_use'-and $importedInUse.Status-eq 409-and [string]$importedInUse.Payload.error.code-eq'category_in_use'
        deletion_and_replay_are_exact=$deleted.Status-eq 200-and [string]$deleted.Payload.data.category_id-eq$childCategoryId-and $deleteReplay.Status-eq 200-and [bool]$deleteReplay.Payload.data.reused-and $missing.Status-eq 404-and $rootDeleted.Status-eq 200
        imported_category_and_course_relations_are_unchanged=$importedBefore-eq$importedAfter-and $importedAfter.EndsWith('|2|1')
        audit_and_safe_outbox_are_complete=[int]$journalParts[0]-eq 5-and [int]$journalParts[1]-eq 5-and [int]$journalParts[2]-eq 0
        legacy_routes_redirect_without_get_mutations=[int]$legacyList[0]-eq 308-and [string]$legacyList[1]-eq"$WebBaseUrl/panel/admin/categories"-and [int]$legacyCreate[0]-eq 308-and [string]$legacyCreate[1]-eq"$WebBaseUrl/panel/admin/categories?mode=create"-and [int]$legacyEdit[0]-eq 308-and [string]$legacyEdit[1]-eq"$WebBaseUrl/panel/admin/categories?category=1"-and [int]$legacyDelete[0]-eq 308-and [string]$legacyDelete[1]-eq"$WebBaseUrl/panel/admin/categories?category=1"
        api_and_web_are_both_live=(Invoke-WebRequest -UseBasicParsing "$ApiBaseUrl/health/live").StatusCode-eq 200-and (Invoke-WebRequest -UseBasicParsing "$WebBaseUrl/api/health").StatusCode-eq 200
    }
    $passed=-not($assertions.Values-contains$false)
    $report=[ordered]@{schema_version=1;generated_at=(Get-Date).ToUniversalTime().ToString('o');passed=$passed;evidence=@{migration_version=$migrationVersion;root_public_id=$rootCategoryId;child_public_id=$childCategoryId;imported_snapshot=$importedAfter;created_version=$childVersion;updated_version=$updatedVersion;audits=[int]$journalParts[0];outbox_events=[int]$journalParts[1]};assertions=$assertions}
    New-Item -ItemType Directory -Force -Path(Split-Path $reportFile -Parent)|Out-Null; $report|ConvertTo-Json -Depth 10|Set-Content $reportFile -Encoding utf8
    $hash=(Get-FileHash $reportFile -Algorithm SHA256).Hash.ToLowerInvariant(); [ordered]@{report=$reportFile;sha256=$hash;passed=$passed;assertions=$assertions}|ConvertTo-Json -Depth 10
    if(-not$passed){exit 1}
}
finally {
    if($childCategoryId){Invoke-Database "DELETE FROM learning.categories WHERE id='$childCategoryId'::uuid;"|Out-Null}
    if($rootCategoryId){Invoke-Database "DELETE FROM learning.categories WHERE id='$rootCategoryId'::uuid;"|Out-Null}
    Invoke-Database "DELETE FROM platform.outbox_events WHERE aggregate_type='learning_category' AND aggregate_id IN ('$rootCategoryId','$childCategoryId'); DELETE FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type='learning_category'; DELETE FROM platform.idempotency_keys WHERE owner_public_id='$adminId'::uuid; DELETE FROM identity.accounts WHERE id='$adminId'::uuid; DELETE FROM identity.roles WHERE id='$roleId'::uuid;" | Out-Null
}
