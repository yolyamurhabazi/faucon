#requires -Version 7.0
<#
    Preuve de la tranche T3 d'admin/store : les spécifications boutique.

    Elle couvre les six routes du catalogue administrable. Les six routes de
    sélection par produit, autorisées par `admin_store_edit_product`, relèvent
    de l'administration des produits en T8 ; leurs tables existent déjà et
    servent ici de cible aux protections.
#>
param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/store-specification-administration-v3.json',
    [string]$Distribution = 'Ubuntu'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath

$adminId = [guid]::NewGuid().ToString()
$roleId = [guid]::NewGuid().ToString()
$sessionId = [guid]::NewGuid().ToString()
$firstCategory = [guid]::NewGuid().ToString()
$secondCategory = [guid]::NewGuid().ToString()
$productId = [guid]::NewGuid().ToString()
$selectedId = [guid]::NewGuid().ToString()
$keys = 1..24 | ForEach-Object { [guid]::NewGuid().ToString() }
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$suffix = $adminId.Substring(0, 8)
$specificationId = ''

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

function New-SpecificationBody {
    param([string]$InputType, [string]$Title, [array]$Categories, [array]$Values = @(), [long]$Version = 0)
    $body = [ordered]@{ input_type = $InputType; locale = 'fr'; title = $Title; categories = $Categories; multi_values = $Values }
    if ($Version -gt 0) { $body.version = $Version }
    $body | ConvertTo-Json -Depth 6 -Compress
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
$sourceTables = @(
    'product_specifications', 'product_specification_translations', 'product_specification_categories',
    'product_specification_multi_values', 'product_specification_multi_value_translations',
    'product_selected_specifications', 'product_selected_specification_translations', 'product_selected_specification_multi_values'
)
$sources = $sourceTables | ForEach-Object { $name = $_; $catalog.tables | Where-Object table -eq $name }
$sourceRows = ($sources | Measure-Object -Property row_count -Sum).Sum
$sourceExact = @($sources | Where-Object { [string]$_.row_count_kind -eq 'exact' }).Count

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified)
    VALUES('$adminId'::uuid,'store-specification-admin-$suffix@example.test','Administrateur Spécifications QA','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$adminId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator)
    VALUES('$roleId'::uuid,$legacyId,'qa_store_specifications_$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
    SELECT $legacyId-row_number() OVER(),'$roleId'::uuid,id,true FROM identity.permissions
    WHERE code IN ('admin_store_specifications','admin_store_specifications_create','admin_store_specifications_edit','admin_store_specifications_delete','admin_store_categories_delete');
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$adminId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at)
    VALUES('$sessionId'::uuid,'$adminId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO commerce.product_categories(id,slug,enabled,display_order,icon,created_by) VALUES
    ('$firstCategory'::uuid,'qa-spec-a-$suffix',true,1,'shopping-bag','$adminId'::uuid),
    ('$secondCategory'::uuid,'qa-spec-b-$suffix',true,2,'shopping-bag','$adminId'::uuid);
INSERT INTO commerce.product_category_translations(category_id,locale,title,subtitle) VALUES
    ('$firstCategory'::uuid,'fr','Rayon spec A $suffix','Sous-titre QA A'),
    ('$secondCategory'::uuid,'fr','Rayon spec B $suffix','Sous-titre QA B');
INSERT INTO commerce.products(id,creator_account_id,category_id,slug,product_type,status,currency,unlimited_inventory,created_at,updated_at)
    VALUES('$productId'::uuid,'$adminId'::uuid,'$firstCategory'::uuid,'qa-spec-product-$suffix','virtual','draft','EUR',true,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
"@ | Out-Null

    $migrationVersion = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)

    # Lectures et rendu serveur.
    $anonymous = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-specifications"
    $initial = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-specifications?page=1" -Cookie $cookie
    $screen = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/store-specifications" -Headers @{ Cookie = $cookie }

    # Refus structurels.
    $unknownType = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-specifications" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] -Body (New-SpecificationBody 'number' "Type inconnu $suffix" @($firstCategory))
    $noCategory = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-specifications" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[1] -Body (New-SpecificationBody 'textarea' "Sans catégorie $suffix" @())
    $multiWithoutValue = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-specifications" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[2] -Body (New-SpecificationBody 'multi_value' "Multi sans valeur $suffix" @($firstCategory))
    $textareaWithValues = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-specifications" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[3] -Body (New-SpecificationBody 'textarea' "Texte avec valeurs $suffix" @($firstCategory) @(@{ title = 'X' }))
    $ghostCategory = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-specifications" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[4] -Body (New-SpecificationBody 'textarea' "Catégorie absente $suffix" @([guid]::NewGuid().ToString()))

    # Création, rejeu exact, rejeu divergent.
    $createBody = New-SpecificationBody 'multi_value' "Taille QA $suffix" @($firstCategory, $secondCategory) @(@{ title = 'S' }, @{ title = 'M' }, @{ title = 'L' })
    $created = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/store-specifications" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[5] -Body $createBody
    $specificationId = [string]$created.Payload.data.specification.public_id
    $createdVersion = [long]$created.Payload.data.specification.version
    $firstValue = [string]$created.Payload.data.specification.multi_values[0].public_id
    $secondValue = [string]$created.Payload.data.specification.multi_values[1].public_id
    $thirdValue = [string]$created.Payload.data.specification.multi_values[2].public_id
    $createReplay = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-specifications" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[5] -Body $createBody
    $conflict = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-specifications" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[5] -Body (New-SpecificationBody 'textarea' "Autre $suffix" @($firstCategory))

    # Recherche, filtre de catégorie et de type, détail, options.
    $filtered = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-specifications?search=$suffix&category=$secondCategory&input_type=multi_value&page=1" -Cookie $cookie
    $wrongType = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-specifications?search=$suffix&input_type=textarea&page=1" -Cookie $cookie
    $detail = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-specifications/$specificationId" -Cookie $cookie
    $categoryOptions = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-specifications/category-options" -Cookie $cookie

    # Un produit renseigne la spécification et choisit la deuxième valeur.
    Invoke-Database @"
INSERT INTO commerce.product_selected_specifications(id,product_id,specification_id,input_type,allow_selection,enabled)
    VALUES('$selectedId'::uuid,'$productId'::uuid,'$specificationId'::uuid,'multi_value',true,true);
INSERT INTO commerce.product_selected_specification_multi_values(selected_specification_id,multi_value_id)
    VALUES('$selectedId'::uuid,'$secondValue'::uuid);
"@ | Out-Null

    # Réordonnancement, renommage et remplacement des catégories.
    $updatedBody = New-SpecificationBody 'multi_value' "Taille actualisée QA $suffix" @($secondCategory) @(
        @{ public_id = $secondValue; title = 'Medium' },
        @{ public_id = $firstValue; title = 'Small' },
        @{ public_id = $thirdValue; title = 'Large' }
    ) $createdVersion
    $updated = Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/store-specifications/$specificationId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[6] -Body $updatedBody
    $updatedVersion = [long]$updated.Payload.data.specification.version
    $updateReplay = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-specifications/$specificationId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[6] -Body $updatedBody
    $stale = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-specifications/$specificationId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[7] -Body (New-SpecificationBody 'multi_value' "Version périmée $suffix" @($secondCategory) @(@{ public_id = $firstValue; title = 'Small' }) $createdVersion)
    $foreign = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-specifications/$specificationId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[8] -Body (New-SpecificationBody 'multi_value' "Valeur étrangère $suffix" @($secondCategory) @(@{ public_id = ([guid]::NewGuid().ToString()); title = 'Inconnue' }) $updatedVersion)

    # Protections : valeur utilisée, spécification utilisée, catégorie rattachée, bascule de type.
    $removeUsed = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-specifications/$specificationId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[9] -Body (New-SpecificationBody 'multi_value' "Retrait protégé $suffix" @($secondCategory) @(@{ public_id = $firstValue; title = 'Small' }) $updatedVersion)
    $switchUsed = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-specifications/$specificationId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[10] -Body (New-SpecificationBody 'textarea' "Bascule protégée $suffix" @($secondCategory) @() $updatedVersion)
    $deleteUsed = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/store-specifications/$specificationId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[11] -Body (@{ version = $updatedVersion } | ConvertTo-Json -Compress)
    $categoryVersion = [long](Invoke-Database "SELECT administration_version FROM commerce.product_categories WHERE id='$secondCategory'::uuid;" -Scalar)
    $categoryUsed = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/store-categories/$secondCategory" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[12] -Body (@{ version = $categoryVersion } | ConvertTo-Json -Compress)
    $withUsage = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-specifications/$specificationId" -Cookie $cookie

    # Le produit relâche tout : la bascule en texte libre redevient possible.
    Invoke-Database "DELETE FROM commerce.product_selected_specifications WHERE id='$selectedId'::uuid;" | Out-Null
    $finalBody = New-SpecificationBody 'textarea' "Taille finale QA $suffix" @($secondCategory) @() $updatedVersion
    $finalUpdate = Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/store-specifications/$specificationId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[13] -Body $finalBody
    $finalVersion = [long]$finalUpdate.Payload.data.specification.version
    $deleted = Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/admin/store-specifications/$specificationId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[14] -Body (@{ version = $finalVersion } | ConvertTo-Json -Compress)
    $deleteReplay = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/store-specifications/$specificationId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[14] -Body (@{ version = $finalVersion } | ConvertTo-Json -Compress)
    $missing = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-specifications/$specificationId" -Cookie $cookie

    # Journalisation sans titre, sans nom de catégorie, sans valeur.
    $journal = Invoke-Database @"
SELECT (SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type='store_specification')::text
    ||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='store_specification' AND aggregate_id='$specificationId')::text
    ||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='store_specification' AND aggregate_id='$specificationId'
        AND (payload::text ILIKE '%taille%' OR payload::text ILIKE '%medium%' OR payload::text ILIKE '%small%' OR payload::text ILIKE '%large%' OR payload::text ILIKE '%qa%' OR payload::text ILIKE '%rayon%'))::text;
"@ -Scalar
    $journalParts = $journal -split '\|'

    # Redirections de compatibilité.
    $legacyList = Get-RedirectResult '/admin/store/specifications'
    $legacyCreate = Get-RedirectResult '/admin/store/specifications/create'
    $legacyEdit = Get-RedirectResult '/admin/store/specifications/1/edit'
    $legacyDelete = Get-RedirectResult '/admin/store/specifications/1/delete'
    $legacyByCategory = Get-RedirectResult '/admin/store/products/specifications/get-by-category-id/1'

    $apiLive = (Invoke-WebRequest -UseBasicParsing "$ApiBaseUrl/health/live").StatusCode
    $webLive = (Invoke-WebRequest -UseBasicParsing "$WebBaseUrl/api/health").StatusCode

    $assertions = [ordered]@{
        source_catalog_is_exact_and_empty = $catalog.exact_counts -and $sourceExact -eq 8 -and [long]$sourceRows -eq 0
        migration_112_applied = $migrationVersion -ge 112
        anonymous_administration_rejected = $anonymous.Status -eq 401
        native_catalog_is_paginated = $initial.Status -eq 200 -and $null -ne $initial.Payload.meta.pagination
        next_admin_page_preserves_current_design = [int]$screen.StatusCode -eq 200 -and $screen.Content.Contains('Spécifications boutique') -and $screen.Content.Contains('FICHES TECHNIQUES BOUTIQUE')
        structural_rejections_are_exhaustive = $unknownType.Status -eq 422 -and $noCategory.Status -eq 422 -and $multiWithoutValue.Status -eq 422 -and $textareaWithValues.Status -eq 422 -and $ghostCategory.Status -eq 422 -and [string]$ghostCategory.Payload.error.code -eq 'invalid_category'
        creation_and_exact_replay_work = $created.Status -eq 201 -and $createdVersion -eq 1 -and [long]$created.Payload.data.specification.legacy_id -lt 0 -and [int]$created.Payload.data.specification.category_count -eq 2 -and @($created.Payload.data.specification.multi_values).Count -eq 3 -and $createReplay.Status -eq 201 -and [bool]$createReplay.Payload.data.reused
        conflicting_replay_is_rejected = $conflict.Status -eq 409 -and [string]$conflict.Payload.error.code -eq 'idempotency_conflict'
        search_category_and_type_filters_are_native = $filtered.Status -eq 200 -and @($filtered.Payload.data).Count -eq 1 -and $wrongType.Status -eq 200 -and @($wrongType.Payload.data).Count -eq 0 -and [string]$detail.Payload.data.public_id -eq $specificationId -and @($categoryOptions.Payload.data | Where-Object public_id -eq $firstCategory).Count -eq 1
        values_and_categories_are_replaced_and_versioned = $updated.Status -eq 200 -and $updatedVersion -eq 2 -and [int]$updated.Payload.data.specification.category_count -eq 1 -and [string]$updated.Payload.data.specification.multi_values[0].public_id -eq $secondValue -and [string]$updated.Payload.data.specification.multi_values[0].title -eq 'Medium' -and $updateReplay.Status -eq 200 -and [bool]$updateReplay.Payload.data.reused
        stale_version_is_rejected = $stale.Status -eq 409 -and [string]$stale.Payload.error.code -eq 'version_conflict'
        foreign_value_is_rejected = $foreign.Status -eq 422 -and [string]$foreign.Payload.error.code -eq 'invalid_multi_value'
        used_value_specification_and_category_are_protected = $removeUsed.Status -eq 409 -and [string]$removeUsed.Payload.error.code -eq 'specification_in_use' -and $deleteUsed.Status -eq 409 -and [string]$deleteUsed.Payload.error.code -eq 'specification_in_use' -and $categoryUsed.Status -eq 409 -and [string]$categoryUsed.Payload.error.code -eq 'category_in_use' -and [int]$withUsage.Payload.data.usage_count -eq 1
        input_type_switch_is_refused_while_used = $switchUsed.Status -eq 409 -and [string]$switchUsed.Payload.error.code -eq 'input_type_mismatch'
        switch_to_textarea_drops_values_once_free = $finalUpdate.Status -eq 200 -and $finalVersion -eq 3 -and [string]$finalUpdate.Payload.data.specification.input_type -eq 'textarea' -and [int]$finalUpdate.Payload.data.specification.multi_value_count -eq 0
        deletion_and_replay_are_exact = $deleted.Status -eq 200 -and [string]$deleted.Payload.data.specification_id -eq $specificationId -and $deleteReplay.Status -eq 200 -and [bool]$deleteReplay.Payload.data.reused -and $missing.Status -eq 404
        audit_and_safe_outbox_are_complete = [int]$journalParts[0] -eq 4 -and [int]$journalParts[1] -eq 4 -and [int]$journalParts[2] -eq 0
        legacy_routes_redirect_without_get_mutations = $legacyList.Status -eq 308 -and $legacyList.Location -eq "$WebBaseUrl/panel/admin/store-specifications" -and $legacyCreate.Status -eq 308 -and $legacyCreate.Location -eq "$WebBaseUrl/panel/admin/store-specifications?mode=create" -and $legacyEdit.Status -eq 308 -and $legacyEdit.Location -eq "$WebBaseUrl/panel/admin/store-specifications?specification=1" -and $legacyDelete.Status -eq 308 -and $legacyDelete.Location -eq "$WebBaseUrl/panel/admin/store-specifications?specification=1" -and $legacyByCategory.Status -eq 308 -and $legacyByCategory.Location -eq "$WebBaseUrl/panel/admin/store-specifications?category=1"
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
            specification_public_id = $specificationId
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
    $cleanup = @("DELETE FROM commerce.product_selected_specifications WHERE product_id='$productId'::uuid;")
    if ($specificationId) {
        $cleanup += "DELETE FROM commerce.product_specifications WHERE id='$specificationId'::uuid;"
        $cleanup += "DELETE FROM platform.outbox_events WHERE aggregate_type='store_specification' AND aggregate_id='$specificationId';"
    }
    $cleanup += "DELETE FROM commerce.products WHERE id='$productId'::uuid;"
    $cleanup += "DELETE FROM commerce.product_categories WHERE id IN ('$firstCategory'::uuid,'$secondCategory'::uuid);"
    $cleanup += "DELETE FROM platform.outbox_events WHERE aggregate_type='store_category' AND aggregate_id IN ('$firstCategory','$secondCategory');"
    $cleanup += "DELETE FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid;"
    $cleanup += "DELETE FROM platform.idempotency_keys WHERE owner_public_id='$adminId'::uuid;"
    $cleanup += "DELETE FROM identity.accounts WHERE id='$adminId'::uuid;"
    $cleanup += "DELETE FROM identity.roles WHERE id='$roleId'::uuid;"
    Invoke-Database ($cleanup -join ' ') | Out-Null
}
