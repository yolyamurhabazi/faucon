#requires -Version 7.0
<#
    Preuve de la tranche T6 d'admin/store : la modération des avis produits.

    L'invariant central n'existait pas dans Laravel : la note et le nombre
    d'avis affichés en vitrine suivent la modération. Laravel les laissait
    figés, de sorte qu'un avis retiré continuait de compter.
#>
param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/store-review-administration-v3.json',
    [string]$Distribution = 'Ubuntu'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath

$adminId = [guid]::NewGuid().ToString()
$authorId = [guid]::NewGuid().ToString()
$roleId = [guid]::NewGuid().ToString()
$sessionId = [guid]::NewGuid().ToString()
$categoryId = [guid]::NewGuid().ToString()
$productId = [guid]::NewGuid().ToString()
$reviewId = [guid]::NewGuid().ToString()
$keys = 1..16 | ForEach-Object { [guid]::NewGuid().ToString() }
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$suffix = $adminId.Substring(0, 8)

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
    # Une réponse non JSON est légitime ici : un 405 de Go rend du texte brut.
    $payload = $null
    if ($raw) { try { $payload = $raw | ConvertFrom-Json } catch { $payload = $null } }
    [pscustomobject]@{ Status = $status; Payload = $payload; Raw = $raw }
}

function Get-ProductAggregates {
    $raw = Invoke-Database "SELECT rating::text||'|'||review_count::text FROM commerce.products WHERE id='$productId'::uuid;" -Scalar
    $parts = $raw -split '\|'
    [pscustomobject]@{ Rating = [double]$parts[0]; Count = [int]$parts[1] }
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
$source = $catalog.tables | Where-Object table -eq 'product_reviews'

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
    ('$adminId'::uuid,'store-review-admin-$suffix@example.test','Modérateur Avis QA','active',true),
    ('$authorId'::uuid,'store-review-author-$suffix@example.test','Acheteur QA','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$adminId'::uuid,1),('$authorId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,$legacyId,'qa_store_reviews_$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
    SELECT $legacyId-row_number() OVER(),'$roleId'::uuid,id,true FROM identity.permissions
    WHERE code IN ('admin_store_products_reviews','admin_store_products_reviews_detail_show','admin_store_products_reviews_status_toggle','admin_store_products_reviews_delete');
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$adminId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at)
    VALUES('$sessionId'::uuid,'$adminId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO commerce.product_categories(id,slug,enabled,display_order,icon,created_by)
    VALUES('$categoryId'::uuid,'qa-review-category-$suffix',true,1,'shopping-bag','$adminId'::uuid);
INSERT INTO commerce.product_category_translations(category_id,locale,title,subtitle)
    VALUES('$categoryId'::uuid,'fr','Rayon avis QA $suffix','Sous-titre QA');
INSERT INTO commerce.products(id,creator_account_id,category_id,slug,product_type,status,currency,unlimited_inventory,published_at,created_at,updated_at)
    VALUES('$productId'::uuid,'$adminId'::uuid,'$categoryId'::uuid,'qa-review-product-$suffix','virtual','active','EUR',true,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
"@ | Out-Null

    $migrationVersion = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)

    # L'avis est écrit par l'acheteur, jamais par l'administration.
    Invoke-Database @"
INSERT INTO commerce.product_reviews(id,product_id,author_account_id,product_quality,purchase_worth,delivery_quality,seller_quality,rating,body,status)
    VALUES('$reviewId'::uuid,'$productId'::uuid,'$authorId'::uuid,5,4,5,4,4.50,'Très bon produit QA $suffix','pending');
"@ | Out-Null
    $beforePublication = Get-ProductAggregates

    # Lectures et rendu serveur.
    $anonymous = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-reviews"
    $initial = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-reviews?page=1" -Cookie $cookie
    $screen = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/store-reviews" -Headers @{ Cookie = $cookie }
    $detail = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-reviews/$reviewId" -Cookie $cookie

    # L'administration ne rédige pas : aucune création n'est exposée.
    $authoring = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-reviews" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] -Body '{"body":"interdit"}'

    # Publication.
    $publishKey = $keys[1]
    $published = Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/store-reviews/$reviewId/status" -Cookie $cookie -Csrf $csrf.Raw -Key $publishKey -Body (@{ version = 1; status = 'active' } | ConvertTo-Json -Compress)
    $afterPublication = Get-ProductAggregates
    $publishReplay = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-reviews/$reviewId/status" -Cookie $cookie -Csrf $csrf.Raw -Key $publishKey -Body (@{ version = 1; status = 'active' } | ConvertTo-Json -Compress)
    $conflict = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-reviews/$reviewId/status" -Cookie $cookie -Csrf $csrf.Raw -Key $publishKey -Body (@{ version = 1; status = 'pending' } | ConvertTo-Json -Compress)
    $stale = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-reviews/$reviewId/status" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[2] -Body (@{ version = 1; status = 'pending' } | ConvertTo-Json -Compress)
    $invalidStatus = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-reviews/$reviewId/status" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[3] -Body (@{ version = 2; status = 'deleted' } | ConvertTo-Json -Compress)

    # Filtres.
    $publishedOnly = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-reviews?status=active&page=1" -Cookie $cookie
    $pendingOnly = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-reviews?status=pending&search=$suffix&page=1" -Cookie $cookie
    $outOfRange = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-reviews?to=2000-01-01&search=$suffix&page=1" -Cookie $cookie
    $badDate = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-reviews?from=hier&page=1" -Cookie $cookie

    # Retrait.
    $withdrawn = Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/store-reviews/$reviewId/status" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[4] -Body (@{ version = 2; status = 'pending' } | ConvertTo-Json -Compress)
    $afterWithdrawal = Get-ProductAggregates

    # Suppression et rejeu.
    $deleteKey = $keys[5]
    $deleted = Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/admin/store-reviews/$reviewId" -Cookie $cookie -Csrf $csrf.Raw -Key $deleteKey -Body (@{ version = 3 } | ConvertTo-Json -Compress)
    $deleteReplay = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/store-reviews/$reviewId" -Cookie $cookie -Csrf $csrf.Raw -Key $deleteKey -Body (@{ version = 3 } | ConvertTo-Json -Compress)
    $missing = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-reviews/$reviewId" -Cookie $cookie
    $afterDeletion = Get-ProductAggregates

    # Journalisation sans texte d'avis ni nom d'auteur.
    $journal = Invoke-Database @"
SELECT (SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type='store_review')::text
    ||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='store_review' AND aggregate_id='$reviewId')::text
    ||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='store_review' AND aggregate_id='$reviewId'
        AND (payload::text ILIKE '%bon produit%' OR payload::text ILIKE '%acheteur%' OR payload::text ILIKE '%qa%'))::text;
"@ -Scalar
    $journalParts = $journal -split '\|'

    # Redirections de compatibilité, sans reproduire les mutations GET.
    $legacyList = Get-RedirectResult '/admin/store/reviews'
    $legacyToggle = Get-RedirectResult '/admin/store/reviews/1/toggleStatus'
    $legacyReply = Get-RedirectResult '/admin/store/reviews/1/reply'
    $legacyDelete = Get-RedirectResult '/admin/store/reviews/1/delete'

    $apiLive = (Invoke-WebRequest -UseBasicParsing "$ApiBaseUrl/health/live").StatusCode
    $webLive = (Invoke-WebRequest -UseBasicParsing "$WebBaseUrl/api/health").StatusCode

    $assertions = [ordered]@{
        source_catalog_is_exact_and_empty = $catalog.exact_counts -and [string]$source.row_count_kind -eq 'exact' -and [long]$source.row_count -eq 0
        migration_113_applied = $migrationVersion -ge 113
        anonymous_administration_rejected = $anonymous.Status -eq 401
        native_catalog_is_paginated_with_summary = $initial.Status -eq 200 -and $null -ne $initial.Payload.meta.pagination -and $null -ne $initial.Payload.meta.summary -and [int]$initial.Payload.meta.summary.total -ge 1
        next_admin_page_preserves_current_design = [int]$screen.StatusCode -eq 200 -and $screen.Content.Contains('Avis produits') -and $screen.Content.Contains('MODÉRATION DES AVIS')
        detail_exposes_the_four_detail_ratings = $detail.Status -eq 200 -and [int]$detail.Payload.data.product_quality -eq 5 -and [int]$detail.Payload.data.purchase_worth -eq 4 -and [int]$detail.Payload.data.delivery_quality -eq 5 -and [int]$detail.Payload.data.seller_quality -eq 4 -and [double]$detail.Payload.data.rating -eq 4.5
        administration_never_authors_a_review = $authoring.Status -eq 405
        pending_review_is_absent_from_product_aggregates = $beforePublication.Rating -eq 0 -and $beforePublication.Count -eq 0
        publication_refreshes_product_aggregates = $published.Status -eq 200 -and [string]$published.Payload.data.review.status -eq 'active' -and [long]$published.Payload.data.review.version -eq 2 -and $afterPublication.Rating -eq 4.5 -and $afterPublication.Count -eq 1
        moderation_replay_is_exact = $publishReplay.Status -eq 200 -and [bool]$publishReplay.Payload.data.reused -and [long]$publishReplay.Payload.data.review.version -eq 2
        conflicting_replay_is_rejected = $conflict.Status -eq 409 -and [string]$conflict.Payload.error.code -eq 'idempotency_conflict'
        stale_version_is_rejected = $stale.Status -eq 409 -and [string]$stale.Payload.error.code -eq 'version_conflict'
        invalid_status_is_rejected = $invalidStatus.Status -eq 422 -and [string]$invalidStatus.Payload.error.code -eq 'validation_failed'
        filters_are_native = $publishedOnly.Status -eq 200 -and @($publishedOnly.Payload.data | Where-Object public_id -eq $reviewId).Count -eq 1 -and $pendingOnly.Status -eq 200 -and @($pendingOnly.Payload.data).Count -eq 0 -and $outOfRange.Status -eq 200 -and @($outOfRange.Payload.data).Count -eq 0 -and $badDate.Status -eq 422
        withdrawal_refreshes_product_aggregates = $withdrawn.Status -eq 200 -and [string]$withdrawn.Payload.data.review.status -eq 'pending' -and $afterWithdrawal.Rating -eq 0 -and $afterWithdrawal.Count -eq 0
        deletion_and_replay_are_exact = $deleted.Status -eq 200 -and [string]$deleted.Payload.data.review_id -eq $reviewId -and [string]$deleted.Payload.data.product_id -eq $productId -and $deleteReplay.Status -eq 200 -and [bool]$deleteReplay.Payload.data.reused -and $missing.Status -eq 404 -and $afterDeletion.Rating -eq 0 -and $afterDeletion.Count -eq 0
        audit_and_safe_outbox_are_complete = [int]$journalParts[0] -eq 3 -and [int]$journalParts[1] -eq 3 -and [int]$journalParts[2] -eq 0
        legacy_routes_redirect_without_get_mutations = $legacyList.Status -eq 308 -and $legacyList.Location -eq "$WebBaseUrl/panel/admin/store-reviews" -and $legacyToggle.Status -eq 308 -and $legacyToggle.Location -eq "$WebBaseUrl/panel/admin/store-reviews?review=1" -and $legacyReply.Status -eq 308 -and $legacyReply.Location -eq "$WebBaseUrl/panel/admin/store-reviews?review=1" -and $legacyDelete.Status -eq 308 -and $legacyDelete.Location -eq "$WebBaseUrl/panel/admin/store-reviews?review=1"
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
            review_public_id = $reviewId
            rating_after_publication = $afterPublication.Rating
            count_after_publication = $afterPublication.Count
            rating_after_withdrawal = $afterWithdrawal.Rating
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
    $cleanup = @(
        "DELETE FROM commerce.product_reviews WHERE id='$reviewId'::uuid;",
        "DELETE FROM commerce.products WHERE id='$productId'::uuid;",
        "DELETE FROM commerce.product_categories WHERE id='$categoryId'::uuid;",
        "DELETE FROM platform.outbox_events WHERE (aggregate_type='store_review' AND aggregate_id='$reviewId') OR (aggregate_type='store_category' AND aggregate_id='$categoryId');",
        "DELETE FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid;",
        "DELETE FROM platform.idempotency_keys WHERE owner_public_id='$adminId'::uuid;",
        "DELETE FROM identity.accounts WHERE id IN ('$adminId'::uuid,'$authorId'::uuid);",
        "DELETE FROM identity.roles WHERE id='$roleId'::uuid;"
    )
    Invoke-Database ($cleanup -join ' ') | Out-Null
}
