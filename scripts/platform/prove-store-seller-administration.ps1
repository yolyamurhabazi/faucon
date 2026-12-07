#requires -Version 7.0
<#
    Preuve de la tranche T10 d'admin/store : les vendeurs de la boutique.

    L'écran est en lecture seule, donc la preuve porte ailleurs que sur
    l'écriture : elle montre que les agrégats financiers sont justes au centime
    en unités mineures, que le net exclut les remboursements, qu'un compte sans
    produit n'est jamais un vendeur, que les filtres n'offrent que ce qu'un
    vendeur porte réellement, et qu'aucune lecture n'écrit quoi que ce soit —
    ni audit, ni sortie d'outbox.
#>
param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/store-seller-administration-v3.json',
    [string]$Distribution = 'Ubuntu'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath

$adminId = [guid]::NewGuid().ToString()
$sellerId = [guid]::NewGuid().ToString()
$buyerId = [guid]::NewGuid().ToString()
$outsiderId = [guid]::NewGuid().ToString()
$strangerId = [guid]::NewGuid().ToString()
$roleId = [guid]::NewGuid().ToString()
$sellerRoleId = [guid]::NewGuid().ToString()
$strangerRoleId = [guid]::NewGuid().ToString()
$groupId = [guid]::NewGuid().ToString()
$sessionId = [guid]::NewGuid().ToString()
$strangerSessionId = [guid]::NewGuid().ToString()
$categoryId = [guid]::NewGuid().ToString()
$virtualProductId = [guid]::NewGuid().ToString()
$physicalProductId = [guid]::NewGuid().ToString()
$orderId = [guid]::NewGuid().ToString()
$orderItemId = [guid]::NewGuid().ToString()
$fulfillmentId = [guid]::NewGuid().ToString()
$keys = 1..5 | ForEach-Object { [guid]::NewGuid().ToString() }
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$suffix = $adminId.Substring(0, 8)
$sellerName = "Vendeur QA $suffix"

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

$session = New-SessionSecret
$csrf = New-SessionSecret
$cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"
$strangerSession = New-SessionSecret
$strangerCsrf = New-SessionSecret
$strangerCookie = "lms_session_v3=$($strangerSession.Raw); lms_csrf_v3=$($strangerCsrf.Raw)"

$catalog = Get-Content -Raw (Join-Path $root 'docs/migration-v3/data-catalog.mysql.json') | ConvertFrom-Json
$sourceProducts = $catalog.tables | Where-Object table -eq 'products'
$sourceSales = $catalog.tables | Where-Object table -eq 'sales'
$sourceUsers = $catalog.tables | Where-Object table -eq 'users'
$outsiderName = "Sans produit QA $suffix"

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
    ('$adminId'::uuid,'store-seller-admin-$suffix@example.test','Administrateur Vendeurs QA','active',true),
    ('$sellerId'::uuid,'store-seller-owner-$suffix@example.test','$sellerName','active',true),
    ('$buyerId'::uuid,'store-seller-buyer-$suffix@example.test','Acheteur QA $suffix','active',true),
    ('$outsiderId'::uuid,'store-seller-outsider-$suffix@example.test','$outsiderName','active',true),
    ('$strangerId'::uuid,'store-seller-stranger-$suffix@example.test','Curieux QA $suffix','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES
    ('$adminId'::uuid,1),('$sellerId'::uuid,1),('$buyerId'::uuid,1),('$outsiderId'::uuid,1),('$strangerId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES
    ('$roleId'::uuid,$legacyId,'qa_store_sellers_$suffix',false),
    ('$sellerRoleId'::uuid,$($legacyId - 1),'qa_seller_role_$suffix',false),
    ('$strangerRoleId'::uuid,$($legacyId - 2),'qa_store_stranger_$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
    SELECT $($legacyId - 100)-row_number() OVER(),'$roleId'::uuid,id,true FROM identity.permissions
    WHERE code='admin_store_products_sellers';
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES
    ('$adminId'::uuid,'$roleId'::uuid,true),
    ('$sellerId'::uuid,'$sellerRoleId'::uuid,true),
    ('$strangerId'::uuid,'$strangerRoleId'::uuid,true);
INSERT INTO identity.account_groups(id,legacy_id,creator_account_id,name,status)
    VALUES('$groupId'::uuid,$($legacyId - 3),'$adminId'::uuid,'Groupe vendeurs QA $suffix','active');
INSERT INTO identity.account_group_members(group_id,account_id) VALUES('$groupId'::uuid,'$sellerId'::uuid);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
    ('$sessionId'::uuid,'$adminId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
    ('$strangerSessionId'::uuid,'$strangerId'::uuid,decode('$($strangerSession.Hash)','hex'),decode('$($strangerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO commerce.product_categories(id,slug,enabled,display_order,icon,created_by)
    VALUES('$categoryId'::uuid,'qa-seller-category-$suffix',true,1,'shopping-bag','$adminId'::uuid);
INSERT INTO commerce.product_category_translations(category_id,locale,title,subtitle)
    VALUES('$categoryId'::uuid,'fr','Rayon vendeurs QA $suffix','Sous-titre QA');
INSERT INTO commerce.products(id,creator_account_id,category_id,slug,product_type,status,currency,unlimited_inventory,published_at,created_at,updated_at) VALUES
    ('$virtualProductId'::uuid,'$sellerId'::uuid,'$categoryId'::uuid,'qa-seller-virtual-$suffix','virtual','active','EUR',true,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
    ('$physicalProductId'::uuid,'$sellerId'::uuid,'$categoryId'::uuid,'qa-seller-physical-$suffix','physical','draft','EUR',true,NULL,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
"@ | Out-Null

    $migrationVersion = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)

    # Deux ventes actives, une remboursée : le net ne doit retenir que les
    # actives, et le remboursement doit rester visible séparément.
    Invoke-Database @"
INSERT INTO commerce.sales(buyer_account_id,seller_account_id,product_id,product_type_snapshot,item_kind,payment_method,status,currency,amount_minor,discount_minor,tax_minor,commission_minor,total_minor,seller_net_minor,sold_at,refunded_at) VALUES
    ('$buyerId'::uuid,'$sellerId'::uuid,'$virtualProductId'::uuid,'virtual','product','offline','active','EUR',1500,0,0,0,1500,1500,CURRENT_TIMESTAMP,NULL),
    ('$buyerId'::uuid,'$sellerId'::uuid,'$physicalProductId'::uuid,'physical','product','offline','active','EUR',2500,0,0,0,2500,2500,CURRENT_TIMESTAMP,NULL),
    ('$buyerId'::uuid,'$sellerId'::uuid,'$virtualProductId'::uuid,'virtual','product','offline','refunded','EUR',900,0,0,0,900,900,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO commerce.orders(id,account_id,status,currency,subtotal_minor,total_minor,cart_fingerprint,expires_at,paid_at)
    VALUES('$orderId'::uuid,'$buyerId'::uuid,'paid','EUR',2500,2500,'qa-seller-$suffix',CURRENT_TIMESTAMP+INTERVAL '1 day',CURRENT_TIMESTAMP);
INSERT INTO commerce.order_items(id,order_id,item_kind,product_id,product_type_snapshot,seller_account_id,title_snapshot,quantity,unit_price_minor,subtotal_minor,total_minor)
    VALUES('$orderItemId'::uuid,'$orderId'::uuid,'product','$physicalProductId'::uuid,'physical','$sellerId'::uuid,'Produit physique QA',1,2500,2500,2500);
INSERT INTO commerce.order_fulfillments(id,order_item_id,product_id,buyer_account_id,seller_account_id,fulfillment_kind,status,quantity)
    VALUES('$fulfillmentId'::uuid,'$orderItemId'::uuid,'$physicalProductId'::uuid,'$buyerId'::uuid,'$sellerId'::uuid,'physical','pending',1);
"@ | Out-Null

    # Référence indépendante : les mêmes chiffres calculés par agrégation
    # groupée, là où le dépôt Go emploie des sous-requêtes corrélées.
    $reference = Invoke-Database @"
WITH net AS (
    SELECT coalesce(sum(seller_net_minor) FILTER (WHERE status='active'),0) AS net,
           coalesce(sum(seller_net_minor) FILTER (WHERE status='active' AND product_type_snapshot='virtual'),0) AS virtual_net,
           coalesce(sum(seller_net_minor) FILTER (WHERE status='active' AND product_type_snapshot='physical'),0) AS physical_net,
           coalesce(sum(seller_net_minor) FILTER (WHERE status='refunded'),0) AS refunded,
           count(*) FILTER (WHERE status='active') AS sales
    FROM commerce.sales WHERE seller_account_id='$sellerId'::uuid AND item_kind='product'
), catalogue AS (
    SELECT count(*) AS total,
           count(*) FILTER (WHERE product_type='virtual') AS virtual_products,
           count(*) FILTER (WHERE product_type='physical') AS physical_products,
           count(*) FILTER (WHERE status='active') AS published
    FROM commerce.products WHERE creator_account_id='$sellerId'::uuid
), deliveries AS (
    SELECT count(*) AS pending FROM commerce.order_fulfillments
    WHERE seller_account_id='$sellerId'::uuid AND status IN ('pending','processing')
)
SELECT net.net||'|'||net.virtual_net||'|'||net.physical_net||'|'||net.refunded||'|'||net.sales
    ||'|'||catalogue.total||'|'||catalogue.virtual_products||'|'||catalogue.physical_products||'|'||catalogue.published
    ||'|'||deliveries.pending
    ||'|'||(SELECT count(DISTINCT creator_account_id) FROM commerce.products)
FROM net,catalogue,deliveries;
"@ -Scalar
    $expected = $reference -split '\|'

    $journalBefore = Invoke-Database "SELECT (SELECT count(*) FROM platform.audit_events)::text||'|'||(SELECT count(*) FROM platform.outbox_events)::text;" -Scalar

    # Lectures.
    $anonymous = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-sellers"
    $forbidden = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-sellers" -Cookie $strangerCookie
    $listing = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-sellers?search=$([uri]::EscapeDataString($sellerName))&page=1" -Cookie $cookie
    $screen = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/store-sellers" -Headers @{ Cookie = $cookie }
    $options = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-sellers/filter-options" -Cookie $cookie
    $seller = $listing.Payload.data | Where-Object public_id -eq $sellerId | Select-Object -First 1

    # Un compte sans produit n'est pas un vendeur.
    $outsider = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-sellers?search=$([uri]::EscapeDataString($outsiderName))&page=1" -Cookie $cookie

    # Les filtres retiennent puis excluent.
    $byRole = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-sellers?search=$suffix&role=qa_seller_role_$suffix&page=1" -Cookie $cookie
    $byOtherRole = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-sellers?search=$suffix&role=qa_store_stranger_$suffix&page=1" -Cookie $cookie
    $byGroup = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-sellers?search=$suffix&group=$groupId&page=1" -Cookie $cookie
    $byOtherGroup = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-sellers?search=$suffix&group=$([guid]::NewGuid())&page=1" -Cookie $cookie

    # Filtres invalides.
    $badRole = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-sellers?role=Majuscules" -Cookie $cookie
    $badGroup = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-sellers?group=pas-un-identifiant" -Cookie $cookie
    $badPerPage = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-sellers?per_page=5000" -Cookie $cookie

    # L'écran ne connaît aucune écriture.
    # Sur le chemin de collection la route existe et refuse la methode (405) ;
    # sur un vendeur donne aucune route n'est declaree, donc 404. Les deux
    # reponses disent la meme chose : la tranche n'offre aucune ecriture.
    $create = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-sellers" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] -Body '{"display_name":"interdit"}'
    $updateAll = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-sellers" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[1] -Body '{"banned":true}'
    $destroyAll = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/store-sellers" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[2]
    $updateOne = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-sellers/$sellerId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[3] -Body '{"banned":true}'
    $destroyOne = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/store-sellers/$sellerId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[3]

    $journalAfter = Invoke-Database "SELECT (SELECT count(*) FROM platform.audit_events)::text||'|'||(SELECT count(*) FROM platform.outbox_events)::text;" -Scalar

    # Redirection de compatibilité.
    $legacy = Get-RedirectResult '/admin/store/sellers'

    $apiLive = (Invoke-WebRequest -UseBasicParsing "$ApiBaseUrl/health/live").StatusCode
    $webLive = (Invoke-WebRequest -UseBasicParsing "$WebBaseUrl/api/health").StatusCode

    $assertions = [ordered]@{
        source_catalog_is_exact = $catalog.exact_counts -and [string]$sourceProducts.row_count_kind -eq 'exact' -and [string]$sourceSales.row_count_kind -eq 'exact' -and [string]$sourceUsers.row_count_kind -eq 'exact'
        migration_113_applied = $migrationVersion -ge 113
        anonymous_administration_rejected = $anonymous.Status -eq 401
        permission_is_required = $forbidden.Status -eq 403
        native_catalog_is_paginated_with_summary = $listing.Status -eq 200 -and $null -ne $listing.Payload.meta.pagination -and $null -ne $listing.Payload.meta.summary -and [int]$listing.Payload.meta.pagination.total -eq 1
        next_admin_page_preserves_current_design = [int]$screen.StatusCode -eq 200 -and $screen.Content.Contains('Vendeurs') -and $screen.Content.Contains('VENDEURS DE LA BOUTIQUE')
        product_counts_match_the_reference = $null -ne $seller -and [int]$seller.products_total -eq [int]$expected[5] -and [int]$seller.virtual_products -eq [int]$expected[6] -and [int]$seller.physical_products -eq [int]$expected[7] -and [int]$seller.published_products -eq [int]$expected[8]
        net_sales_exclude_refunds = $null -ne $seller -and [long]$seller.net_sales_minor -eq [long]$expected[0] -and [long]$seller.net_sales_minor -eq 4000 -and [long]$seller.refunded_sales_minor -eq [long]$expected[3] -and [long]$seller.refunded_sales_minor -eq 900 -and [int]$seller.sales_count -eq [int]$expected[4]
        sales_split_by_product_type_is_exact = $null -ne $seller -and [long]$seller.virtual_sales_minor -eq [long]$expected[1] -and [long]$seller.physical_sales_minor -eq [long]$expected[2] -and ([long]$seller.virtual_sales_minor + [long]$seller.physical_sales_minor) -eq [long]$seller.net_sales_minor
        pending_deliveries_are_counted = $null -ne $seller -and [int]$seller.pending_deliveries -eq [int]$expected[9] -and [int]$seller.pending_deliveries -eq 1
        currency_and_dates_come_from_the_ledger = $null -ne $seller -and [string]$seller.currency -eq 'EUR' -and $null -ne $seller.last_sale_at -and $null -ne $seller.first_product_at
        roles_and_groups_are_exposed = $null -ne $seller -and @($seller.roles) -contains "qa_seller_role_$suffix" -and @($seller.groups) -contains "Groupe vendeurs QA $suffix"
        an_account_without_product_is_never_a_seller = $outsider.Status -eq 200 -and [int]$outsider.Payload.meta.pagination.total -eq 0
        summary_covers_the_whole_store = [int]$listing.Payload.meta.summary.sellers -eq [int]$expected[10] -and [long]$listing.Payload.meta.summary.net_sales_minor -ge [long]$expected[0]
        filters_retain_then_exclude = $byRole.Status -eq 200 -and [int]$byRole.Payload.meta.pagination.total -eq 1 -and $byOtherRole.Status -eq 200 -and [int]$byOtherRole.Payload.meta.pagination.total -eq 0 -and $byGroup.Status -eq 200 -and [int]$byGroup.Payload.meta.pagination.total -eq 1 -and $byOtherGroup.Status -eq 200 -and [int]$byOtherGroup.Payload.meta.pagination.total -eq 0
        filter_options_only_offer_what_a_seller_carries = $options.Status -eq 200 -and @($options.Payload.data.roles | Where-Object code -eq "qa_seller_role_$suffix").Count -eq 1 -and @($options.Payload.data.roles | Where-Object code -eq "qa_store_stranger_$suffix").Count -eq 0 -and @($options.Payload.data.groups | Where-Object public_id -eq $groupId).Count -eq 1
        invalid_filters_are_rejected = $badRole.Status -eq 422 -and $badGroup.Status -eq 422 -and $badPerPage.Status -eq 422
        the_slice_exposes_no_write = $create.Status -eq 405 -and $updateAll.Status -eq 405 -and $destroyAll.Status -eq 405 -and $updateOne.Status -eq 404 -and $destroyOne.Status -eq 404
        reading_writes_nothing = $journalAfter -eq $journalBefore
        legacy_route_redirects_permanently = $legacy.Status -eq 308 -and $legacy.Location -eq "$WebBaseUrl/panel/admin/store-sellers"
        api_and_web_are_both_live = $apiLive -eq 200 -and $webLive -eq 200
    }

    $passed = -not ($assertions.Values -contains $false)
    $report = [ordered]@{
        schema_version = 1
        generated_at = (Get-Date).ToUniversalTime().ToString('o')
        passed = $passed
        evidence = @{
            migration_version = $migrationVersion
            source_products = [long]$sourceProducts.row_count
            source_sales = [long]$sourceSales.row_count
            seller_public_id = $sellerId
            net_sales_minor = if ($null -ne $seller) { [long]$seller.net_sales_minor } else { -1 }
            refunded_sales_minor = if ($null -ne $seller) { [long]$seller.refunded_sales_minor } else { -1 }
            pending_deliveries = if ($null -ne $seller) { [int]$seller.pending_deliveries } else { -1 }
            reference_aggregates = $reference
            journal_before = $journalBefore
            journal_after = $journalAfter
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
        "DELETE FROM commerce.order_fulfillments WHERE id='$fulfillmentId'::uuid;",
        "DELETE FROM commerce.order_items WHERE id='$orderItemId'::uuid;",
        "DELETE FROM commerce.orders WHERE id='$orderId'::uuid;",
        "DELETE FROM commerce.sales WHERE seller_account_id='$sellerId'::uuid;",
        "DELETE FROM commerce.products WHERE creator_account_id='$sellerId'::uuid;",
        "DELETE FROM commerce.product_categories WHERE id='$categoryId'::uuid;",
        "DELETE FROM platform.outbox_events WHERE aggregate_type='store_category' AND aggregate_id='$categoryId';",
        "DELETE FROM platform.audit_events WHERE actor_public_id IN ('$adminId'::uuid,'$strangerId'::uuid);",
        "DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$adminId'::uuid,'$strangerId'::uuid);",
        "DELETE FROM identity.account_group_members WHERE group_id='$groupId'::uuid;",
        "DELETE FROM identity.account_groups WHERE id='$groupId'::uuid;",
        "DELETE FROM identity.accounts WHERE id IN ('$adminId'::uuid,'$sellerId'::uuid,'$buyerId'::uuid,'$outsiderId'::uuid,'$strangerId'::uuid);",
        "DELETE FROM identity.roles WHERE id IN ('$roleId'::uuid,'$sellerRoleId'::uuid,'$strangerRoleId'::uuid);"
    )
    Invoke-Database ($cleanup -join ' ') | Out-Null
}
