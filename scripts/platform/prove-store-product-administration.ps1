#requires -Version 7.0
<#
    Preuve de la tranche T8 d'admin/store : l'administration des produits.

    Trois défauts de la source sont corrigés et prouvés ici.

    Autorisation. `update` était gardée par `admin_store_delete_product` :
    modifier une fiche exigeait le droit de la supprimer, et ce droit suffisait
    à tout réécrire. La cible rend la modification à
    `admin_store_edit_product` et la suppression à
    `admin_store_delete_product`.

    Tri. `sales_*`, `income_*` et `inventory_*` joignaient `product_orders` en
    jointure interne : choisir un tri masquait silencieusement tout produit
    jamais vendu. Ici un tri ordonne, il ne filtre jamais.

    Commission. La source rangeait un pourcentage et un montant fixe dans la
    même colonne entière, le `commission_type` seul disant comment la lire. La
    cible sépare les deux et la base interdit de renseigner les deux à la fois.

    S'y ajoutent trois mutations GET supprimées — `approve`, `reject`,
    `unpublish` — remplacées par une écriture unique et versionnée.
#>
param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/store-product-administration-v3.json',
    [string]$Distribution = 'Ubuntu'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath

$adminId = [guid]::NewGuid().ToString()
$editorId = [guid]::NewGuid().ToString()
$removerId = [guid]::NewGuid().ToString()
$strangerId = [guid]::NewGuid().ToString()
$sellerId = [guid]::NewGuid().ToString()
$buyerId = [guid]::NewGuid().ToString()
$adminRoleId = [guid]::NewGuid().ToString()
$editorRoleId = [guid]::NewGuid().ToString()
$removerRoleId = [guid]::NewGuid().ToString()
$strangerRoleId = [guid]::NewGuid().ToString()
$staffRoleId = [guid]::NewGuid().ToString()
$sessionId = [guid]::NewGuid().ToString()
$editorSessionId = [guid]::NewGuid().ToString()
$removerSessionId = [guid]::NewGuid().ToString()
$strangerSessionId = [guid]::NewGuid().ToString()
$categoryId = [guid]::NewGuid().ToString()
$otherCategoryId = [guid]::NewGuid().ToString()
$filterId = [guid]::NewGuid().ToString()
$optionId = [guid]::NewGuid().ToString()
$foreignFilterId = [guid]::NewGuid().ToString()
$foreignOptionId = [guid]::NewGuid().ToString()
$specificationId = [guid]::NewGuid().ToString()
$foreignSpecificationId = [guid]::NewGuid().ToString()
$fileId = [guid]::NewGuid().ToString()
$soldProductId = [guid]::NewGuid().ToString()
$orderId = [guid]::NewGuid().ToString()
$orderItemId = [guid]::NewGuid().ToString()
$keys = 1..30 | ForEach-Object { [guid]::NewGuid().ToString() }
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

$session = New-SessionSecret
$csrf = New-SessionSecret
$cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"
$editorSession = New-SessionSecret
$editorCsrf = New-SessionSecret
$editorCookie = "lms_session_v3=$($editorSession.Raw); lms_csrf_v3=$($editorCsrf.Raw)"
$removerSession = New-SessionSecret
$removerCsrf = New-SessionSecret
$removerCookie = "lms_session_v3=$($removerSession.Raw); lms_csrf_v3=$($removerCsrf.Raw)"
$strangerSession = New-SessionSecret
$strangerCsrf = New-SessionSecret
$strangerCookie = "lms_session_v3=$($strangerSession.Raw); lms_csrf_v3=$($strangerCsrf.Raw)"

$catalog = Get-Content -Raw (Join-Path $root 'docs/migration-v3/data-catalog.mysql.json') | ConvertFrom-Json
$sourceFaqs = $catalog.tables | Where-Object table -eq 'product_faqs'
$sourceFaqTranslations = $catalog.tables | Where-Object table -eq 'product_faq_translations'

function New-FullSheet {
    param([int]$Version, [string]$Thumbnail = 'store/qa/thumb.jpg', [string[]]$Images = @('store/qa/1.jpg'), [string[]]$Filters = @(), [object[]]$Specifications = @(), [string]$Status = 'pending')
    $body = [ordered]@{
        version = $Version
        creator_id = $script:sellerId
        category_id = $script:categoryId
        product_type = 'physical'
        slug = "qa-produit-$script:suffix"
        status = $Status
        locale = 'fr'
        title = "Produit QA $script:suffix"
        summary = 'Resume QA'
        description = 'Description QA'
        seo_description = 'SEO QA'
        price_minor = 12345
        commission = [ordered]@{ kind = 'percent'; basis_points = 1500 }
        delivery_fee_minor = 500
        delivery_estimated_days = 3
        ordering_enabled = $true
        unlimited_inventory = $false
        inventory = 10
        inventory_warning = 2
        message_for_reviewer = 'Merci de verifier la notice.'
        thumbnail = $Thumbnail
        images = $Images
        video_demo = 'store/qa/demo.mp4'
        filter_option_ids = $Filters
        specifications = $Specifications
    }
    $body | ConvertTo-Json -Compress -Depth 6
}

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
    ('$adminId'::uuid,'store-product-admin-$suffix@example.test','Administrateur Produits QA','active',true),
    ('$editorId'::uuid,'store-product-editor-$suffix@example.test','Editeur Produits QA','active',true),
    ('$removerId'::uuid,'store-product-remover-$suffix@example.test','Suppresseur Produits QA','active',true),
    ('$strangerId'::uuid,'store-product-stranger-$suffix@example.test','Curieux Produits QA','active',true),
    ('$sellerId'::uuid,'store-product-seller-$suffix@example.test','Vendeur Produits QA','active',true),
    ('$buyerId'::uuid,'store-product-buyer-$suffix@example.test','Acheteur Produits QA','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES
    ('$adminId'::uuid,1),('$editorId'::uuid,1),('$removerId'::uuid,1),('$strangerId'::uuid,1),('$sellerId'::uuid,1),('$buyerId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES
    ('$adminRoleId'::uuid,$legacyId,'qa_store_products_$suffix',false),
    ('$editorRoleId'::uuid,$($legacyId - 1),'qa_store_products_editor_$suffix',false),
    ('$removerRoleId'::uuid,$($legacyId - 2),'qa_store_products_remover_$suffix',false),
    ('$strangerRoleId'::uuid,$($legacyId - 3),'qa_store_products_stranger_$suffix',false),
    ('$staffRoleId'::uuid,$($legacyId - 4),'qa_store_staff_$suffix',true);
-- Le rôle complet porte tout.
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
    SELECT $($legacyId - 100)-row_number() OVER(),'$adminRoleId'::uuid,id,true FROM identity.permissions
    WHERE code IN ('admin_store_products','admin_store_new_product','admin_store_edit_product','admin_store_delete_product','admin_store_in_house_products','admin_store_export_products');
-- Le rôle « éditeur » peut lire et modifier, pas supprimer.
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
    SELECT $($legacyId - 200)-row_number() OVER(),'$editorRoleId'::uuid,id,true FROM identity.permissions
    WHERE code IN ('admin_store_products','admin_store_edit_product');
-- Le rôle « suppresseur » peut lire et supprimer, pas modifier. C'est lui qui
-- pouvait tout réécrire sous Laravel.
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
    SELECT $($legacyId - 300)-row_number() OVER(),'$removerRoleId'::uuid,id,true FROM identity.permissions
    WHERE code IN ('admin_store_products','admin_store_delete_product');
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES
    ('$adminId'::uuid,'$adminRoleId'::uuid,true),
    ('$editorId'::uuid,'$editorRoleId'::uuid,true),
    ('$removerId'::uuid,'$removerRoleId'::uuid,true),
    ('$strangerId'::uuid,'$strangerRoleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
    ('$sessionId'::uuid,'$adminId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
    ('$editorSessionId'::uuid,'$editorId'::uuid,decode('$($editorSession.Hash)','hex'),decode('$($editorCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
    ('$removerSessionId'::uuid,'$removerId'::uuid,decode('$($removerSession.Hash)','hex'),decode('$($removerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
    ('$strangerSessionId'::uuid,'$strangerId'::uuid,decode('$($strangerSession.Hash)','hex'),decode('$($strangerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO commerce.product_categories(id,slug,enabled,display_order,icon,created_by) VALUES
    ('$categoryId'::uuid,'qa-product-category-$suffix',true,1,'shopping-bag','$adminId'::uuid),
    ('$otherCategoryId'::uuid,'qa-product-other-$suffix',true,2,'shopping-bag','$adminId'::uuid);
INSERT INTO commerce.product_category_translations(category_id,locale,title,subtitle) VALUES
    ('$categoryId'::uuid,'fr','Rayon produits QA $suffix','Sous-titre QA'),
    ('$otherCategoryId'::uuid,'fr','Autre rayon QA $suffix','Sous-titre QA');
INSERT INTO commerce.product_filters(id,category_id,created_by) VALUES
    ('$filterId'::uuid,'$categoryId'::uuid,'$adminId'::uuid),
    ('$foreignFilterId'::uuid,'$otherCategoryId'::uuid,'$adminId'::uuid);
INSERT INTO commerce.product_filter_translations(filter_id,locale,title) VALUES
    ('$filterId'::uuid,'fr','Filtre QA $suffix'),
    ('$foreignFilterId'::uuid,'fr','Filtre etranger QA $suffix');
INSERT INTO commerce.product_filter_options(id,filter_id,display_order) VALUES
    ('$optionId'::uuid,'$filterId'::uuid,1),
    ('$foreignOptionId'::uuid,'$foreignFilterId'::uuid,1);
INSERT INTO commerce.product_filter_option_translations(option_id,locale,title) VALUES
    ('$optionId'::uuid,'fr','Option QA $suffix'),
    ('$foreignOptionId'::uuid,'fr','Option etrangere QA $suffix');
INSERT INTO commerce.product_specifications(id,input_type,created_by) VALUES
    ('$specificationId'::uuid,'textarea','$adminId'::uuid),
    ('$foreignSpecificationId'::uuid,'textarea','$adminId'::uuid);
INSERT INTO commerce.product_specification_translations(specification_id,locale,title) VALUES
    ('$specificationId'::uuid,'fr','Dimensions QA $suffix'),
    ('$foreignSpecificationId'::uuid,'fr','Dimensions etrangeres QA $suffix');
INSERT INTO commerce.product_specification_categories(specification_id,category_id) VALUES
    ('$specificationId'::uuid,'$categoryId'::uuid),
    ('$foreignSpecificationId'::uuid,'$otherCategoryId'::uuid);
-- Un produit déjà vendu, pour prouver l'archivage.
INSERT INTO commerce.products(id,creator_account_id,category_id,slug,product_type,status,currency,price_minor,unlimited_inventory,inventory,published_at,created_at,updated_at)
    VALUES('$soldProductId'::uuid,'$sellerId'::uuid,'$categoryId'::uuid,'qa-vendu-$suffix','physical','active','EUR',5000,false,5,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO commerce.product_translations(product_id,locale,title,summary,description) VALUES('$soldProductId'::uuid,'fr','Produit vendu QA $suffix','Resume','Description');
INSERT INTO commerce.product_media(product_id,media_type,path,display_order) VALUES('$soldProductId'::uuid,'thumbnail','store/qa/sold.jpg',1);
INSERT INTO commerce.orders(id,account_id,status,currency,subtotal_minor,total_minor,cart_fingerprint,expires_at,paid_at)
    VALUES('$orderId'::uuid,'$buyerId'::uuid,'paid','EUR',5000,5000,'qa-product-$suffix',CURRENT_TIMESTAMP+INTERVAL '1 day',CURRENT_TIMESTAMP);
INSERT INTO commerce.order_items(id,order_id,item_kind,product_id,product_type_snapshot,seller_account_id,title_snapshot,quantity,unit_price_minor,subtotal_minor,total_minor)
    VALUES('$orderItemId'::uuid,'$orderId'::uuid,'product','$soldProductId'::uuid,'physical','$sellerId'::uuid,'Produit vendu QA',1,5000,5000,5000);
INSERT INTO commerce.sales(buyer_account_id,seller_account_id,product_id,product_type_snapshot,item_kind,payment_method,status,currency,amount_minor,discount_minor,tax_minor,commission_minor,total_minor,seller_net_minor,sold_at,order_id,order_item_id)
    VALUES('$buyerId'::uuid,'$sellerId'::uuid,'$soldProductId'::uuid,'physical','product','offline','active','EUR',5000,0,0,0,5000,5000,CURRENT_TIMESTAMP,'$orderId'::uuid,'$orderItemId'::uuid);
INSERT INTO commerce.product_files(id,product_id,creator_account_id,display_order,file_kind,storage_disk,storage_path,original_name,mime_type,extension,checksum_sha256,size_bytes)
    VALUES('$fileId'::uuid,'$soldProductId'::uuid,'$sellerId'::uuid,1,'pdf','local','store/qa/notice.pdf','notice.pdf','application/pdf','pdf',repeat('a',64),1024);
"@ | Out-Null

    $migrationVersion = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)
    $commissionGuard = [int](Invoke-Database "SELECT count(*)::int FROM pg_constraint WHERE conname='commerce_products_commission_matches_its_type';" -Scalar)

    # Lectures refusées.
    $anonymous = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-products"
    $forbidden = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-products" -Cookie $strangerCookie

    # Création : en attente, sans catégorie ni prix.
    $created = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/store-products" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] `
        -Body (@{ creator_id = $sellerId; product_type = 'physical'; slug = "qa-produit-$suffix"; locale = 'fr'
                  title = "Produit QA $suffix"; summary = 'Resume QA'; description = 'Description QA'; seo_description = 'SEO QA'
                  commission = @{ kind = 'percent'; basis_points = 1500 } } | ConvertTo-Json -Compress -Depth 4)
    $productId = [string]$created.Payload.data.product.public_id

    # Slug unique.
    $duplicate = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-products" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[1] `
        -Body (@{ creator_id = $sellerId; product_type = 'virtual'; slug = "qa-produit-$suffix"; locale = 'fr'
                  title = 'Doublon QA'; summary = 'x'; description = 'y'; commission = @{ kind = 'percent' } } | ConvertTo-Json -Compress -Depth 4)

    # Une commission ne peut pas être les deux à la fois.
    $mixedCommission = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-products" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[2] `
        -Body (@{ creator_id = $sellerId; product_type = 'virtual'; slug = "qa-mixte-$suffix"; locale = 'fr'
                  title = 'Mixte QA'; summary = 'x'; description = 'y'
                  commission = @{ kind = 'percent'; basis_points = 1500; fixed_minor = 500 } } | ConvertTo-Json -Compress -Depth 4)

    # Publier une fiche vide est refusé : Laravel approuvait tout.
    $publishEmpty = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-products/$productId/status" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[3] `
        -Body (@{ version = 1; status = 'active' } | ConvertTo-Json -Compress)

    # Option de filtre et spécification étrangères à la catégorie.
    $foreignFilter = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-products/$productId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[4] `
        -Body (New-FullSheet -Version 1 -Filters @($foreignOptionId))
    # Filtres valides, specification etrangere : c'est bien la specification
    # qui doit etre refusee, et nommement.
    $foreignSpecification = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-products/$productId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[5] `
        -Body (New-FullSheet -Version 1 -Filters @($optionId) -Specifications @(@{ specification_id = $foreignSpecificationId; value = 'x' }))

    # Fiche sans vignette ni image.
    $noMedia = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-products/$productId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[6] `
        -Body (New-FullSheet -Version 1 -Thumbnail '' -Images @())

    # Séparation des permissions : l'éditeur modifie, le suppresseur non.
    $removerUpdates = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-products/$productId" -Cookie $removerCookie -Csrf $removerCsrf.Raw -Key $keys[7] `
        -Body (New-FullSheet -Version 1 -Filters @($optionId) -Specifications @(@{ specification_id = $specificationId; value = '20 cm' }))
    $editorUpdates = Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/store-products/$productId" -Cookie $editorCookie -Csrf $editorCsrf.Raw -Key $keys[8] `
        -Body (New-FullSheet -Version 1 -Filters @($optionId) -Specifications @(@{ specification_id = $specificationId; value = '20 cm' }))
    $editorDeletes = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/store-products/$productId" -Cookie $editorCookie -Csrf $editorCsrf.Raw -Key $keys[9] `
        -Body (@{ version = 2 } | ConvertTo-Json -Compress)

    $detail = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-products/$productId" -Cookie $cookie

    # Rejeu exact et conflit de clé.
    $replayKey = $keys[10]
    $firstModeration = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-products/$productId/status" -Cookie $cookie -Csrf $csrf.Raw -Key $replayKey `
        -Body (@{ version = 2; status = 'active'; note = 'Conforme.' } | ConvertTo-Json -Compress)
    $replayModeration = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-products/$productId/status" -Cookie $cookie -Csrf $csrf.Raw -Key $replayKey `
        -Body (@{ version = 2; status = 'active'; note = 'Conforme.' } | ConvertTo-Json -Compress)
    $replayConflict = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-products/$productId/status" -Cookie $cookie -Csrf $csrf.Raw -Key $replayKey `
        -Body (@{ version = 2; status = 'inactive' } | ConvertTo-Json -Compress)
    $stale = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-products/$productId/status" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[11] `
        -Body (@{ version = 2; status = 'pending' } | ConvertTo-Json -Compress)
    $rejected = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-products/$productId/status" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[12] `
        -Body (@{ version = 3; status = 'inactive'; note = 'Non conforme.' } | ConvertTo-Json -Compress)
    $unpublished = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-products/$productId/status" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[13] `
        -Body (@{ version = 4; status = 'pending' } | ConvertTo-Json -Compress)
    $unknownStatus = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-products/$productId/status" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[14] `
        -Body (@{ version = 5; status = 'archived' } | ConvertTo-Json -Compress)

    # FAQ : création, rejeu, modification, suppression.
    $faqKey = $keys[15]
    $faqCreated = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/store-products/$productId/faqs" -Cookie $cookie -Csrf $csrf.Raw -Key $faqKey `
        -Body (@{ locale = 'fr'; title = 'Livraison ?'; answer = 'En trois jours.' } | ConvertTo-Json -Compress)
    $faqId = [string]$faqCreated.Payload.data.faq.public_id
    $faqReplay = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/store-products/$productId/faqs" -Cookie $cookie -Csrf $csrf.Raw -Key $faqKey `
        -Body (@{ locale = 'fr'; title = 'Livraison ?'; answer = 'En trois jours.' } | ConvertTo-Json -Compress)
    $faqUpdated = Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/store-products/$productId/faqs/$faqId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[16] `
        -Body (@{ version = 1; display_order = 1; locale = 'fr'; title = 'Delai de livraison ?'; answer = 'Trois jours ouvres.' } | ConvertTo-Json -Compress)
    $faqDeleted = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/store-products/$productId/faqs/$faqId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[17]

    # Un fichier est archivé, jamais effacé.
    $fileDeleted = Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/admin/store-products/$soldProductId/files/$fileId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[18]
    $fileArchived = [int](Invoke-Database "SELECT count(*)::int FROM commerce.product_files WHERE id='$fileId'::uuid AND deleted_at IS NOT NULL;" -Scalar)

    # Le tri n'exclut jamais : le produit sans vente reste visible.
    $sortedBySales = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-products?search=$suffix&sort=sales_desc&page=1" -Cookie $cookie
    $sortedByIncome = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-products?search=$suffix&sort=income_asc&page=1" -Cookie $cookie
    $sortedByInventory = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-products?search=$suffix&sort=inventory_asc&page=1" -Cookie $cookie
    $unsorted = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-products?search=$suffix&page=1" -Cookie $cookie
    $badSort = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-products?sort=au_hasard" -Cookie $cookie

    # Les produits maison ont leur propre permission.
    $inHouseByAdmin = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-products/in-house?search=$suffix&page=1" -Cookie $cookie
    $inHouseByEditor = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-products/in-house" -Cookie $editorCookie

    # Lectures auxiliaires.
    $formOptions = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-products/form-options" -Cookie $cookie
    $categoryFilters = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-products/category-filters/$categoryId" -Cookie $cookie
    $categorySpecifications = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-products/category-specifications/$categoryId" -Cookie $cookie

    # Export CSV : en-tête présent, et une permission propre.
    $exportResponse = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/api/v3/admin/store-products/export?search=$suffix" -Headers @{ Cookie = $cookie }
    $exportBody = [string]$exportResponse.Content
    $exportByEditor = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-products/export" -Cookie $editorCookie

    $screen = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/store-products" -Headers @{ Cookie = $cookie }
    $inHouseScreen = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/store-products/in-house" -Headers @{ Cookie = $cookie }

    # Un produit vendu est archivé, jamais effacé.
    $soldDetail = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-products/$soldProductId" -Cookie $cookie
    $soldDeleted = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/store-products/$soldProductId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[19] `
        -Body (@{ version = [int]$soldDetail.Payload.data.version } | ConvertTo-Json -Compress)
    $soldStillThere = [int](Invoke-Database "SELECT count(*)::int FROM commerce.products WHERE id='$soldProductId'::uuid AND deleted_at IS NOT NULL AND status='inactive';" -Scalar)
    $soldGone = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-products/$soldProductId" -Cookie $cookie

    # Un produit jamais vendu est réellement supprimé.
    $freshDeleted = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/store-products/$productId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[20] `
        -Body (@{ version = 5 } | ConvertTo-Json -Compress)
    $freshErased = [int](Invoke-Database "SELECT count(*)::int FROM commerce.products WHERE id='$productId'::uuid;" -Scalar)

    # Journal sans donnée personnelle.
    $journal = Invoke-Database @"
SELECT (SELECT count(*) FROM platform.audit_events WHERE actor_public_id IN ('$adminId'::uuid,'$editorId'::uuid) AND resource_type='store_product')::text
    ||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='store_product')::text
    ||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='store_product'
        AND (payload::text ILIKE '%produit qa%' OR payload::text ILIKE '%vendeur%' OR payload::text ILIKE '%livraison%' OR payload::text ILIKE '%$suffix%'))::text;
"@ -Scalar
    $journalParts = $journal -split '\|'

    # Redirections de compatibilité, sans reproduire les mutations GET.
    $legacyList = Get-RedirectResult '/admin/store/products'
    $legacyInHouse = Get-RedirectResult '/admin/store/in-house-products'
    $legacyCreate = Get-RedirectResult '/admin/store/products/create'
    $legacyEdit = Get-RedirectResult '/admin/store/products/1/edit'
    $legacyApprove = Get-RedirectResult '/admin/store/products/1/approve'
    $legacyReject = Get-RedirectResult '/admin/store/products/1/reject'
    $legacyUnpublish = Get-RedirectResult '/admin/store/products/1/unpublish'
    $legacyDelete = Get-RedirectResult '/admin/store/products/1/delete'
    $legacyFaqDelete = Get-RedirectResult '/admin/store/products/faqs/1/delete'
    $legacyFileDelete = Get-RedirectResult '/admin/store/products/files/1/delete'
    $legacyExcel = Get-RedirectResult '/admin/store/products/excel'
    $legacySpecificationGet = Get-RedirectResult '/admin/store/products/specifications/1/get'

    $apiLive = (Invoke-WebRequest -UseBasicParsing "$ApiBaseUrl/health/live").StatusCode
    $webLive = (Invoke-WebRequest -UseBasicParsing "$WebBaseUrl/api/health").StatusCode

    $sortedTotals = @([int]$sortedBySales.Payload.meta.pagination.total, [int]$sortedByIncome.Payload.meta.pagination.total, [int]$sortedByInventory.Payload.meta.pagination.total)
    $unsortedTotal = [int]$unsorted.Payload.meta.pagination.total

    $assertions = [ordered]@{
        source_catalog_is_exact_and_empty = $catalog.exact_counts -and [string]$sourceFaqs.row_count_kind -eq 'exact' -and [long]$sourceFaqs.row_count -eq 0 -and [long]$sourceFaqTranslations.row_count -eq 0
        migration_115_applied = $migrationVersion -ge 115
        commission_type_guard_exists = $commissionGuard -eq 1
        anonymous_administration_rejected = $anonymous.Status -eq 401
        permission_is_required = $forbidden.Status -eq 403
        creation_is_pending_and_bare = $created.Status -eq 201 -and [string]$created.Payload.data.product.status -eq 'pending' -and $null -eq $created.Payload.data.product.category_id -and [long]$created.Payload.data.product.version -eq 1
        duplicate_slug_is_refused = $duplicate.Status -eq 409 -and [string]$duplicate.Payload.error.code -eq 'slug_taken'
        a_commission_is_never_both_kinds = $mixedCommission.Status -eq 422
        an_incomplete_product_is_never_published = $publishEmpty.Status -eq 422
        a_foreign_filter_option_is_refused = $foreignFilter.Status -eq 422 -and [string]$foreignFilter.Payload.error.code -eq 'invalid_filter_option'
        a_foreign_specification_is_refused = $foreignSpecification.Status -eq 422 -and [string]$foreignSpecification.Payload.error.code -eq 'invalid_specification'
        a_sheet_without_media_is_refused = $noMedia.Status -eq 422
        edit_permission_no_longer_requires_delete = $removerUpdates.Status -eq 403 -and $editorUpdates.Status -eq 200 -and $editorDeletes.Status -eq 403
        the_full_sheet_is_stored = $detail.Status -eq 200 -and [long]$detail.Payload.data.version -eq 2 -and [string]$detail.Payload.data.category_id -eq $categoryId -and [long]$detail.Payload.data.price_minor -eq 12345 -and [string]$detail.Payload.data.message_for_reviewer -eq 'Merci de verifier la notice.' -and @($detail.Payload.data.media).Count -ge 3 -and @($detail.Payload.data.filter_option_ids).Count -eq 1 -and @($detail.Payload.data.selected_specifications).Count -eq 1
        moderation_is_a_single_versioned_write = $firstModeration.Status -eq 200 -and [string]$firstModeration.Payload.data.product.status -eq 'active' -and $null -ne $firstModeration.Payload.data.product.published_at -and [string]$firstModeration.Payload.data.product.moderated_by -eq $adminId
        moderation_replay_is_exact = $replayModeration.Status -eq 200 -and [bool]$replayModeration.Payload.data.reused -and $replayConflict.Status -eq 409 -and [string]$replayConflict.Payload.error.code -eq 'idempotency_conflict'
        stale_version_is_rejected = $stale.Status -eq 409 -and [string]$stale.Payload.error.code -eq 'version_conflict'
        rejection_and_unpublication_keep_their_trace = $rejected.Status -eq 200 -and [string]$rejected.Payload.data.product.moderation_note -eq 'Non conforme.' -and $unpublished.Status -eq 200 -and [string]$unpublished.Payload.data.product.status -eq 'pending' -and $unknownStatus.Status -eq 422
        faq_lifecycle_is_native = $faqCreated.Status -eq 201 -and [int]$faqCreated.Payload.data.faq.display_order -eq 1 -and $faqReplay.Status -eq 201 -and [bool]$faqReplay.Payload.data.reused -and $faqUpdated.Status -eq 200 -and [long]$faqUpdated.Payload.data.faq.version -eq 2 -and $faqDeleted.Status -eq 200
        a_file_is_archived_never_erased = $fileDeleted.Status -eq 200 -and $fileArchived -eq 1
        sorting_never_hides_a_product = ($sortedTotals | Where-Object { $_ -ne $unsortedTotal }).Count -eq 0 -and $unsortedTotal -ge 2 -and $badSort.Status -eq 422
        in_house_products_have_their_own_permission = $inHouseByAdmin.Status -eq 200 -and [int]$inHouseByAdmin.Payload.meta.pagination.total -eq 0 -and $inHouseByEditor.Status -eq 403
        auxiliary_reads_are_native = $formOptions.Status -eq 200 -and @($formOptions.Payload.data.categories).Count -ge 2 -and $categoryFilters.Status -eq 200 -and @($categoryFilters.Payload.data).Count -eq 1 -and $categorySpecifications.Status -eq 200 -and @($categorySpecifications.Payload.data).Count -eq 1
        export_is_csv_and_permissioned = [int]$exportResponse.StatusCode -eq 200 -and $exportBody.Contains('public_id') -and $exportBody.Contains('net_income_minor') -and $exportByEditor.Status -eq 403
        next_admin_pages_preserve_current_design = [int]$screen.StatusCode -eq 200 -and $screen.Content.Contains('PRODUITS DE LA BOUTIQUE') -and [int]$inHouseScreen.StatusCode -eq 200 -and $inHouseScreen.Content.Contains('PRODUITS MAISON')
        a_sold_product_is_archived_never_erased = $soldDeleted.Status -eq 200 -and $soldStillThere -eq 1 -and $soldGone.Status -eq 404
        an_unsold_product_is_really_deleted = $freshDeleted.Status -eq 200 -and $freshErased -eq 0
        audit_and_safe_outbox_are_complete = [int]$journalParts[0] -ge 10 -and [int]$journalParts[1] -ge 10 -and [int]$journalParts[2] -eq 0
        legacy_routes_redirect_without_get_mutations = $legacyList.Status -eq 308 -and $legacyList.Location -eq "$WebBaseUrl/panel/admin/store-products" -and $legacyInHouse.Status -eq 308 -and $legacyInHouse.Location -eq "$WebBaseUrl/panel/admin/store-products/in-house" -and $legacyCreate.Status -eq 308 -and $legacyEdit.Status -eq 308 -and $legacyEdit.Location -eq "$WebBaseUrl/panel/admin/store-products?product=1" -and $legacyApprove.Status -eq 308 -and $legacyApprove.Location -eq "$WebBaseUrl/panel/admin/store-products?product=1" -and $legacyReject.Status -eq 308 -and $legacyUnpublish.Status -eq 308 -and $legacyDelete.Status -eq 308 -and $legacyFaqDelete.Status -eq 308 -and $legacyFileDelete.Status -eq 308 -and $legacyExcel.Status -eq 308 -and $legacySpecificationGet.Status -eq 308
        api_and_web_are_both_live = $apiLive -eq 200 -and $webLive -eq 200
    }

    $passed = -not ($assertions.Values -contains $false)
    $report = [ordered]@{
        schema_version = 1
        generated_at = (Get-Date).ToUniversalTime().ToString('o')
        passed = $passed
        evidence = @{
            migration_version = $migrationVersion
            source_faq_rows = [long]$sourceFaqs.row_count
            product_public_id = $productId
            sold_product_public_id = $soldProductId
            unsorted_total = $unsortedTotal
            sorted_totals = $sortedTotals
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
        "DELETE FROM commerce.sales WHERE product_id IN ('$productId'::uuid,'$soldProductId'::uuid);",
        "DELETE FROM commerce.order_items WHERE product_id IN ('$productId'::uuid,'$soldProductId'::uuid);",
        "DELETE FROM commerce.orders WHERE id='$orderId'::uuid;",
        "DELETE FROM commerce.product_files WHERE product_id IN ('$productId'::uuid,'$soldProductId'::uuid);",
        "DELETE FROM commerce.products WHERE creator_account_id='$sellerId'::uuid;",
        "DELETE FROM commerce.product_specification_categories WHERE specification_id IN ('$specificationId'::uuid,'$foreignSpecificationId'::uuid);",
        "DELETE FROM commerce.product_specifications WHERE id IN ('$specificationId'::uuid,'$foreignSpecificationId'::uuid);",
        "DELETE FROM commerce.product_filters WHERE id IN ('$filterId'::uuid,'$foreignFilterId'::uuid);",
        "DELETE FROM commerce.product_categories WHERE id IN ('$categoryId'::uuid,'$otherCategoryId'::uuid);",
        "DELETE FROM platform.outbox_events WHERE aggregate_type IN ('store_product','store_category','store_filter');",
        "DELETE FROM platform.audit_events WHERE actor_public_id IN ('$adminId'::uuid,'$editorId'::uuid,'$removerId'::uuid,'$strangerId'::uuid);",
        "DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$adminId'::uuid,'$editorId'::uuid,'$removerId'::uuid,'$strangerId'::uuid);",
        "DELETE FROM identity.accounts WHERE id IN ('$adminId'::uuid,'$editorId'::uuid,'$removerId'::uuid,'$strangerId'::uuid,'$sellerId'::uuid,'$buyerId'::uuid);",
        "DELETE FROM identity.roles WHERE id IN ('$adminRoleId'::uuid,'$editorRoleId'::uuid,'$removerRoleId'::uuid,'$strangerRoleId'::uuid,'$staffRoleId'::uuid);"
    )
    Invoke-Database ($cleanup -join ' ') | Out-Null
}
