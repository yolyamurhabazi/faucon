#requires -Version 7.0
<#
    Preuve de la tranche T7 d'admin/store : les remises produits.

    Deux défauts de la source sont corrigés et prouvés ici.

    Le premier est financier : Laravel ne vérifiait « une seule remise active
    par produit » qu'à la création, jamais à la mise à jour, de sorte que deux
    remises actives pouvaient se chevaucher et que la vitrine en appliquait une
    au hasard. La cible rend l'invariant déclaratif par une contrainte
    d'exclusion, donc respecté à la création comme à la modification.

    Le second est une autorisation : la mise à jour était gardée par
    `admin_store_discounts_create`, et le formulaire d'édition par
    `admin_product_discount_edit`, une permission d'un autre domaine, alors
    que `admin_store_discounts_edit` existe. Un compte qui ne pouvait que
    créer pouvait donc modifier n'importe quelle remise.
#>
param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/store-discount-administration-v3.json',
    [string]$Distribution = 'Ubuntu'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath

$adminId = [guid]::NewGuid().ToString()
$creatorId = [guid]::NewGuid().ToString()
$strangerId = [guid]::NewGuid().ToString()
$sellerId = [guid]::NewGuid().ToString()
$buyerId = [guid]::NewGuid().ToString()
$roleId = [guid]::NewGuid().ToString()
$creatorRoleId = [guid]::NewGuid().ToString()
$strangerRoleId = [guid]::NewGuid().ToString()
$sessionId = [guid]::NewGuid().ToString()
$creatorSessionId = [guid]::NewGuid().ToString()
$strangerSessionId = [guid]::NewGuid().ToString()
$categoryId = [guid]::NewGuid().ToString()
$productId = [guid]::NewGuid().ToString()
$otherProductId = [guid]::NewGuid().ToString()
$orderId = [guid]::NewGuid().ToString()
$orderItemId = [guid]::NewGuid().ToString()
$keys = 1..20 | ForEach-Object { [guid]::NewGuid().ToString() }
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

function Get-RedirectResult {
    param([string]$Path)
    $raw = (& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl$Path" | Out-String).Trim()
    $parts = $raw -split '\|', 2
    [pscustomobject]@{ Status = [int]$parts[0]; Location = [string]$parts[1] }
}

function New-DiscountBody {
    param([string]$Product, [int]$Percent, [string]$Status, [string]$Starts, [string]$Ends, [object]$Cap = $null, [string]$Name = '', [object]$Version = $null)
    $body = [ordered]@{ product_id = $Product; percent = $Percent; status = $Status; starts_at = $Starts; ends_at = $Ends }
    if ($Name) { $body.name = $Name }
    if ($null -ne $Cap) { $body.usage_cap = $Cap }
    if ($null -ne $Version) { $body.version = $Version }
    $body | ConvertTo-Json -Compress
}

$session = New-SessionSecret
$csrf = New-SessionSecret
$cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"
$creatorSession = New-SessionSecret
$creatorCsrf = New-SessionSecret
$creatorCookie = "lms_session_v3=$($creatorSession.Raw); lms_csrf_v3=$($creatorCsrf.Raw)"
$strangerSession = New-SessionSecret
$strangerCsrf = New-SessionSecret
$strangerCookie = "lms_session_v3=$($strangerSession.Raw); lms_csrf_v3=$($strangerCsrf.Raw)"

$catalog = Get-Content -Raw (Join-Path $root 'docs/migration-v3/data-catalog.mysql.json') | ConvertFrom-Json
$source = $catalog.tables | Where-Object table -eq 'product_discounts'

$now = [DateTimeOffset]::UtcNow
$instant = { param([double]$Hours) $now.AddHours($Hours).ToString('yyyy-MM-ddTHH:mm:ssZ') }

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
    ('$adminId'::uuid,'store-discount-admin-$suffix@example.test','Administrateur Remises QA','active',true),
    ('$creatorId'::uuid,'store-discount-creator-$suffix@example.test','Createur Remises QA','active',true),
    ('$strangerId'::uuid,'store-discount-stranger-$suffix@example.test','Curieux Remises QA','active',true),
    ('$sellerId'::uuid,'store-discount-seller-$suffix@example.test','Vendeur Remises QA','active',true),
    ('$buyerId'::uuid,'store-discount-buyer-$suffix@example.test','Acheteur Remises QA','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES
    ('$adminId'::uuid,1),('$creatorId'::uuid,1),('$strangerId'::uuid,1),('$sellerId'::uuid,1),('$buyerId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES
    ('$roleId'::uuid,$legacyId,'qa_store_discounts_$suffix',false),
    ('$creatorRoleId'::uuid,$($legacyId - 1),'qa_store_discounts_creator_$suffix',false),
    ('$strangerRoleId'::uuid,$($legacyId - 2),'qa_store_discounts_stranger_$suffix',false);
-- Le rôle complet porte les quatre permissions de la tranche.
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
    SELECT $($legacyId - 100)-row_number() OVER(),'$roleId'::uuid,id,true FROM identity.permissions
    WHERE code IN ('admin_store_discounts','admin_store_discounts_create','admin_store_discounts_edit','admin_store_discounts_delete');
-- Le rôle restreint ne porte que la lecture et la création : c'est lui qui
-- pouvait tout modifier sous Laravel.
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
    SELECT $($legacyId - 200)-row_number() OVER(),'$creatorRoleId'::uuid,id,true FROM identity.permissions
    WHERE code IN ('admin_store_discounts','admin_store_discounts_create');
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES
    ('$adminId'::uuid,'$roleId'::uuid,true),
    ('$creatorId'::uuid,'$creatorRoleId'::uuid,true),
    ('$strangerId'::uuid,'$strangerRoleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
    ('$sessionId'::uuid,'$adminId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
    ('$creatorSessionId'::uuid,'$creatorId'::uuid,decode('$($creatorSession.Hash)','hex'),decode('$($creatorCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
    ('$strangerSessionId'::uuid,'$strangerId'::uuid,decode('$($strangerSession.Hash)','hex'),decode('$($strangerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO commerce.product_categories(id,slug,enabled,display_order,icon,created_by)
    VALUES('$categoryId'::uuid,'qa-discount-category-$suffix',true,1,'shopping-bag','$adminId'::uuid);
INSERT INTO commerce.product_category_translations(category_id,locale,title,subtitle)
    VALUES('$categoryId'::uuid,'fr','Rayon remises QA $suffix','Sous-titre QA');
INSERT INTO commerce.products(id,creator_account_id,category_id,slug,product_type,status,currency,price_minor,unlimited_inventory,published_at,created_at,updated_at) VALUES
    ('$productId'::uuid,'$sellerId'::uuid,'$categoryId'::uuid,'qa-discount-product-$suffix','virtual','active','EUR',10000,true,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
    ('$otherProductId'::uuid,'$sellerId'::uuid,'$categoryId'::uuid,'qa-discount-other-$suffix','virtual','active','EUR',4999,true,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO commerce.product_translations(product_id,locale,title) VALUES
    ('$productId'::uuid,'fr','Produit remise QA $suffix'),
    ('$otherProductId'::uuid,'fr','Autre produit remise QA $suffix');
"@ | Out-Null

    $migrationVersion = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)
    $exclusion = (Invoke-Database "SELECT count(*)::text FROM pg_constraint WHERE conname='commerce_product_discount_no_active_overlap' AND contype='x';" -Scalar)

    # Lectures refusées.
    $anonymous = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-discounts"
    $forbidden = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-discounts" -Cookie $strangerCookie

    # Création d'une remise active en cours.
    $created = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/store-discounts" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] `
        -Body (New-DiscountBody -Product $productId -Percent 25 -Status 'active' -Starts (& $instant -1) -Ends (& $instant 24) -Cap 5 -Name "Soldes QA $suffix")
    $discountId = [string]$created.Payload.data.discount.public_id

    # Le chevauchement actif est refusé à la création.
    $overlap = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-discounts" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[1] `
        -Body (New-DiscountBody -Product $productId -Percent 40 -Status 'active' -Starts (& $instant 2) -Ends (& $instant 48))

    # Inactive, il est permis : la règle ne porte que sur les remises actives.
    $inactive = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-discounts" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[2] `
        -Body (New-DiscountBody -Product $productId -Percent 40 -Status 'inactive' -Starts (& $instant 2) -Ends (& $instant 48))
    $inactiveId = [string]$inactive.Payload.data.discount.public_id

    # L'activer ferait deux remises actives chevauchantes : refusé aussi à la
    # mise à jour. C'est exactement ce que Laravel laissait passer.
    $activateOverlap = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-discounts/$inactiveId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[3] `
        -Body (New-DiscountBody -Product $productId -Percent 40 -Status 'active' -Starts (& $instant 2) -Ends (& $instant 48) -Version 1)

    # Déplacée après la première, elle devient activable.
    $moved = Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/store-discounts/$inactiveId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[4] `
        -Body (New-DiscountBody -Product $productId -Percent 40 -Status 'active' -Starts (& $instant 25) -Ends (& $instant 48) -Version 1)

    # Séparation des permissions : le rôle qui ne peut que créer ne modifie
    # plus rien, et ne supprime rien.
    $creatorCreates = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-discounts" -Cookie $creatorCookie -Csrf $creatorCsrf.Raw -Key $keys[5] `
        -Body (New-DiscountBody -Product $otherProductId -Percent 5 -Status 'inactive' -Starts (& $instant 100) -Ends (& $instant 120))
    $creatorUpdates = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-discounts/$discountId" -Cookie $creatorCookie -Csrf $creatorCsrf.Raw -Key $keys[6] `
        -Body (New-DiscountBody -Product $productId -Percent 90 -Status 'active' -Starts (& $instant -1) -Ends (& $instant 24) -Version 1)
    $creatorDeletes = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/store-discounts/$discountId" -Cookie $creatorCookie -Csrf $creatorCsrf.Raw -Key $keys[7] `
        -Body (@{ version = 1 } | ConvertTo-Json -Compress)
    $creatorReads = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-discounts/$discountId" -Cookie $creatorCookie

    # Rejeu exact, puis conflit sur la même clé avec un autre corps.
    $replayKey = $keys[8]
    $firstOther = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-discounts" -Cookie $cookie -Csrf $csrf.Raw -Key $replayKey `
        -Body (New-DiscountBody -Product $otherProductId -Percent 15 -Status 'active' -Starts (& $instant 1) -Ends (& $instant 2))
    $replayOther = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-discounts" -Cookie $cookie -Csrf $csrf.Raw -Key $replayKey `
        -Body (New-DiscountBody -Product $otherProductId -Percent 15 -Status 'active' -Starts (& $instant 1) -Ends (& $instant 2))
    $replayConflict = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-discounts" -Cookie $cookie -Csrf $csrf.Raw -Key $replayKey `
        -Body (New-DiscountBody -Product $otherProductId -Percent 16 -Status 'active' -Starts (& $instant 1) -Ends (& $instant 2))
    $otherId = [string]$firstOther.Payload.data.discount.public_id

    # Version périmée.
    $stale = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-discounts/$inactiveId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[9] `
        -Body (New-DiscountBody -Product $productId -Percent 30 -Status 'inactive' -Starts (& $instant 25) -Ends (& $instant 48) -Version 1)

    # Entrées invalides.
    $zeroPercent = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-discounts" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[10] `
        -Body (New-DiscountBody -Product $productId -Percent 0 -Status 'inactive' -Starts (& $instant 200) -Ends (& $instant 220))
    $overPercent = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-discounts" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[11] `
        -Body (New-DiscountBody -Product $productId -Percent 101 -Status 'inactive' -Starts (& $instant 200) -Ends (& $instant 220))
    $invertedWindow = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-discounts" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[12] `
        -Body (New-DiscountBody -Product $productId -Percent 10 -Status 'inactive' -Starts (& $instant 220) -Ends (& $instant 200))
    # Une date sans fuseau est refusée : Laravel devinait celui de la plateforme.
    $naiveDate = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-discounts" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[13] `
        -Body '{"product_id":"' + $productId + '","percent":10,"status":"inactive","starts_at":"2027-01-01 10:00:00","ends_at":"2027-01-02 10:00:00"}'
    $unknownProduct = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-discounts" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[14] `
        -Body (New-DiscountBody -Product ([guid]::NewGuid().ToString()) -Percent 10 -Status 'inactive' -Starts (& $instant 200) -Ends (& $instant 220))

    # Le plafond est compté sur les ventes non remboursées.
    $beforeRedemption = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-discounts/$discountId" -Cookie $cookie
    Invoke-Database @"
INSERT INTO commerce.orders(id,account_id,status,currency,subtotal_minor,total_minor,cart_fingerprint,expires_at,paid_at)
    VALUES('$orderId'::uuid,'$buyerId'::uuid,'paid','EUR',7500,7500,'qa-discount-$suffix',CURRENT_TIMESTAMP+INTERVAL '1 day',CURRENT_TIMESTAMP);
INSERT INTO commerce.order_items(id,order_id,item_kind,product_id,product_type_snapshot,seller_account_id,title_snapshot,quantity,unit_price_minor,subtotal_minor,total_minor,product_discount_id)
    VALUES('$orderItemId'::uuid,'$orderId'::uuid,'product','$productId'::uuid,'virtual','$sellerId'::uuid,'Produit QA',1,7500,7500,7500,'$discountId'::uuid);
INSERT INTO commerce.sales(buyer_account_id,seller_account_id,product_id,product_type_snapshot,item_kind,payment_method,status,currency,amount_minor,discount_minor,tax_minor,commission_minor,total_minor,seller_net_minor,sold_at,order_id,order_item_id)
    VALUES('$buyerId'::uuid,'$sellerId'::uuid,'$productId'::uuid,'virtual','product','offline','active','EUR',10000,2500,0,0,7500,7500,CURRENT_TIMESTAMP,'$orderId'::uuid,'$orderItemId'::uuid);
"@ | Out-Null
    $afterRedemption = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-discounts/$discountId" -Cookie $cookie

    # Une remise consommée ne se supprime plus.
    $deleteConsumed = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/store-discounts/$discountId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[15] `
        -Body (@{ version = [int]$afterRedemption.Payload.data.version } | ConvertTo-Json -Compress)

    # Une remise jamais consommée se supprime, et le rejeu est exact.
    $deleteKey = $keys[16]
    $deleted = Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/admin/store-discounts/$otherId" -Cookie $cookie -Csrf $csrf.Raw -Key $deleteKey `
        -Body (@{ version = 1 } | ConvertTo-Json -Compress)
    $deleteReplay = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/store-discounts/$otherId" -Cookie $cookie -Csrf $csrf.Raw -Key $deleteKey `
        -Body (@{ version = 1 } | ConvertTo-Json -Compress)
    $missing = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-discounts/$otherId" -Cookie $cookie

    # Filtres, tri et synthèse.
    $listing = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-discounts?search=$suffix&page=1" -Cookie $cookie
    $byStatus = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-discounts?search=$suffix&status=inactive&page=1" -Cookie $cookie
    $byProduct = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-discounts?product=$productId&page=1" -Cookie $cookie
    $sorted = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-discounts?search=$suffix&sort=percent_asc&page=1" -Cookie $cookie
    $badSort = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-discounts?sort=au_hasard" -Cookie $cookie
    # percent_asc doit rendre des pourcentages non decroissants.
    $sortedPercents = @($sorted.Payload.data | ForEach-Object { [int]$_.percent })
    $sortedAscending = $sortedPercents.Count -ge 2
    for ($index = 1; $index -lt $sortedPercents.Count; $index++) {
        if ($sortedPercents[$index] -lt $sortedPercents[$index - 1]) { $sortedAscending = $false }
    }
    $options = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-discounts/product-options?search=Produit remise QA $suffix" -Cookie $cookie
    $screen = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/store-discounts" -Headers @{ Cookie = $cookie }

    # Journal sans donnée personnelle : ni nom de remise, ni nom de vendeur.
    $journal = Invoke-Database @"
SELECT (SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type='store_discount')::text
    ||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='store_discount')::text
    ||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='store_discount'
        AND (payload::text ILIKE '%soldes%' OR payload::text ILIKE '%vendeur%' OR payload::text ILIKE '%$suffix%'))::text;
"@ -Scalar
    $journalParts = $journal -split '\|'

    # Redirections de compatibilité, sans reproduire les mutations GET.
    $legacyList = Get-RedirectResult '/admin/store/discounts'
    $legacyCreate = Get-RedirectResult '/admin/store/discounts/create'
    $legacyEdit = Get-RedirectResult '/admin/store/discounts/1/edit'
    $legacyDelete = Get-RedirectResult '/admin/store/discounts/1/delete'

    $apiLive = (Invoke-WebRequest -UseBasicParsing "$ApiBaseUrl/health/live").StatusCode
    $webLive = (Invoke-WebRequest -UseBasicParsing "$WebBaseUrl/api/health").StatusCode

    $assertions = [ordered]@{
        source_catalog_is_exact_and_empty = $catalog.exact_counts -and [string]$source.row_count_kind -eq 'exact' -and [long]$source.row_count -eq 0
        migration_114_applied = $migrationVersion -ge 114
        overlap_invariant_is_declarative = [int]$exclusion -eq 1
        anonymous_administration_rejected = $anonymous.Status -eq 401
        permission_is_required = $forbidden.Status -eq 403
        creation_computes_the_price_in_minor_units = $created.Status -eq 201 -and [int]$created.Payload.data.discount.percent -eq 25 -and [long]$created.Payload.data.discount.price_minor -eq 10000 -and [long]$created.Payload.data.discount.discounted_price_minor -eq 7500 -and [long]$created.Payload.data.discount.version -eq 1 -and [bool]$created.Payload.data.discount.live
        overlapping_active_discount_is_refused_on_create = $overlap.Status -eq 409 -and [string]$overlap.Payload.error.code -eq 'active_discount_overlap'
        inactive_discount_may_overlap = $inactive.Status -eq 201 -and -not [bool]$inactive.Payload.data.discount.live
        overlapping_active_discount_is_refused_on_update = $activateOverlap.Status -eq 409 -and [string]$activateOverlap.Payload.error.code -eq 'active_discount_overlap'
        a_moved_window_becomes_activable = $moved.Status -eq 200 -and [long]$moved.Payload.data.discount.version -eq 2 -and -not [bool]$moved.Payload.data.discount.live
        create_permission_no_longer_grants_edit_or_delete = $creatorCreates.Status -eq 201 -and $creatorUpdates.Status -eq 403 -and $creatorDeletes.Status -eq 403 -and $creatorReads.Status -eq 403
        replay_is_exact_and_conflict_is_refused = $replayOther.Status -eq 201 -and [bool]$replayOther.Payload.data.reused -and [string]$replayOther.Payload.data.discount.public_id -eq $otherId -and $replayConflict.Status -eq 409 -and [string]$replayConflict.Payload.error.code -eq 'idempotency_conflict'
        stale_version_is_rejected = $stale.Status -eq 409 -and [string]$stale.Payload.error.code -eq 'version_conflict'
        invalid_percent_and_window_are_rejected = $zeroPercent.Status -eq 422 -and $overPercent.Status -eq 422 -and $invertedWindow.Status -eq 422
        a_date_without_timezone_is_rejected = $naiveDate.Status -eq 422
        unknown_product_is_rejected = $unknownProduct.Status -eq 422 -and [string]$unknownProduct.Payload.error.code -eq 'invalid_product'
        usage_cap_counts_unrefunded_sales = [int]$beforeRedemption.Payload.data.usage_count -eq 0 -and [int]$beforeRedemption.Payload.data.remaining_uses -eq 5 -and [int]$afterRedemption.Payload.data.usage_count -eq 1 -and [int]$afterRedemption.Payload.data.remaining_uses -eq 4 -and [bool]$afterRedemption.Payload.data.live
        a_consumed_discount_is_never_deleted = $deleteConsumed.Status -eq 409 -and [string]$deleteConsumed.Payload.error.code -eq 'discount_consumed'
        deletion_and_replay_are_exact = $deleted.Status -eq 200 -and [string]$deleted.Payload.data.discount_id -eq $otherId -and $deleteReplay.Status -eq 200 -and [bool]$deleteReplay.Payload.data.reused -and $missing.Status -eq 404
        filters_sorting_and_summary_are_native = $listing.Status -eq 200 -and $null -ne $listing.Payload.meta.summary -and [int]$listing.Payload.meta.summary.total -ge 3 `
            -and $byStatus.Status -eq 200 -and @($byStatus.Payload.data | Where-Object status -ne 'inactive').Count -eq 0 `
            -and $byProduct.Status -eq 200 -and @($byProduct.Payload.data).Count -eq 2 -and @($byProduct.Payload.data | Where-Object product_id -ne $productId).Count -eq 0 `
            -and $sorted.Status -eq 200 -and $sortedAscending -and $badSort.Status -eq 422
        product_options_flag_an_active_discount = $options.Status -eq 200 -and @($options.Payload.data | Where-Object public_id -eq $productId | Where-Object active_discount).Count -eq 1
        next_admin_page_preserves_current_design = [int]$screen.StatusCode -eq 200 -and $screen.Content.Contains('Remises') -and $screen.Content.Contains('REMISES PRODUITS')
        audit_and_safe_outbox_are_complete = [int]$journalParts[0] -eq 5 -and [int]$journalParts[1] -ge 5 -and [int]$journalParts[2] -eq 0
        legacy_routes_redirect_without_get_mutations = $legacyList.Status -eq 308 -and $legacyList.Location -eq "$WebBaseUrl/panel/admin/store-discounts" -and $legacyCreate.Status -eq 308 -and $legacyCreate.Location -eq "$WebBaseUrl/panel/admin/store-discounts?mode=create" -and $legacyEdit.Status -eq 308 -and $legacyEdit.Location -eq "$WebBaseUrl/panel/admin/store-discounts?discount=1" -and $legacyDelete.Status -eq 308 -and $legacyDelete.Location -eq "$WebBaseUrl/panel/admin/store-discounts?discount=1"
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
            discount_public_id = $discountId
            price_minor = [long]$created.Payload.data.discount.price_minor
            discounted_price_minor = [long]$created.Payload.data.discount.discounted_price_minor
            usage_count_after_redemption = [int]$afterRedemption.Payload.data.usage_count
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
        "DELETE FROM commerce.sales WHERE order_item_id='$orderItemId'::uuid;",
        "DELETE FROM commerce.order_items WHERE id='$orderItemId'::uuid;",
        "DELETE FROM commerce.orders WHERE id='$orderId'::uuid;",
        "DELETE FROM commerce.product_discounts WHERE product_id IN ('$productId'::uuid,'$otherProductId'::uuid);",
        "DELETE FROM commerce.products WHERE id IN ('$productId'::uuid,'$otherProductId'::uuid);",
        "DELETE FROM commerce.product_categories WHERE id='$categoryId'::uuid;",
        "DELETE FROM platform.outbox_events WHERE aggregate_type='store_discount' OR (aggregate_type='store_category' AND aggregate_id='$categoryId');",
        "DELETE FROM platform.audit_events WHERE actor_public_id IN ('$adminId'::uuid,'$creatorId'::uuid,'$strangerId'::uuid);",
        "DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$adminId'::uuid,'$creatorId'::uuid,'$strangerId'::uuid);",
        "DELETE FROM identity.accounts WHERE id IN ('$adminId'::uuid,'$creatorId'::uuid,'$strangerId'::uuid,'$sellerId'::uuid,'$buyerId'::uuid);",
        "DELETE FROM identity.roles WHERE id IN ('$roleId'::uuid,'$creatorRoleId'::uuid,'$strangerRoleId'::uuid);"
    )
    Invoke-Database ($cleanup -join ' ') | Out-Null
}
