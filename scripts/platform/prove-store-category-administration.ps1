#requires -Version 7.0
<#
    Proves the native store category administration end to end:
    Next BFF -> Go API -> real PostgreSQL.

    Unlike the earlier proofs this script is written on several lines on purpose.
    The dense single-line style hid three PowerShell argument-parsing defects in
    prove-trending-category-administration.ps1, which stopped it from ever running.
#>
param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/store-category-administration-v3.json',
    [string]$Distribution = 'Ubuntu'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath

$adminId = [guid]::NewGuid().ToString()
$roleId = [guid]::NewGuid().ToString()
$sessionId = [guid]::NewGuid().ToString()
$productId = [guid]::NewGuid().ToString()
$keys = 1..16 | ForEach-Object { [guid]::NewGuid().ToString() }
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$suffix = $adminId.Substring(0, 8)
$rootId = ''
$childId = ''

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

function New-CategoryBody {
    param(
        [string]$Title,
        [string]$Subtitle,
        [string]$Icon = 'shopping-bag',
        [string]$Slug = '',
        [string]$ParentId = '',
        [int]$DisplayOrder = 0,
        [bool]$Enabled = $true,
        [long]$Version = 0
    )
    $body = [ordered]@{
        parent_id     = $ParentId
        slug          = $Slug
        enabled       = $Enabled
        display_order = $DisplayOrder
        icon          = $Icon
        locale        = 'fr'
        title         = $Title
        subtitle      = $Subtitle
    }
    if ($Version -gt 0) { $body.version = $Version }
    $body | ConvertTo-Json -Compress
}

function Get-RedirectResult {
    param([string]$Path)
    $raw = (& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl$Path" | Out-String).Trim()
    $parts = $raw -split '\|', 2
    [pscustomobject]@{ Status = [int]$parts[0]; Location = [string]$parts[1] }
}

$session = New-SessionSecret
$csrf = New-SessionSecret
$cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"

$catalog = Get-Content -Raw (Join-Path $root 'docs/migration-v3/data-catalog.mysql.json') | ConvertFrom-Json
$source = $catalog.tables | Where-Object table -eq 'product_categories'

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified)
    VALUES('$adminId'::uuid,'store-category-admin-$suffix@example.test','Administrateur Boutique QA','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$adminId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator)
    VALUES('$roleId'::uuid,$legacyId,'qa_store_categories_$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
    SELECT $legacyId-row_number() OVER(),'$roleId'::uuid,id,true FROM identity.permissions
    WHERE code IN ('admin_store_categories_list','admin_store_categories_create','admin_store_categories_edit','admin_store_categories_delete');
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$adminId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at)
    VALUES('$sessionId'::uuid,'$adminId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
"@ | Out-Null

    $migrationVersion = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)

    # Full fingerprint of every imported row, so nothing can change unnoticed.
    $importedBefore = Invoke-Database @"
SELECT COALESCE(string_agg(line,E'\n' ORDER BY line),'') FROM (
  SELECT category.id::text||'|'||category.legacy_id::text||'|'||category.slug||'|'||category.enabled::text
      ||'|'||category.display_order::text||'|'||COALESCE(category.icon,'')||'|'||category.administration_version::text
      ||'|'||category.created_at::text||'|'||category.updated_at::text
      ||'|'||COALESCE((SELECT string_agg(t.locale||'='||t.title,',' ORDER BY t.locale) FROM commerce.product_category_translations t WHERE t.category_id=category.id),'') AS line
  FROM commerce.product_categories category WHERE category.legacy_id>0
) rows;
"@ -Scalar

    # Only an imported category that still carries dependencies may be used for the
    # refusal test. Picking one blindly once deleted real imported data.
    $importedDependent = Invoke-Database @"
SELECT COALESCE((
  SELECT category.id::text||'|'||category.administration_version::text||'|'||(
      (SELECT count(*) FROM commerce.products value WHERE value.category_id=category.id)
      +(SELECT count(*) FROM commerce.product_categories child WHERE child.parent_id=category.id))::text
  FROM commerce.product_categories category
  WHERE category.legacy_id>0
    AND ((SELECT count(*) FROM commerce.products value WHERE value.category_id=category.id)
        +(SELECT count(*) FROM commerce.product_categories child WHERE child.parent_id=category.id))>0
  ORDER BY category.legacy_id LIMIT 1
),'');
"@ -Scalar

    # Reads and the server-rendered screen.
    $anonymous = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-categories"
    $initial = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-categories?page=1" -Cookie $cookie
    $screen = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/store-categories" -Headers @{ Cookie = $cookie }

    # Creation, exact replay and divergent replay.
    $rootBody = New-CategoryBody -Title "Rayon QA $suffix" -Subtitle 'Sous-titre du rayon QA' -Slug "qa-store-root-$suffix"
    $created = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/store-categories" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] -Body $rootBody
    $rootId = [string]$created.Payload.data.category.public_id
    $rootVersion = [long]$created.Payload.data.category.version
    $replay = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-categories" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] -Body $rootBody
    $conflict = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-categories" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] -Body (New-CategoryBody -Title "Autre rayon $suffix" -Subtitle 'Autre sous-titre QA')

    # Rejected payloads.
    $shortSubtitle = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-categories" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[1] -Body (New-CategoryBody -Title "Titre valide $suffix" -Subtitle 'ab')
    $missingIcon = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-categories" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[2] -Body (New-CategoryBody -Title "Titre valide $suffix" -Subtitle 'Sous-titre valide' -Icon '')
    $duplicateSlug = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-categories" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[3] -Body (New-CategoryBody -Title "Doublon $suffix" -Subtitle 'Sous-titre doublon' -Slug "qa-store-root-$suffix")

    # Two-level taxonomy.
    $childBody = New-CategoryBody -Title "Sous-rayon QA $suffix" -Subtitle 'Sous-titre du sous-rayon QA' -Slug "qa-store-child-$suffix" -ParentId $rootId -DisplayOrder 1
    $child = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/store-categories" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[4] -Body $childBody
    $childId = [string]$child.Payload.data.category.public_id
    $childVersion = [long]$child.Payload.data.category.version
    $grandchild = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-categories" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[5] -Body (New-CategoryBody -Title "Niveau interdit $suffix" -Subtitle 'Trois niveaux refuses' -ParentId $childId)

    # Reads again: search, detail and parent options.
    $filtered = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-categories?search=$suffix&page=1" -Cookie $cookie
    $detail = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-categories/$childId" -Cookie $cookie
    $parents = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-categories/parent-options" -Cookie $cookie

    # Versioned update, exact replay and stale version.
    $updatedBody = New-CategoryBody -Title "Sous-rayon actualise $suffix" -Subtitle 'Sous-titre actualise QA' -Slug "qa-store-child-updated-$suffix" -ParentId $rootId -DisplayOrder 2 -Version $childVersion
    $updated = Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/store-categories/$childId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[6] -Body $updatedBody
    $updatedVersion = [long]$updated.Payload.data.category.version
    $updateReplay = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-categories/$childId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[6] -Body $updatedBody
    $stale = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-categories/$childId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[7] -Body (New-CategoryBody -Title "Version obsolete $suffix" -Subtitle 'Sous-titre obsolete' -ParentId $rootId -Version $childVersion)

    # Dependency protection: a child, then a product.
    $childProtected = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/store-categories/$rootId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[8] -Body (@{ version = $rootVersion } | ConvertTo-Json -Compress)
    Invoke-Database @"
INSERT INTO commerce.products(id,creator_account_id,category_id,slug,product_type,status,currency,unlimited_inventory,created_at,updated_at)
    VALUES('$productId'::uuid,'$adminId'::uuid,'$childId'::uuid,'qa-store-product-$suffix','virtual','draft','EUR',true,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
"@ | Out-Null
    $productProtected = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/store-categories/$childId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[9] -Body (@{ version = $updatedVersion } | ConvertTo-Json -Compress)
    $withProduct = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-categories/$childId" -Cookie $cookie
    Invoke-Database "DELETE FROM commerce.products WHERE id='$productId'::uuid;" | Out-Null

    # An imported row that still carries dependencies must be refused. When the
    # snapshot holds no such row the attempt is skipped: a delete that would
    # succeed must never be fired at imported data.
    $importedDependencyCase = 'absent'
    $importedDependencyProtected = $true
    if ($importedDependent) {
        $dependentParts = $importedDependent -split '\|'
        $importedId = [string]$dependentParts[0]
        $importedVersion = [long]$dependentParts[1]
        $importedDependencies = [int]$dependentParts[2]
        $importedProtected = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/store-categories/$importedId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[10] -Body (@{ version = $importedVersion } | ConvertTo-Json -Compress)
        $importedDependencyCase = "refused:$importedDependencies"
        $importedDependencyProtected = $importedProtected.Status -eq 409 -and [string]$importedProtected.Payload.error.code -eq 'category_in_use'
    }

    # Deletion and exact replay.
    $deletedChild = Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/admin/store-categories/$childId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[11] -Body (@{ version = $updatedVersion } | ConvertTo-Json -Compress)
    $deleteReplay = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/store-categories/$childId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[11] -Body (@{ version = $updatedVersion } | ConvertTo-Json -Compress)
    $missing = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-categories/$childId" -Cookie $cookie
    $deletedRoot = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/store-categories/$rootId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[12] -Body (@{ version = $rootVersion } | ConvertTo-Json -Compress)

    # Governance: audit present, outbox free of titles, slugs, icons and SEO.
    $journal = Invoke-Database @"
SELECT (SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type='store_category')::text
    ||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='store_category' AND aggregate_id IN ('$rootId','$childId'))::text
    ||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='store_category' AND aggregate_id IN ('$rootId','$childId')
        AND (payload::text ILIKE '%title%' OR payload::text ILIKE '%slug%' OR payload::text ILIKE '%icon%' OR payload::text ILIKE '%seo%' OR payload::text ILIKE '%qa%'))::text;
"@ -Scalar
    $journalParts = $journal -split '\|'

    $importedAfter = Invoke-Database @"
SELECT COALESCE(string_agg(line,E'\n' ORDER BY line),'') FROM (
  SELECT category.id::text||'|'||category.legacy_id::text||'|'||category.slug||'|'||category.enabled::text
      ||'|'||category.display_order::text||'|'||COALESCE(category.icon,'')||'|'||category.administration_version::text
      ||'|'||category.created_at::text||'|'||category.updated_at::text
      ||'|'||COALESCE((SELECT string_agg(t.locale||'='||t.title,',' ORDER BY t.locale) FROM commerce.product_category_translations t WHERE t.category_id=category.id),'') AS line
  FROM commerce.product_categories category WHERE category.legacy_id>0
) rows;
"@ -Scalar

    # Compatibility redirects, without reproducing the historical GET mutations.
    $legacyList = Get-RedirectResult '/admin/store/categories'
    $legacyCreate = Get-RedirectResult '/admin/store/categories/create'
    $legacyEdit = Get-RedirectResult '/admin/store/categories/1/edit'
    $legacyDelete = Get-RedirectResult '/admin/store/categories/1/delete'

    $apiLive = (Invoke-WebRequest -UseBasicParsing "$ApiBaseUrl/health/live").StatusCode
    $webLive = (Invoke-WebRequest -UseBasicParsing "$WebBaseUrl/api/health").StatusCode

    $assertions = [ordered]@{
        source_catalog_is_exact = $catalog.exact_counts -and [string]$source.row_count_kind -eq 'exact' -and [long]$source.row_count -eq 2
        migration_108_applied = $migrationVersion -ge 108
        anonymous_administration_rejected = $anonymous.Status -eq 401
        native_catalog_is_paginated = $initial.Status -eq 200 -and $null -ne $initial.Payload.meta.pagination
        next_admin_page_preserves_current_design = [int]$screen.StatusCode -eq 200 -and $screen.Content.Contains('Catégories boutique') -and $screen.Content.Contains('TAXONOMIE BOUTIQUE')
        creation_and_exact_replay_work = $created.Status -eq 201 -and $rootVersion -eq 1 -and [long]$created.Payload.data.category.legacy_id -lt 0 -and [string]$created.Payload.data.category.slug -eq "qa-store-root-$suffix" -and $replay.Status -eq 201 -and [bool]$replay.Payload.data.reused
        conflicting_replay_is_rejected = $conflict.Status -eq 409 -and [string]$conflict.Payload.error.code -eq 'idempotency_conflict'
        short_subtitle_is_rejected = $shortSubtitle.Status -eq 422 -and [string]$shortSubtitle.Payload.error.code -eq 'validation_failed'
        missing_icon_is_rejected = $missingIcon.Status -eq 422 -and [string]$missingIcon.Payload.error.code -eq 'validation_failed'
        duplicate_slug_is_rejected = $duplicateSlug.Status -eq 409 -and [string]$duplicateSlug.Payload.error.code -eq 'duplicate_slug'
        hierarchy_stays_two_levels = $child.Status -eq 201 -and [string]$child.Payload.data.category.parent_id -eq $rootId -and $grandchild.Status -eq 422 -and [string]$grandchild.Payload.error.code -eq 'invalid_parent'
        search_detail_and_parent_options_are_native = $filtered.Status -eq 200 -and @($filtered.Payload.data).Count -eq 2 -and [string]$detail.Payload.data.public_id -eq $childId -and @($parents.Payload.data | Where-Object public_id -eq $rootId).Count -eq 1 -and @($parents.Payload.data | Where-Object public_id -eq $childId).Count -eq 0
        update_is_versioned_and_replay_safe = $updated.Status -eq 200 -and $updatedVersion -eq 2 -and [string]$updated.Payload.data.category.slug -eq "qa-store-child-updated-$suffix" -and $updateReplay.Status -eq 200 -and [bool]$updateReplay.Payload.data.reused
        stale_version_is_rejected = $stale.Status -eq 409 -and [string]$stale.Payload.error.code -eq 'version_conflict'
        child_dependency_is_protected = $childProtected.Status -eq 409 -and [string]$childProtected.Payload.error.code -eq 'category_in_use'
        product_dependency_is_protected = $productProtected.Status -eq 409 -and [string]$productProtected.Payload.error.code -eq 'category_in_use' -and [int]$withProduct.Payload.data.product_count -eq 1
        imported_dependency_is_protected = $importedDependencyProtected
        deletion_and_replay_are_exact = $deletedChild.Status -eq 200 -and [string]$deletedChild.Payload.data.category_id -eq $childId -and $deleteReplay.Status -eq 200 -and [bool]$deleteReplay.Payload.data.reused -and $missing.Status -eq 404 -and $deletedRoot.Status -eq 200
        imported_catalog_is_untouched = [string]$importedAfter -eq [string]$importedBefore
        audit_and_safe_outbox_are_complete = [int]$journalParts[0] -eq 5 -and [int]$journalParts[1] -eq 5 -and [int]$journalParts[2] -eq 0
        legacy_routes_redirect_without_get_mutations = $legacyList.Status -eq 308 -and $legacyList.Location -eq "$WebBaseUrl/panel/admin/store-categories" -and $legacyCreate.Status -eq 308 -and $legacyCreate.Location -eq "$WebBaseUrl/panel/admin/store-categories?mode=create" -and $legacyEdit.Status -eq 308 -and $legacyEdit.Location -eq "$WebBaseUrl/panel/admin/store-categories?category=1" -and $legacyDelete.Status -eq 308 -and $legacyDelete.Location -eq "$WebBaseUrl/panel/admin/store-categories?category=1"
        api_and_web_are_both_live = $apiLive -eq 200 -and $webLive -eq 200
    }

    $passed = -not ($assertions.Values -contains $false)
    $report = [ordered]@{
        schema_version = 1
        generated_at = (Get-Date).ToUniversalTime().ToString('o')
        passed = $passed
        evidence = @{
            migration_version = $migrationVersion
            source_rows = [long]$source.row_count
            root_public_id = $rootId
            child_public_id = $childId
            root_version = $rootVersion
            updated_version = $updatedVersion
            imported_dependency_case = $importedDependencyCase
            imported_rows = @($importedBefore -split "`n" | Where-Object { $_ }).Count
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
    $cleanup = @("DELETE FROM commerce.products WHERE id='$productId'::uuid;")
    foreach ($id in @($childId, $rootId)) {
        if ($id) { $cleanup += "DELETE FROM commerce.product_categories WHERE id='$id'::uuid;" }
    }
    if ($rootId -or $childId) {
        $ids = @($rootId, $childId) | Where-Object { $_ } | ForEach-Object { "'$_'" }
        $cleanup += "DELETE FROM platform.outbox_events WHERE aggregate_type='store_category' AND aggregate_id IN ($($ids -join ','));"
    }
    $cleanup += "DELETE FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type='store_category';"
    $cleanup += "DELETE FROM platform.idempotency_keys WHERE owner_public_id='$adminId'::uuid;"
    $cleanup += "DELETE FROM identity.accounts WHERE id='$adminId'::uuid;"
    $cleanup += "DELETE FROM identity.roles WHERE id='$roleId'::uuid;"
    Invoke-Database ($cleanup -join ' ') | Out-Null
}
