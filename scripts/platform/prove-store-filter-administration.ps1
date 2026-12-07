#requires -Version 7.0
<#
    Preuve de la tranche T4 d'admin/store : les filtres boutique.

    Elle exerce le jeu d'options complet — création, réordonnancement,
    renommage, retrait — et les trois protections qui n'existaient pas dans
    Laravel : une option choisie par un produit, le filtre qui la porte et la
    catégorie qui porte le filtre restent indestructibles.
#>
param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/store-filter-administration-v3.json',
    [string]$Distribution = 'Ubuntu'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath

$adminId = [guid]::NewGuid().ToString()
$roleId = [guid]::NewGuid().ToString()
$sessionId = [guid]::NewGuid().ToString()
$categoryId = [guid]::NewGuid().ToString()
$productId = [guid]::NewGuid().ToString()
$keys = 1..20 | ForEach-Object { [guid]::NewGuid().ToString() }
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$suffix = $adminId.Substring(0, 8)
$filterId = ''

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

function New-FilterBody {
    param([string]$Category, [string]$Title, [array]$Options, [long]$Version = 0)
    $body = [ordered]@{ category_id = $Category; locale = 'fr'; title = $Title; options = $Options }
    if ($Version -gt 0) { $body.version = $Version }
    $body | ConvertTo-Json -Depth 5 -Compress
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
$sourceTables = @('product_filters', 'product_filter_translations', 'product_filter_options', 'product_filter_option_translations', 'product_selected_filter_options')
$sources = $sourceTables | ForEach-Object { $name = $_; $catalog.tables | Where-Object table -eq $name }
$sourceRows = ($sources | Measure-Object -Property row_count -Sum).Sum
$sourceExact = @($sources | Where-Object { [string]$_.row_count_kind -eq 'exact' }).Count

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified)
    VALUES('$adminId'::uuid,'store-filter-admin-$suffix@example.test','Administrateur Filtres Boutique QA','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$adminId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator)
    VALUES('$roleId'::uuid,$legacyId,'qa_store_filters_$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
    SELECT $legacyId-row_number() OVER(),'$roleId'::uuid,id,true FROM identity.permissions
    WHERE code IN ('admin_store_filters_list','admin_store_filters_create','admin_store_filters_edit','admin_store_filters_delete','admin_store_categories_delete');
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$adminId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at)
    VALUES('$sessionId'::uuid,'$adminId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO commerce.product_categories(id,slug,enabled,display_order,icon,created_by)
    VALUES('$categoryId'::uuid,'qa-store-filter-category-$suffix',true,1,'shopping-bag','$adminId'::uuid);
INSERT INTO commerce.product_category_translations(category_id,locale,title,subtitle)
    VALUES('$categoryId'::uuid,'fr','Rayon filtres QA $suffix','Sous-titre QA');
INSERT INTO commerce.products(id,creator_account_id,category_id,slug,product_type,status,currency,unlimited_inventory,created_at,updated_at)
    VALUES('$productId'::uuid,'$adminId'::uuid,'$categoryId'::uuid,'qa-store-filter-product-$suffix','virtual','draft','EUR',true,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
"@ | Out-Null

    $migrationVersion = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)

    # Lectures et rendu serveur.
    $anonymous = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-filters"
    $initial = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-filters?page=1" -Cookie $cookie
    $screen = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/store-filters" -Headers @{ Cookie = $cookie }

    # Création, rejeu exact, rejeu divergent, catégorie absente.
    $createBody = New-FilterBody $categoryId "Matière QA $suffix" @(@{ title = 'Coton' }, @{ title = 'Lin' })
    $created = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/store-filters" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] -Body $createBody
    $filterId = [string]$created.Payload.data.filter.public_id
    $createdVersion = [long]$created.Payload.data.filter.version
    $firstOption = [string]$created.Payload.data.filter.options[0].public_id
    $secondOption = [string]$created.Payload.data.filter.options[1].public_id
    $createReplay = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-filters" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] -Body $createBody
    $conflict = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-filters" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] -Body (New-FilterBody $categoryId 'Autre filtre QA' @(@{ title = 'Oui' }))
    $invalidCategory = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-filters" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[1] -Body (New-FilterBody ([guid]::NewGuid().ToString()) 'Catégorie absente QA' @())

    # Recherche, détail, options de catégorie.
    $filtered = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-filters?search=$suffix&category=$categoryId&page=1" -Cookie $cookie
    $detail = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-filters/$filterId" -Cookie $cookie
    $categoryOptions = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-filters/category-options" -Cookie $cookie

    # Réordonnancement, renommage, ajout : une seule mutation versionnée.
    $updatedBody = New-FilterBody $categoryId "Matière actualisée QA $suffix" @(
        @{ public_id = $secondOption; title = 'Lin lavé' },
        @{ public_id = $firstOption; title = 'Coton bio' },
        @{ title = 'Laine' }
    ) $createdVersion
    $updated = Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/store-filters/$filterId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[2] -Body $updatedBody
    $updatedVersion = [long]$updated.Payload.data.filter.version
    $thirdOption = [string]$updated.Payload.data.filter.options[2].public_id
    $updateReplay = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-filters/$filterId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[2] -Body $updatedBody
    $stale = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-filters/$filterId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[3] -Body (New-FilterBody $categoryId 'Version périmée QA' @(@{ public_id = $firstOption; title = 'Coton bio' }) $createdVersion)
    $foreign = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-filters/$filterId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[4] -Body (New-FilterBody $categoryId 'Option étrangère QA' @(@{ public_id = ([guid]::NewGuid().ToString()); title = 'Inconnue' }) $updatedVersion)

    # Un produit choisit une option : trois protections s'activent.
    Invoke-Database "INSERT INTO commerce.product_selected_filter_options(product_id,option_id) VALUES('$productId'::uuid,'$firstOption'::uuid);" | Out-Null
    $removeUsed = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-filters/$filterId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[5] -Body (New-FilterBody $categoryId "Retrait protégé QA $suffix" @(@{ public_id = $secondOption; title = 'Lin lavé' }, @{ public_id = $thirdOption; title = 'Laine' }) $updatedVersion)
    $deleteUsed = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/store-filters/$filterId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[6] -Body (@{ version = $updatedVersion } | ConvertTo-Json -Compress)
    $categoryVersion = [long](Invoke-Database "SELECT administration_version FROM commerce.product_categories WHERE id='$categoryId'::uuid;" -Scalar)
    $categoryUsed = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/store-categories/$categoryId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[7] -Body (@{ version = $categoryVersion } | ConvertTo-Json -Compress)
    $withUsage = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-filters/$filterId" -Cookie $cookie

    # Le produit relâche l'option, tout redevient modifiable puis supprimable.
    Invoke-Database "DELETE FROM commerce.product_selected_filter_options WHERE product_id='$productId'::uuid;" | Out-Null
    $finalBody = New-FilterBody $categoryId "Matière finale QA $suffix" @(@{ public_id = $secondOption; title = 'Lin lavé' }, @{ public_id = $thirdOption; title = 'Laine' }) $updatedVersion
    $finalUpdate = Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/store-filters/$filterId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[8] -Body $finalBody
    $finalVersion = [long]$finalUpdate.Payload.data.filter.version
    $deleted = Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/admin/store-filters/$filterId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[9] -Body (@{ version = $finalVersion } | ConvertTo-Json -Compress)
    $deleteReplay = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/store-filters/$filterId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[9] -Body (@{ version = $finalVersion } | ConvertTo-Json -Compress)
    $missing = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-filters/$filterId" -Cookie $cookie

    # Journalisation sans titre d'option ni nom de catégorie.
    $journal = Invoke-Database @"
SELECT (SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type='store_filter')::text
    ||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='store_filter' AND aggregate_id='$filterId')::text
    ||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='store_filter' AND aggregate_id='$filterId'
        AND (payload::text ILIKE '%coton%' OR payload::text ILIKE '%lin%' OR payload::text ILIKE '%laine%' OR payload::text ILIKE '%matière%' OR payload::text ILIKE '%qa%' OR payload::text ILIKE '%category%'))::text;
"@ -Scalar
    $journalParts = $journal -split '\|'

    # Redirections de compatibilité, dont la route AJAX historique.
    $legacyList = Get-RedirectResult '/admin/store/filters'
    $legacyCreate = Get-RedirectResult '/admin/store/filters/create'
    $legacyEdit = Get-RedirectResult '/admin/store/filters/1/edit'
    $legacyDelete = Get-RedirectResult '/admin/store/filters/1/delete'
    $legacyByCategory = Get-RedirectResult '/admin/store/products/filters/get-by-category-id/1'

    $apiLive = (Invoke-WebRequest -UseBasicParsing "$ApiBaseUrl/health/live").StatusCode
    $webLive = (Invoke-WebRequest -UseBasicParsing "$WebBaseUrl/api/health").StatusCode

    $assertions = [ordered]@{
        source_catalog_is_exact_and_empty = $catalog.exact_counts -and $sourceExact -eq 5 -and [long]$sourceRows -eq 0
        migration_111_applied = $migrationVersion -ge 111
        anonymous_administration_rejected = $anonymous.Status -eq 401
        native_catalog_is_paginated = $initial.Status -eq 200 -and $null -ne $initial.Payload.meta.pagination
        next_admin_page_preserves_current_design = [int]$screen.StatusCode -eq 200 -and $screen.Content.Contains('Filtres boutique')
        creation_and_exact_replay_work = $created.Status -eq 201 -and $createdVersion -eq 1 -and [long]$created.Payload.data.filter.legacy_id -lt 0 -and @($created.Payload.data.filter.options).Count -eq 2 -and $createReplay.Status -eq 201 -and [bool]$createReplay.Payload.data.reused
        conflicting_replay_is_rejected = $conflict.Status -eq 409 -and [string]$conflict.Payload.error.code -eq 'idempotency_conflict'
        invalid_category_is_rejected = $invalidCategory.Status -eq 422 -and [string]$invalidCategory.Payload.error.code -eq 'invalid_category'
        search_detail_and_category_options_are_native = $filtered.Status -eq 200 -and @($filtered.Payload.data).Count -eq 1 -and [string]$detail.Payload.data.category_id -eq $categoryId -and @($categoryOptions.Payload.data | Where-Object public_id -eq $categoryId).Count -eq 1
        options_are_reordered_renamed_and_versioned = $updated.Status -eq 200 -and $updatedVersion -eq 2 -and [string]$updated.Payload.data.filter.options[0].public_id -eq $secondOption -and [string]$updated.Payload.data.filter.options[0].title -eq 'Lin lavé' -and @($updated.Payload.data.filter.options).Count -eq 3 -and $updateReplay.Status -eq 200 -and [bool]$updateReplay.Payload.data.reused
        stale_version_is_rejected = $stale.Status -eq 409 -and [string]$stale.Payload.error.code -eq 'version_conflict'
        foreign_option_is_rejected = $foreign.Status -eq 422 -and [string]$foreign.Payload.error.code -eq 'invalid_option'
        chosen_option_filter_and_category_are_protected = $removeUsed.Status -eq 409 -and [string]$removeUsed.Payload.error.code -eq 'filter_in_use' -and $deleteUsed.Status -eq 409 -and [string]$deleteUsed.Payload.error.code -eq 'filter_in_use' -and $categoryUsed.Status -eq 409 -and [string]$categoryUsed.Payload.error.code -eq 'category_in_use' -and [int]$withUsage.Payload.data.usage_count -eq 1
        cleanup_update_and_deletion_are_exact = $finalUpdate.Status -eq 200 -and $finalVersion -eq 3 -and @($finalUpdate.Payload.data.filter.options).Count -eq 2 -and $deleted.Status -eq 200 -and [string]$deleted.Payload.data.filter_id -eq $filterId -and $deleteReplay.Status -eq 200 -and [bool]$deleteReplay.Payload.data.reused -and $missing.Status -eq 404
        audit_and_safe_outbox_are_complete = [int]$journalParts[0] -eq 4 -and [int]$journalParts[1] -eq 4 -and [int]$journalParts[2] -eq 0
        legacy_routes_redirect_without_get_mutations = $legacyList.Status -eq 308 -and $legacyList.Location -eq "$WebBaseUrl/panel/admin/store-filters" -and $legacyCreate.Status -eq 308 -and $legacyCreate.Location -eq "$WebBaseUrl/panel/admin/store-filters?mode=create" -and $legacyEdit.Status -eq 308 -and $legacyEdit.Location -eq "$WebBaseUrl/panel/admin/store-filters?filter=1" -and $legacyDelete.Status -eq 308 -and $legacyDelete.Location -eq "$WebBaseUrl/panel/admin/store-filters?filter=1" -and $legacyByCategory.Status -eq 308 -and $legacyByCategory.Location -eq "$WebBaseUrl/panel/admin/store-filters?category=1"
        api_and_web_are_both_live = $apiLive -eq 200 -and $webLive -eq 200
    }

    $passed = -not ($assertions.Values -contains $false)
    $report = [ordered]@{
        schema_version = 1
        generated_at = (Get-Date).ToUniversalTime().ToString('o')
        passed = $passed
        evidence = @{
            migration_version = $migrationVersion
            source_tables = $sourceTables.Count
            source_rows = [long]$sourceRows
            filter_public_id = $filterId
            created_version = $createdVersion
            updated_version = $updatedVersion
            final_version = $finalVersion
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
    $cleanup = @("DELETE FROM commerce.product_selected_filter_options WHERE product_id='$productId'::uuid;")
    if ($filterId) {
        $cleanup += "DELETE FROM commerce.product_filters WHERE id='$filterId'::uuid;"
        $cleanup += "DELETE FROM platform.outbox_events WHERE aggregate_type='store_filter' AND aggregate_id='$filterId';"
    }
    $cleanup += "DELETE FROM commerce.products WHERE id='$productId'::uuid;"
    $cleanup += "DELETE FROM commerce.product_categories WHERE id='$categoryId'::uuid;"
    $cleanup += "DELETE FROM platform.outbox_events WHERE aggregate_type='store_category' AND aggregate_id='$categoryId';"
    $cleanup += "DELETE FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid;"
    $cleanup += "DELETE FROM platform.idempotency_keys WHERE owner_public_id='$adminId'::uuid;"
    $cleanup += "DELETE FROM identity.accounts WHERE id='$adminId'::uuid;"
    $cleanup += "DELETE FROM identity.roles WHERE id='$roleId'::uuid;"
    Invoke-Database ($cleanup -join ' ') | Out-Null
}
