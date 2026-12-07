#requires -Version 7.0
<#
    Preuve de la tranche T2 d'admin/store : les mises en avant boutique.

    Elle vérifie en particulier les deux invariants qui n'existaient pas dans
    Laravel : l'étanchéité des deux emplacements et l'impossibilité de
    supprimer une catégorie encore mise en avant.
#>
param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/store-highlight-administration-v3.json',
    [string]$Distribution = 'Ubuntu'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath

$fullId = [guid]::NewGuid().ToString()
$partialId = [guid]::NewGuid().ToString()
$fullRoleId = [guid]::NewGuid().ToString()
$partialRoleId = [guid]::NewGuid().ToString()
$categoryId = [guid]::NewGuid().ToString()
$otherCategoryId = [guid]::NewGuid().ToString()
$keys = 1..20 | ForEach-Object { [guid]::NewGuid().ToString() }
$legacyBase = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$suffix = $fullId.Substring(0, 8)
$featuredId = ''
$topId = ''

function New-SessionSecret {
    $bytes = [byte[]]::new(32)
    $random = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $random.GetBytes($bytes) } finally { $random.Dispose() }
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $digest = [Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($raw))
    [pscustomobject]@{
        Raw  = $raw
        Hash = ([BitConverter]::ToString($digest) -replace '-', '').ToLowerInvariant()
    }
}

function Invoke-Database {
    param([string]$Sql, [switch]$Scalar)
    $arguments = @(
        '-d', $Distribution, '--', 'env', 'PGPASSWORD=lms_local_only_change_me',
        'psql', '-h', '127.0.0.1', '-p', '54320', '-U', 'lms', '-d', 'lms_v3',
        '-v', 'ON_ERROR_STOP=1', '-q'
    )
    if ($Scalar) { $arguments += @('-A', '-t') }
    $arguments += @('-c', $Sql)
    $output = & wsl.exe @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    $output
}

function Invoke-JsonRequest {
    param(
        [string]$Method,
        [string]$Uri,
        [string]$Cookie = '',
        [string]$Csrf = '',
        [string]$Key = '',
        [string]$Body = ''
    )
    $requestHeaders = @{ Accept = 'application/json' }
    if ($Cookie) { $requestHeaders.Cookie = $Cookie }
    if ($Csrf) { $requestHeaders['X-CSRF-Token'] = $Csrf }
    if ($Key) { $requestHeaders['Idempotency-Key'] = $Key }
    $request = @{ UseBasicParsing = $true; Method = $Method; Uri = $Uri; Headers = $requestHeaders }
    if ($Body) { $request.ContentType = 'application/json'; $request.Body = $Body }
    try {
        $response = Invoke-WebRequest @request
        $status = [int]$response.StatusCode
        $raw = [string]$response.Content
    }
    catch {
        if (-not $_.Exception.Response) { throw }
        $status = [int]$_.Exception.Response.StatusCode
        $raw = if ($_.ErrorDetails.Message) { [string]$_.ErrorDetails.Message } else { '' }
    }
    $payload = if ($raw) { $raw | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status = $status; Payload = $payload; Raw = $raw }
}

function New-HighlightBody {
    param([string]$CategoryId, [string]$Image, [int]$DisplayOrder = 0, [long]$Version = 0)
    $body = [ordered]@{ category_id = $CategoryId; image = $Image; display_order = $DisplayOrder }
    if ($Version -gt 0) { $body.version = $Version }
    $body | ConvertTo-Json -Compress
}

function Get-RedirectResult {
    param([string]$Path)
    $raw = (& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl$Path" | Out-String).Trim()
    $parts = $raw -split '\|', 2
    [pscustomobject]@{ Status = [int]$parts[0]; Location = [string]$parts[1] }
}

$fullSession = New-SessionSecret
$fullCsrf = New-SessionSecret
$fullCookie = "lms_session_v3=$($fullSession.Raw); lms_csrf_v3=$($fullCsrf.Raw)"
$partialSession = New-SessionSecret
$partialCsrf = New-SessionSecret
$partialCookie = "lms_session_v3=$($partialSession.Raw); lms_csrf_v3=$($partialCsrf.Raw)"

$catalog = Get-Content -Raw (Join-Path $root 'docs/migration-v3/data-catalog.mysql.json') | ConvertFrom-Json
$featuredSource = $catalog.tables | Where-Object table -eq 'product_featured_categories'
$topSource = $catalog.tables | Where-Object table -eq 'product_top_categories'

try {
    # Deux comptes : l'un sur les deux emplacements, l'autre sur la vitrine seule.
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
    ('$fullId'::uuid,'store-highlight-full-$suffix@example.test','Administrateur Vitrine QA','active',true),
    ('$partialId'::uuid,'store-highlight-partial-$suffix@example.test','Administrateur Partiel QA','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$fullId'::uuid,1),('$partialId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES
    ('$fullRoleId'::uuid,$legacyBase,'qa_store_highlights_full_$suffix',false),
    ('$partialRoleId'::uuid,$($legacyBase - 1),'qa_store_highlights_partial_$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
    SELECT $legacyBase-1000-row_number() OVER(),'$fullRoleId'::uuid,id,true FROM identity.permissions
    WHERE code IN ('admin_store_featured_categories','admin_store_top_categories','admin_store_categories_list','admin_store_categories_edit','admin_store_categories_delete');
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
    SELECT $legacyBase-2000-row_number() OVER(),'$partialRoleId'::uuid,id,true FROM identity.permissions
    WHERE code IN ('admin_store_featured_categories');
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES
    ('$fullId'::uuid,'$fullRoleId'::uuid,true),('$partialId'::uuid,'$partialRoleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
    (gen_random_uuid(),'$fullId'::uuid,decode('$($fullSession.Hash)','hex'),decode('$($fullCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
    (gen_random_uuid(),'$partialId'::uuid,decode('$($partialSession.Hash)','hex'),decode('$($partialCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO commerce.product_categories(id,slug,enabled,display_order,icon,created_by) VALUES
    ('$categoryId'::uuid,'qa-highlight-a-$suffix',true,1,'shopping-bag','$fullId'::uuid),
    ('$otherCategoryId'::uuid,'qa-highlight-b-$suffix',true,2,'shopping-bag','$fullId'::uuid);
INSERT INTO commerce.product_category_translations(category_id,locale,title,subtitle) VALUES
    ('$categoryId'::uuid,'fr','Rayon QA A $suffix','Sous-titre QA A'),
    ('$otherCategoryId'::uuid,'fr','Rayon QA B $suffix','Sous-titre QA B');
"@ | Out-Null

    $migrationVersion = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)

    # Lectures et rendu serveur.
    $anonymousFeatured = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-highlights/featured"
    $anonymousTop = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-highlights/top"
    $featuredList = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-highlights/featured?page=1" -Cookie $fullCookie
    $topList = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-highlights/top?page=1" -Cookie $fullCookie
    $featuredScreen = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/store-highlights/featured" -Headers @{ Cookie = $fullCookie }
    $topScreen = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/store-highlights/top" -Headers @{ Cookie = $fullCookie }

    # Cloisonnement des permissions : la vitrine seule ne donne pas les têtes de gondole.
    $partialOnFeatured = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-highlights/featured" -Cookie $partialCookie
    $partialOnTop = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-highlights/top" -Cookie $partialCookie

    # Création, rejeu exact, rejeu divergent.
    $featuredBody = New-HighlightBody -CategoryId $categoryId -Image "store/highlights/qa-$suffix.webp" -DisplayOrder 1
    $created = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/store-highlights/featured" -Cookie $fullCookie -Csrf $fullCsrf.Raw -Key $keys[0] -Body $featuredBody
    $featuredId = [string]$created.Payload.data.highlight.public_id
    $featuredVersion = [long]$created.Payload.data.highlight.version
    $replay = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-highlights/featured" -Cookie $fullCookie -Csrf $fullCsrf.Raw -Key $keys[0] -Body $featuredBody
    $conflict = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-highlights/featured" -Cookie $fullCookie -Csrf $fullCsrf.Raw -Key $keys[0] -Body (New-HighlightBody -CategoryId $otherCategoryId -Image 'store/highlights/other.webp')

    # Refus attendus.
    $duplicate = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-highlights/featured" -Cookie $fullCookie -Csrf $fullCsrf.Raw -Key $keys[1] -Body $featuredBody
    $invalidCategory = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-highlights/featured" -Cookie $fullCookie -Csrf $fullCsrf.Raw -Key $keys[2] -Body (New-HighlightBody -CategoryId ([guid]::NewGuid().ToString()) -Image 'store/highlights/ghost.webp')
    $missingImage = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-highlights/featured" -Cookie $fullCookie -Csrf $fullCsrf.Raw -Key $keys[3] -Body (New-HighlightBody -CategoryId $otherCategoryId -Image '')

    # La même catégorie reste légitime sur l'autre emplacement.
    $top = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/store-highlights/top" -Cookie $fullCookie -Csrf $fullCsrf.Raw -Key $keys[4] -Body $featuredBody
    $topId = [string]$top.Payload.data.highlight.public_id
    $topVersion = [long]$top.Payload.data.highlight.version

    # Étanchéité des emplacements.
    $featuredAfter = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-highlights/featured" -Cookie $fullCookie
    $topAfter = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-highlights/top" -Cookie $fullCookie
    $crossRead = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-highlights/top/$featuredId" -Cookie $fullCookie
    $crossUpdate = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-highlights/top/$featuredId" -Cookie $fullCookie -Csrf $fullCsrf.Raw -Key $keys[5] -Body (New-HighlightBody -CategoryId $categoryId -Image 'store/highlights/cross.webp' -Version $featuredVersion)

    # Les options signalent ce qui est déjà mis en avant.
    $options = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-highlights/featured/category-options" -Cookie $fullCookie
    $optionHighlighted = @($options.Payload.data | Where-Object { $_.public_id -eq $categoryId -and $_.highlighted }).Count
    $optionAvailable = @($options.Payload.data | Where-Object { $_.public_id -eq $otherCategoryId -and -not $_.highlighted }).Count

    # Modification versionnée, rejeu exact, version obsolète.
    $updatedBody = New-HighlightBody -CategoryId $otherCategoryId -Image "store/highlights/qa-updated-$suffix.webp" -DisplayOrder 3 -Version $featuredVersion
    $updated = Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/store-highlights/featured/$featuredId" -Cookie $fullCookie -Csrf $fullCsrf.Raw -Key $keys[6] -Body $updatedBody
    $updatedVersion = [long]$updated.Payload.data.highlight.version
    $updateReplay = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-highlights/featured/$featuredId" -Cookie $fullCookie -Csrf $fullCsrf.Raw -Key $keys[6] -Body $updatedBody
    $stale = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-highlights/featured/$featuredId" -Cookie $fullCookie -Csrf $fullCsrf.Raw -Key $keys[7] -Body (New-HighlightBody -CategoryId $otherCategoryId -Image 'store/highlights/stale.webp' -Version $featuredVersion)

    # Une catégorie mise en avant n'est plus supprimable par la tranche T1.
    $categoryVersion = [long](Invoke-Database "SELECT administration_version FROM commerce.product_categories WHERE id='$otherCategoryId'::uuid;" -Scalar)
    $categoryProtected = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/store-categories/$otherCategoryId" -Cookie $fullCookie -Csrf $fullCsrf.Raw -Key $keys[8] -Body (@{ version = $categoryVersion } | ConvertTo-Json -Compress)

    # Suppression et rejeu exact.
    $deleted = Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/admin/store-highlights/featured/$featuredId" -Cookie $fullCookie -Csrf $fullCsrf.Raw -Key $keys[9] -Body (@{ version = $updatedVersion } | ConvertTo-Json -Compress)
    $deleteReplay = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/store-highlights/featured/$featuredId" -Cookie $fullCookie -Csrf $fullCsrf.Raw -Key $keys[9] -Body (@{ version = $updatedVersion } | ConvertTo-Json -Compress)
    $missing = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-highlights/featured/$featuredId" -Cookie $fullCookie
    $deletedTop = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/store-highlights/top/$topId" -Cookie $fullCookie -Csrf $fullCsrf.Raw -Key $keys[10] -Body (@{ version = $topVersion } | ConvertTo-Json -Compress)

    # Journalisation sans donnée sensible.
    $journal = Invoke-Database @"
SELECT (SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$fullId'::uuid AND resource_type='store_category_highlight')::text
    ||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='store_category_highlight' AND aggregate_id IN ('$featuredId','$topId'))::text
    ||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='store_category_highlight' AND aggregate_id IN ('$featuredId','$topId')
        AND (payload::text ILIKE '%image%' OR payload::text ILIKE '%webp%' OR payload::text ILIKE '%title%' OR payload::text ILIKE '%slug%' OR payload::text ILIKE '%qa%'))::text;
"@ -Scalar
    $journalParts = $journal -split '\|'

    # Redirections de compatibilité, sans mutation GET.
    $legacyFeatured = Get-RedirectResult '/admin/store/featured-categories'
    $legacyFeaturedEdit = Get-RedirectResult '/admin/store/featured-categories/1/edit'
    $legacyFeaturedDelete = Get-RedirectResult '/admin/store/featured-categories/1/delete'
    $legacyTop = Get-RedirectResult '/admin/store/top-categories'
    $legacyTopEdit = Get-RedirectResult '/admin/store/top-categories/1/edit'
    $legacyTopDelete = Get-RedirectResult '/admin/store/top-categories/1/delete'

    $apiLive = (Invoke-WebRequest -UseBasicParsing "$ApiBaseUrl/health/live").StatusCode
    $webLive = (Invoke-WebRequest -UseBasicParsing "$WebBaseUrl/api/health").StatusCode

    $assertions = [ordered]@{
        source_catalog_is_exact_and_empty = $catalog.exact_counts -and [long]$featuredSource.row_count -eq 0 -and [string]$featuredSource.row_count_kind -eq 'exact' -and [long]$topSource.row_count -eq 0 -and [string]$topSource.row_count_kind -eq 'exact'
        migration_110_applied = $migrationVersion -ge 110
        anonymous_administration_rejected = $anonymousFeatured.Status -eq 401 -and $anonymousTop.Status -eq 401
        placement_permissions_stay_separate = $partialOnFeatured.Status -eq 200 -and $partialOnTop.Status -eq 403
        native_catalog_is_paginated = $featuredList.Status -eq 200 -and $null -ne $featuredList.Payload.meta.pagination -and $topList.Status -eq 200 -and $null -ne $topList.Payload.meta.pagination
        next_admin_pages_preserve_current_design = [int]$featuredScreen.StatusCode -eq 200 -and $featuredScreen.Content.Contains('Vitrine éditoriale') -and [int]$topScreen.StatusCode -eq 200 -and $topScreen.Content.Contains('Têtes de gondole')
        creation_and_exact_replay_work = $created.Status -eq 201 -and $featuredVersion -eq 1 -and [long]$created.Payload.data.highlight.legacy_id -lt 0 -and [string]$created.Payload.data.highlight.placement -eq 'featured' -and $replay.Status -eq 201 -and [bool]$replay.Payload.data.reused
        conflicting_replay_is_rejected = $conflict.Status -eq 409 -and [string]$conflict.Payload.error.code -eq 'idempotency_conflict'
        duplicate_category_is_rejected = $duplicate.Status -eq 409 -and [string]$duplicate.Payload.error.code -eq 'duplicate_category'
        invalid_category_is_rejected = $invalidCategory.Status -eq 422 -and [string]$invalidCategory.Payload.error.code -eq 'invalid_category'
        missing_image_is_rejected = $missingImage.Status -eq 422 -and [string]$missingImage.Payload.error.code -eq 'validation_failed'
        same_category_is_allowed_on_the_other_placement = $top.Status -eq 201 -and [string]$top.Payload.data.highlight.placement -eq 'top' -and $topId -ne $featuredId
        placements_never_leak = @($featuredAfter.Payload.data | Where-Object public_id -eq $topId).Count -eq 0 -and @($topAfter.Payload.data | Where-Object public_id -eq $featuredId).Count -eq 0 -and $crossRead.Status -eq 404 -and $crossUpdate.Status -eq 404
        category_options_flag_what_is_highlighted = $options.Status -eq 200 -and $optionHighlighted -eq 1 -and $optionAvailable -eq 1
        update_is_versioned_and_replay_safe = $updated.Status -eq 200 -and $updatedVersion -eq 2 -and [string]$updated.Payload.data.highlight.category_id -eq $otherCategoryId -and $updateReplay.Status -eq 200 -and [bool]$updateReplay.Payload.data.reused
        stale_version_is_rejected = $stale.Status -eq 409 -and [string]$stale.Payload.error.code -eq 'version_conflict'
        highlighted_category_cannot_be_deleted = $categoryProtected.Status -eq 409 -and [string]$categoryProtected.Payload.error.code -eq 'category_in_use'
        deletion_and_replay_are_exact = $deleted.Status -eq 200 -and [string]$deleted.Payload.data.highlight_id -eq $featuredId -and $deleteReplay.Status -eq 200 -and [bool]$deleteReplay.Payload.data.reused -and $missing.Status -eq 404 -and $deletedTop.Status -eq 200
        audit_and_safe_outbox_are_complete = [int]$journalParts[0] -eq 5 -and [int]$journalParts[1] -eq 5 -and [int]$journalParts[2] -eq 0
        legacy_routes_redirect_without_get_mutations = $legacyFeatured.Status -eq 308 -and $legacyFeatured.Location -eq "$WebBaseUrl/panel/admin/store-highlights/featured" -and $legacyFeaturedEdit.Status -eq 308 -and $legacyFeaturedEdit.Location -eq "$WebBaseUrl/panel/admin/store-highlights/featured?highlight=1" -and $legacyFeaturedDelete.Status -eq 308 -and $legacyFeaturedDelete.Location -eq "$WebBaseUrl/panel/admin/store-highlights/featured?highlight=1" -and $legacyTop.Status -eq 308 -and $legacyTop.Location -eq "$WebBaseUrl/panel/admin/store-highlights/top" -and $legacyTopEdit.Status -eq 308 -and $legacyTopEdit.Location -eq "$WebBaseUrl/panel/admin/store-highlights/top?highlight=1" -and $legacyTopDelete.Status -eq 308 -and $legacyTopDelete.Location -eq "$WebBaseUrl/panel/admin/store-highlights/top?highlight=1"
        api_and_web_are_both_live = $apiLive -eq 200 -and $webLive -eq 200
    }

    $passed = -not ($assertions.Values -contains $false)
    $report = [ordered]@{
        schema_version = 1
        generated_at = (Get-Date).ToUniversalTime().ToString('o')
        passed = $passed
        evidence = @{
            migration_version = $migrationVersion
            featured_source_rows = [long]$featuredSource.row_count
            top_source_rows = [long]$topSource.row_count
            featured_public_id = $featuredId
            top_public_id = $topId
            featured_version = $updatedVersion
            audits = [int]$journalParts[0]
            outbox_events = [int]$journalParts[1]
        }
        assertions = $assertions
    }
    New-Item -ItemType Directory -Force -Path (Split-Path $reportFile -Parent) | Out-Null
    $report | ConvertTo-Json -Depth 10 | Set-Content $reportFile -Encoding utf8
    $hash = (Get-FileHash $reportFile -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{ report = $reportFile; sha256 = $hash; passed = $passed; assertions = $assertions } | ConvertTo-Json -Depth 10
    if (-not $passed) { exit 1 }
}
finally {
    $cleanup = @()
    $cleanup += "DELETE FROM commerce.product_category_highlights WHERE category_id IN ('$categoryId'::uuid,'$otherCategoryId'::uuid);"
    $ids = @($featuredId, $topId) | Where-Object { $_ } | ForEach-Object { "'$_'" }
    if ($ids) {
        $cleanup += "DELETE FROM platform.outbox_events WHERE aggregate_type='store_category_highlight' AND aggregate_id IN ($($ids -join ','));"
    }
    $cleanup += "DELETE FROM commerce.product_categories WHERE id IN ('$categoryId'::uuid,'$otherCategoryId'::uuid);"
    $cleanup += "DELETE FROM platform.audit_events WHERE actor_public_id IN ('$fullId'::uuid,'$partialId'::uuid);"
    $cleanup += "DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$fullId'::uuid,'$partialId'::uuid);"
    $cleanup += "DELETE FROM identity.accounts WHERE id IN ('$fullId'::uuid,'$partialId'::uuid);"
    $cleanup += "DELETE FROM identity.roles WHERE id IN ('$fullRoleId'::uuid,'$partialRoleId'::uuid);"
    Invoke-Database ($cleanup -join ' ') | Out-Null
}
