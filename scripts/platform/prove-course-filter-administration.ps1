param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/course-filter-administration-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath
$adminId, $roleId, $sessionId, $categoryId = 1..4 | ForEach-Object { [guid]::NewGuid().ToString() }
$keys = 1..16 | ForEach-Object { [guid]::NewGuid().ToString() }
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$suffix = $adminId.Substring(0, 8)
$filterId = ''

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
function New-FilterBody {
    param([string]$Category,[string]$Title,[array]$Options,[long]$Version=0)
    $body=[ordered]@{category_id=$Category;locale='fr';title=$Title;options=$Options}
    if($Version-gt 0){$body.version=$Version}; $body|ConvertTo-Json -Depth 5 -Compress
}

$session, $csrf = (New-SessionSecret), (New-SessionSecret)
$cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"
try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES('$adminId'::uuid,'filter-admin-$suffix@example.test','Administrateur Filtres QA','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$adminId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,$legacyId,'qa_filters_$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed) SELECT $legacyId-row_number() OVER(), '$roleId'::uuid,id,true FROM identity.permissions WHERE code IN ('admin_filters_list','admin_filters_create','admin_filters_edit','admin_filters_delete','admin_categories_delete');
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$adminId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES('$sessionId'::uuid,'$adminId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO learning.categories(id,slug,enabled,display_order,created_by) VALUES('$categoryId'::uuid,'qa-filter-category-$suffix',true,0,'$adminId'::uuid);
INSERT INTO learning.category_translations(category_id,locale,title) VALUES('$categoryId'::uuid,'fr','Catégorie filtres QA $suffix');
"@ | Out-Null

    $anonymous=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/course-filters"
    $initial=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/course-filters?page=1" -Cookie $cookie
    $page=Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/course-filters" -Headers @{Cookie=$cookie}
    $createBody=New-FilterBody $categoryId "Niveau QA $suffix" @(@{title='Débutant'},@{title='Avancé'})
    $created=Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/course-filters" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] -Body $createBody
    $filterId=[string]$created.Payload.data.filter.public_id; $createdVersion=[long]$created.Payload.data.filter.version
    $firstOption=[string]$created.Payload.data.filter.options[0].public_id; $secondOption=[string]$created.Payload.data.filter.options[1].public_id
    $createReplay=Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/course-filters" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] -Body $createBody
    $conflict=Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/course-filters" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] -Body (New-FilterBody $categoryId 'Autre filtre QA' @(@{title='Oui'}))
    $invalidCategory=Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/course-filters" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[1] -Body (New-FilterBody ([guid]::NewGuid().ToString()) 'Catégorie absente QA' @())
    $filtered=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/course-filters?search=$suffix&category=$categoryId&page=1" -Cookie $cookie
    $detail=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/course-filters/$filterId" -Cookie $cookie
    $categoryOptions=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/course-filters/category-options" -Cookie $cookie
    $updatedBody=New-FilterBody $categoryId "Niveau actualisé QA $suffix" @(@{public_id=$secondOption;title='Expert'},@{public_id=$firstOption;title='Initiation'},@{title='Intermédiaire'}) $createdVersion
    $updated=Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/course-filters/$filterId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[2] -Body $updatedBody
    $updatedVersion=[long]$updated.Payload.data.filter.version; $thirdOption=[string]$updated.Payload.data.filter.options[2].public_id
    $updateReplay=Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/course-filters/$filterId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[2] -Body $updatedBody
    $stale=Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/course-filters/$filterId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[3] -Body (New-FilterBody $categoryId 'Version périmée QA' @(@{public_id=$firstOption;title='Initiation'}) $createdVersion)
    $courseId=Invoke-Database 'SELECT id::text FROM learning.courses ORDER BY id LIMIT 1;' -Scalar
    Invoke-Database "INSERT INTO learning.course_filter_course_options(course_id,option_id) VALUES('$courseId'::uuid,'$firstOption'::uuid);" | Out-Null
    $removeUsed=Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/course-filters/$filterId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[4] -Body (New-FilterBody $categoryId "Suppression protégée QA $suffix" @(@{public_id=$secondOption;title='Expert'},@{public_id=$thirdOption;title='Intermédiaire'}) $updatedVersion)
    $deleteUsed=Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/course-filters/$filterId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[5] -Body (@{version=$updatedVersion}|ConvertTo-Json -Compress)
    $categoryUsed=Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/categories/$categoryId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[6] -Body (@{version=1}|ConvertTo-Json -Compress)
    Invoke-Database "DELETE FROM learning.course_filter_course_options WHERE course_id='$courseId'::uuid AND option_id='$firstOption'::uuid;" | Out-Null
    $finalBody=New-FilterBody $categoryId "Niveau final QA $suffix" @(@{public_id=$secondOption;title='Expert'},@{public_id=$thirdOption;title='Intermédiaire'}) $updatedVersion
    $finalUpdate=Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/course-filters/$filterId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[7] -Body $finalBody
    $finalVersion=[long]$finalUpdate.Payload.data.filter.version
    $deleted=Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/admin/course-filters/$filterId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[8] -Body (@{version=$finalVersion}|ConvertTo-Json -Compress)
    $deleteReplay=Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/course-filters/$filterId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[8] -Body (@{version=$finalVersion}|ConvertTo-Json -Compress)
    $missing=Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/course-filters/$filterId" -Cookie $cookie
    $categoryDeleted=Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/categories/$categoryId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[9] -Body (@{version=1}|ConvertTo-Json -Compress)
    $journal=Invoke-Database "SELECT (SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type='course_filter')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='course_filter' AND aggregate_id='$filterId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='course_filter' AND aggregate_id='$filterId' AND (payload::text ILIKE '%title%' OR payload::text ILIKE '%category%' OR payload::text ILIKE '%secret%'))::text;" -Scalar
    $journalParts=$journal-split'\|'
    $legacyList=(& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/filters"|Out-String).Trim()-split'\|',2
    $legacyCreate=(& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/filters/create"|Out-String).Trim()-split'\|',2
    $legacyEdit=(& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/filters/1/edit"|Out-String).Trim()-split'\|',2
    $legacyDelete=(& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/filters/1/delete"|Out-String).Trim()-split'\|',2
    $legacyCategory=(& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/filters/get-by-category-id/1"|Out-String).Trim()-split'\|',2
    $migrationVersion=[int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)
    $assertions=[ordered]@{
        migration_105_applied=$migrationVersion-ge 105
        anonymous_administration_rejected=$anonymous.Status-eq 401
        native_catalog_is_paginated=$initial.Status-eq 200-and $null-ne$initial.Payload.meta.pagination
        next_admin_page_preserves_current_design=[int]$page.StatusCode-eq 200-and $page.Content.Contains('Filtres pédagogiques')-and $page.Content.Contains('EXPÉRIENCE DE DÉCOUVERTE')
        creation_and_exact_replay_work=$created.Status-eq 201-and $createdVersion-eq 1-and [long]$created.Payload.data.filter.legacy_id-lt 0-and @($created.Payload.data.filter.options).Count-eq 2-and $createReplay.Status-eq 201-and [bool]$createReplay.Payload.data.reused
        conflicting_replay_is_rejected=$conflict.Status-eq 409-and [string]$conflict.Payload.error.code-eq'idempotency_conflict'
        invalid_category_is_rejected=$invalidCategory.Status-eq 422-and [string]$invalidCategory.Payload.error.code-eq'invalid_category'
        filters_detail_and_category_options_are_native=$filtered.Status-eq 200-and @($filtered.Payload.data).Count-eq 1-and [string]$detail.Payload.data.category_id-eq$categoryId-and @($categoryOptions.Payload.data|Where-Object public_id -eq $categoryId).Count-eq 1
        options_are_reordered_and_versioned=$updated.Status-eq 200-and $updatedVersion-eq 2-and [string]$updated.Payload.data.filter.options[0].public_id-eq$secondOption-and @($updated.Payload.data.filter.options).Count-eq 3-and $updateReplay.Status-eq 200-and [bool]$updateReplay.Payload.data.reused
        stale_version_is_rejected=$stale.Status-eq 409-and [string]$stale.Payload.error.code-eq'version_conflict'
        assigned_options_filter_and_category_are_protected=$removeUsed.Status-eq 409-and [string]$removeUsed.Payload.error.code-eq'filter_in_use'-and $deleteUsed.Status-eq 409-and [string]$deleteUsed.Payload.error.code-eq'filter_in_use'-and $categoryUsed.Status-eq 409-and [string]$categoryUsed.Payload.error.code-eq'category_in_use'
        cleanup_update_and_deletion_are_exact=$finalUpdate.Status-eq 200-and $finalVersion-eq 3-and @($finalUpdate.Payload.data.filter.options).Count-eq 2-and $deleted.Status-eq 200-and [string]$deleted.Payload.data.filter_id-eq$filterId-and $deleteReplay.Status-eq 200-and [bool]$deleteReplay.Payload.data.reused-and $missing.Status-eq 404-and $categoryDeleted.Status-eq 200
        audit_and_safe_outbox_are_complete=[int]$journalParts[0]-eq 4-and [int]$journalParts[1]-eq 4-and [int]$journalParts[2]-eq 0
        legacy_routes_redirect_without_get_mutations=[int]$legacyList[0]-eq 308-and [string]$legacyList[1]-eq"$WebBaseUrl/panel/admin/course-filters"-and [int]$legacyCreate[0]-eq 308-and [string]$legacyCreate[1]-eq"$WebBaseUrl/panel/admin/course-filters?mode=create"-and [int]$legacyEdit[0]-eq 308-and [string]$legacyEdit[1]-eq"$WebBaseUrl/panel/admin/course-filters?filter=1"-and [int]$legacyDelete[0]-eq 308-and [string]$legacyDelete[1]-eq"$WebBaseUrl/panel/admin/course-filters?filter=1"-and [int]$legacyCategory[0]-eq 308-and [string]$legacyCategory[1]-eq"$WebBaseUrl/panel/admin/course-filters?category=1"
        api_and_web_are_both_live=(Invoke-WebRequest -UseBasicParsing "$ApiBaseUrl/health/live").StatusCode-eq 200-and (Invoke-WebRequest -UseBasicParsing "$WebBaseUrl/api/health").StatusCode-eq 200
    }
    $passed=-not($assertions.Values-contains$false)
    $report=[ordered]@{schema_version=1;generated_at=(Get-Date).ToUniversalTime().ToString('o');passed=$passed;evidence=@{migration_version=$migrationVersion;filter_public_id=$filterId;created_version=$createdVersion;updated_version=$updatedVersion;final_version=$finalVersion;audits=[int]$journalParts[0];outbox_events=[int]$journalParts[1]};assertions=$assertions}
    New-Item -ItemType Directory -Force -Path(Split-Path $reportFile -Parent)|Out-Null; $report|ConvertTo-Json -Depth 10|Set-Content $reportFile -Encoding utf8
    $hash=(Get-FileHash $reportFile -Algorithm SHA256).Hash.ToLowerInvariant(); [ordered]@{report=$reportFile;sha256=$hash;passed=$passed;assertions=$assertions}|ConvertTo-Json -Depth 10
    if(-not$passed){exit 1}
}
finally {
    if($filterId){Invoke-Database "DELETE FROM learning.course_filter_course_options WHERE option_id IN (SELECT id FROM learning.course_filter_options WHERE filter_id='$filterId'::uuid); DELETE FROM learning.course_filters WHERE id='$filterId'::uuid;"|Out-Null}
    Invoke-Database "DELETE FROM learning.categories WHERE id='$categoryId'::uuid; DELETE FROM platform.outbox_events WHERE (aggregate_type='course_filter' AND aggregate_id='$filterId') OR (aggregate_type='learning_category' AND aggregate_id='$categoryId'); DELETE FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type IN ('course_filter','learning_category'); DELETE FROM platform.idempotency_keys WHERE owner_public_id='$adminId'::uuid; DELETE FROM identity.accounts WHERE id='$adminId'::uuid; DELETE FROM identity.roles WHERE id='$roleId'::uuid;" | Out-Null
}
