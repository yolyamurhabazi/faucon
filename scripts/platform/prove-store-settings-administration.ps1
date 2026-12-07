#requires -Version 7.0
<#
    Preuve de la tranche T11 d'admin/store : les reglages de la boutique et la
    selection des produits mis en avant. Elle clot le domaine.

    La source rangeait ses dix reglages dans une seule valeur JSON d'une ligne
    de `settings`, dupliquee par langue : rien n'etait type, un pourcentage et
    un booleen partageaient le meme sac de chaines, et une cle mal
    orthographiee etait silencieusement ignoree. Elle acceptait aussi
    n'importe quelle chaine comme URL de suivi, y compris un `javascript:`,
    une boutique qui n'autorisait aucun type de produit, et une adresse
    facultative jamais demandee.

    La cible fait de chaque reglage une colonne typee et bornee, et exprime
    les taux en points de base, comme partout ailleurs dans le schema : 550
    vaut 5,5 %, ce que la source ne pouvait pas stocker.
#>
param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/store-settings-administration-v3.json',
    [string]$Distribution = 'Ubuntu',
    [string]$Database = 'lms_v3'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath

$adminId = [guid]::NewGuid().ToString()
$featurerId = [guid]::NewGuid().ToString()
$strangerId = [guid]::NewGuid().ToString()
$sellerId = [guid]::NewGuid().ToString()
$adminRoleId = [guid]::NewGuid().ToString()
$featurerRoleId = [guid]::NewGuid().ToString()
$strangerRoleId = [guid]::NewGuid().ToString()
$sessionId = [guid]::NewGuid().ToString()
$featurerSessionId = [guid]::NewGuid().ToString()
$strangerSessionId = [guid]::NewGuid().ToString()
$categoryId = [guid]::NewGuid().ToString()
$publishedId = [guid]::NewGuid().ToString()
$otherPublishedId = [guid]::NewGuid().ToString()
$draftId = [guid]::NewGuid().ToString()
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
        'psql', '-h', '127.0.0.1', '-p', '54320', '-U', 'lms', '-d', $Database,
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
    # Une reponse non JSON est legitime ici : un 405 de Go rend du texte brut.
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

function New-SettingsBody {
    param(
        [int]$Version, [bool]$Storefront = $true, [int]$Virtual = 1500, [int]$Physical = 2000,
        [int]$Tax = 550, [bool]$AllowVirtual = $true, [bool]$AllowPhysical = $true,
        [string]$Tracking = 'https://suivi.example.test/colis', [bool]$ShowAddress = $true,
        [bool]$OptionalAddress = $true, [bool]$Reviews = $true
    )
    $body = [ordered]@{
        version = $Version
        storefront_enabled = $Storefront
        virtual_commission_basis_points = $Virtual
        physical_commission_basis_points = $Physical
        tax_basis_points = $Tax
        allow_virtual_products = $AllowVirtual
        allow_physical_products = $AllowPhysical
        show_address_in_cart = $ShowAddress
        address_is_optional = $OptionalAddress
        reviews_enabled = $Reviews
    }
    if ($Tracking) { $body.shipping_tracking_url = $Tracking }
    $body | ConvertTo-Json -Compress
}

$session = New-SessionSecret
$csrf = New-SessionSecret
$cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"
$featurerSession = New-SessionSecret
$featurerCsrf = New-SessionSecret
$featurerCookie = "lms_session_v3=$($featurerSession.Raw); lms_csrf_v3=$($featurerCsrf.Raw)"
$strangerSession = New-SessionSecret
$strangerCsrf = New-SessionSecret
$strangerCookie = "lms_session_v3=$($strangerSession.Raw); lms_csrf_v3=$($strangerCsrf.Raw)"

$catalog = Get-Content -Raw (Join-Path $root 'docs/migration-v3/data-catalog.mysql.json') | ConvertFrom-Json
$sourceSettings = $catalog.tables | Where-Object table -eq 'settings'

# Les reglages sont un singleton : la preuve restaure son etat de depart.
$initialState = Invoke-Database @"
SELECT storefront_enabled::text||'|'||virtual_commission_basis_points::text||'|'||physical_commission_basis_points::text
    ||'|'||tax_basis_points::text||'|'||allow_virtual_products::text||'|'||allow_physical_products::text
    ||'|'||COALESCE(shipping_tracking_url,'')||'|'||show_address_in_cart::text||'|'||address_is_optional::text
    ||'|'||reviews_enabled::text||'|'||administration_version::text
FROM commerce.store_settings WHERE id=1;
"@ -Scalar
$initialParts = $initialState -split '\|'

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
    ('$adminId'::uuid,'store-settings-admin-$suffix@example.test','Administrateur Reglages QA','active',true),
    ('$featurerId'::uuid,'store-settings-featurer-$suffix@example.test','Metteur en avant QA','active',true),
    ('$strangerId'::uuid,'store-settings-stranger-$suffix@example.test','Curieux Reglages QA','active',true),
    ('$sellerId'::uuid,'store-settings-seller-$suffix@example.test','Vendeur Reglages QA','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES
    ('$adminId'::uuid,1),('$featurerId'::uuid,1),('$strangerId'::uuid,1),('$sellerId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES
    ('$adminRoleId'::uuid,$legacyId,'qa_store_settings_$suffix',false),
    ('$featurerRoleId'::uuid,$($legacyId - 1),'qa_store_featured_$suffix',false),
    ('$strangerRoleId'::uuid,$($legacyId - 2),'qa_store_settings_stranger_$suffix',false);
-- Le role complet porte les deux permissions.
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
    SELECT $($legacyId - 100)-row_number() OVER(),'$adminRoleId'::uuid,id,true FROM identity.permissions
    WHERE code IN ('admin_store_settings','admin_store_featured_products');
-- Le role restreint ne porte que la mise en avant : les reglages et l'etagere
-- sont deux droits distincts, et la source les separait deja.
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
    SELECT $($legacyId - 200)-row_number() OVER(),'$featurerRoleId'::uuid,id,true FROM identity.permissions
    WHERE code='admin_store_featured_products';
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES
    ('$adminId'::uuid,'$adminRoleId'::uuid,true),
    ('$featurerId'::uuid,'$featurerRoleId'::uuid,true),
    ('$strangerId'::uuid,'$strangerRoleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
    ('$sessionId'::uuid,'$adminId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
    ('$featurerSessionId'::uuid,'$featurerId'::uuid,decode('$($featurerSession.Hash)','hex'),decode('$($featurerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
    ('$strangerSessionId'::uuid,'$strangerId'::uuid,decode('$($strangerSession.Hash)','hex'),decode('$($strangerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO commerce.product_categories(id,slug,enabled,display_order,icon,created_by)
    VALUES('$categoryId'::uuid,'qa-settings-category-$suffix',true,1,'shopping-bag','$adminId'::uuid);
INSERT INTO commerce.product_category_translations(category_id,locale,title,subtitle)
    VALUES('$categoryId'::uuid,'fr','Rayon reglages QA $suffix','Sous-titre QA');
INSERT INTO commerce.products(id,creator_account_id,category_id,slug,product_type,status,currency,price_minor,unlimited_inventory,published_at,created_at,updated_at) VALUES
    ('$publishedId'::uuid,'$sellerId'::uuid,'$categoryId'::uuid,'qa-settings-published-$suffix','virtual','active','EUR',4900,true,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
    ('$otherPublishedId'::uuid,'$sellerId'::uuid,'$categoryId'::uuid,'qa-settings-other-$suffix','virtual','active','EUR',7900,true,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
    ('$draftId'::uuid,'$sellerId'::uuid,'$categoryId'::uuid,'qa-settings-draft-$suffix','virtual','draft','EUR',2900,true,NULL,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO commerce.product_translations(product_id,locale,title,summary,description) VALUES
    ('$publishedId'::uuid,'fr','Produit publie QA $suffix','Resume','Description'),
    ('$otherPublishedId'::uuid,'fr','Autre produit publie QA $suffix','Resume','Description'),
    ('$draftId'::uuid,'fr','Produit brouillon QA $suffix','Resume','Description');
"@ | Out-Null

    $migrationVersion = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)
    $singletonRows = [int](Invoke-Database 'SELECT count(*)::int FROM commerce.store_settings;' -Scalar)
    $typedColumns = [int](Invoke-Database @"
SELECT count(*)::int FROM information_schema.columns
WHERE table_schema='commerce' AND table_name='store_settings'
  AND column_name IN ('storefront_enabled','virtual_commission_basis_points','physical_commission_basis_points',
    'tax_basis_points','allow_virtual_products','allow_physical_products','shipping_tracking_url',
    'show_address_in_cart','address_is_optional','reviews_enabled');
"@ -Scalar)
    $guards = [int](Invoke-Database @"
SELECT count(*)::int FROM pg_constraint
WHERE conrelid='commerce.store_settings'::regclass
  AND conname IN ('commerce_store_settings_sells_something','commerce_store_settings_address_consistent');
"@ -Scalar)

    # Lectures refusees.
    $anonymous = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-settings"
    $forbidden = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-settings" -Cookie $strangerCookie

    $initial = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-settings" -Cookie $cookie
    $version = [int]$initial.Payload.data.settings.version

    # Les deux droits sont distincts : le metteur en avant ne regle rien.
    $featurerReadsSettings = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-settings" -Cookie $featurerCookie
    $featurerWritesSettings = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-settings" -Cookie $featurerCookie -Csrf $featurerCsrf.Raw -Key $keys[0] `
        -Body (New-SettingsBody -Version $version)
    $featurerReadsShelf = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/store-settings/featured-products" -Cookie $featurerCookie

    # Ecriture valide : un taux fractionnaire s'exprime en points de base.
    $updated = Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/store-settings" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[1] `
        -Body (New-SettingsBody -Version $version)
    $newVersion = [int]$updated.Payload.data.settings.version

    # Rejeu exact, conflit de cle, version perimee.
    $replayKey = $keys[2]
    $firstReplay = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-settings" -Cookie $cookie -Csrf $csrf.Raw -Key $replayKey `
        -Body (New-SettingsBody -Version $newVersion -Tax 600)
    $secondReplay = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-settings" -Cookie $cookie -Csrf $csrf.Raw -Key $replayKey `
        -Body (New-SettingsBody -Version $newVersion -Tax 600)
    $keyConflict = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-settings" -Cookie $cookie -Csrf $csrf.Raw -Key $replayKey `
        -Body (New-SettingsBody -Version $newVersion -Tax 700)
    $stale = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-settings" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[3] `
        -Body (New-SettingsBody -Version $version -Tax 800)
    $currentVersion = [int]$firstReplay.Payload.data.settings.version

    # Entrees que la source acceptait.
    $negativeRate = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-settings" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[4] `
        -Body (New-SettingsBody -Version $currentVersion -Virtual -1)
    $rateOverHundred = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-settings" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[5] `
        -Body (New-SettingsBody -Version $currentVersion -Tax 10001)
    $noProductType = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-settings" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[6] `
        -Body (New-SettingsBody -Version $currentVersion -AllowVirtual $false -AllowPhysical $false)
    $optionalHidden = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-settings" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[7] `
        -Body (New-SettingsBody -Version $currentVersion -ShowAddress $false -OptionalAddress $true)
    $javascriptURL = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-settings" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[8] `
        -Body (New-SettingsBody -Version $currentVersion -Tracking 'javascript:alert(1)')
    $relativeURL = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-settings" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[9] `
        -Body (New-SettingsBody -Version $currentVersion -Tracking '/suivi')
    $unknownKey = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/store-settings" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[10] `
        -Body '{"version":' + $currentVersion + ',"storefront_enabled":true,"exchangeable_unit":"point"}'

    # Mise en avant : seul un produit publie est eligible.
    $featureDraft = Invoke-JsonRequest PUT "$ApiBaseUrl/api/v3/admin/store-settings/featured-products" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[11] `
        -Body (@{ product_ids = @($draftId) } | ConvertTo-Json -Compress)
    $featureRepeated = Invoke-JsonRequest PUT "$ApiBaseUrl/api/v3/admin/store-settings/featured-products" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[12] `
        -Body (@{ product_ids = @($publishedId, $publishedId) } | ConvertTo-Json -Compress)
    $featureKey = $keys[13]
    $featured = Invoke-JsonRequest PUT "$WebBaseUrl/api/v3/admin/store-settings/featured-products" -Cookie $cookie -Csrf $csrf.Raw -Key $featureKey `
        -Body (@{ product_ids = @($publishedId, $otherPublishedId) } | ConvertTo-Json -Compress)
    $featureReplay = Invoke-JsonRequest PUT "$ApiBaseUrl/api/v3/admin/store-settings/featured-products" -Cookie $cookie -Csrf $csrf.Raw -Key $featureKey `
        -Body (@{ product_ids = @($publishedId, $otherPublishedId) } | ConvertTo-Json -Compress)
    # La reorganisation est atomique : l'ordre intermediaire n'a pas a etre valide.
    $reordered = Invoke-JsonRequest PUT "$ApiBaseUrl/api/v3/admin/store-settings/featured-products" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[14] `
        -Body (@{ product_ids = @($otherPublishedId, $publishedId) } | ConvertTo-Json -Compress)
    $shelf = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/store-settings/featured-products?search=Produit" -Cookie $cookie
    $emptied = Invoke-JsonRequest PUT "$ApiBaseUrl/api/v3/admin/store-settings/featured-products" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[15] `
        -Body (@{ product_ids = @() } | ConvertTo-Json -Compress)

    $screen = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/store-settings" -Headers @{ Cookie = $cookie }

    # Journal sans donnee personnelle ni URL de suivi.
    $journal = Invoke-Database @"
SELECT (SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type='store_settings')::text
    ||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='store_settings')::text
    ||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='store_settings'
        AND payload::text ILIKE '%suivi.example.test%')::text;
"@ -Scalar
    $journalParts = $journal -split '\|'

    $legacySettings = Get-RedirectResult '/admin/store/settings'
    $legacyFeatured = Get-RedirectResult '/admin/store/featured-products'

    $apiLive = (Invoke-WebRequest -UseBasicParsing "$ApiBaseUrl/health/live").StatusCode
    $webLive = (Invoke-WebRequest -UseBasicParsing "$WebBaseUrl/api/health").StatusCode

    $assertions = [ordered]@{
        source_catalog_is_exact = $catalog.exact_counts -and [string]$sourceSettings.row_count_kind -eq 'exact'
        migration_117_applied = $migrationVersion -ge 117
        the_settings_are_a_typed_singleton = $singletonRows -eq 1 -and $typedColumns -eq 10 -and $guards -eq 2
        anonymous_administration_rejected = $anonymous.Status -eq 401
        permission_is_required = $forbidden.Status -eq 403
        settings_and_shelf_are_two_distinct_rights = $featurerReadsSettings.Status -eq 403 -and $featurerWritesSettings.Status -eq 403 -and $featurerReadsShelf.Status -eq 200
        a_fractional_rate_is_expressible = $updated.Status -eq 200 -and [int]$updated.Payload.data.settings.tax_basis_points -eq 550 -and [int]$updated.Payload.data.settings.virtual_commission_basis_points -eq 1500
        the_author_is_traced = [string]$updated.Payload.data.settings.updated_by -eq $adminId -and $newVersion -eq $version + 1
        replay_is_exact_and_conflicts_are_refused = $secondReplay.Status -eq 200 -and [bool]$secondReplay.Payload.data.reused -and $keyConflict.Status -eq 409 -and [string]$keyConflict.Payload.error.code -eq 'idempotency_conflict' -and $stale.Status -eq 409 -and [string]$stale.Payload.error.code -eq 'version_conflict'
        a_rate_outside_zero_to_hundred_is_refused = $negativeRate.Status -eq 422 -and $rateOverHundred.Status -eq 422
        a_store_selling_nothing_is_refused = $noProductType.Status -eq 422
        an_optional_address_never_asked_is_refused = $optionalHidden.Status -eq 422
        a_tracking_url_must_be_http = $javascriptURL.Status -eq 422 -and $relativeURL.Status -eq 422
        an_unknown_key_is_refused_not_ignored = $unknownKey.Status -eq 422
        only_a_published_product_is_featurable = $featureDraft.Status -eq 422 -and [string]$featureDraft.Payload.error.code -eq 'invalid_product' -and $featureRepeated.Status -eq 422
        the_shelf_keeps_its_order = $featured.Status -eq 200 -and @($featured.Payload.data.featured_products).Count -eq 2 -and [string]$featured.Payload.data.featured_products[0].public_id -eq $publishedId -and [int]$featured.Payload.data.featured_products[0].display_order -eq 1
        reordering_is_atomic = $reordered.Status -eq 200 -and [string]$reordered.Payload.data.featured_products[0].public_id -eq $otherPublishedId -and [int]$reordered.Payload.data.featured_products[0].display_order -eq 1
        shelf_replay_is_exact = $featureReplay.Status -eq 200 -and [bool]$featureReplay.Payload.data.reused
        the_shelf_offers_only_published_products = $shelf.Status -eq 200 -and @($shelf.Payload.data.product_options | Where-Object public_id -eq $draftId).Count -eq 0 -and @($shelf.Payload.data.product_options | Where-Object public_id -eq $publishedId).Count -eq 1
        an_empty_selection_empties_the_shelf = $emptied.Status -eq 200 -and @($emptied.Payload.data.featured_products).Count -eq 0
        next_admin_page_preserves_current_design = [int]$screen.StatusCode -eq 200 -and $screen.Content.Contains('RÉGLAGES DE LA BOUTIQUE')
        audit_and_safe_outbox_are_complete = [int]$journalParts[0] -ge 5 -and [int]$journalParts[1] -ge 5 -and [int]$journalParts[2] -eq 0
        legacy_routes_redirect = $legacySettings.Status -eq 308 -and $legacySettings.Location -eq "$WebBaseUrl/panel/admin/store-settings" -and $legacyFeatured.Status -eq 308 -and $legacyFeatured.Location -eq "$WebBaseUrl/panel/admin/store-settings"
        api_and_web_are_both_live = $apiLive -eq 200 -and $webLive -eq 200
    }

    $passed = -not ($assertions.Values -contains $false)
    $report = [ordered]@{
        schema_version = 1
        generated_at = (Get-Date).ToUniversalTime().ToString('o')
        passed = $passed
        evidence = @{
            migration_version = $migrationVersion
            typed_columns = $typedColumns
            declarative_guards = $guards
            initial_version = $version
            final_version = $currentVersion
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
    # Les reglages sont un singleton : la preuve restaure l'etat trouve.
    $restore = "UPDATE commerce.store_settings SET storefront_enabled=$($initialParts[0]),"
    $restore += "virtual_commission_basis_points=$($initialParts[1]),physical_commission_basis_points=$($initialParts[2]),"
    $restore += "tax_basis_points=$($initialParts[3]),allow_virtual_products=$($initialParts[4]),"
    $restore += "allow_physical_products=$($initialParts[5]),"
    if ($initialParts[6]) { $restore += "shipping_tracking_url='$($initialParts[6])'," } else { $restore += 'shipping_tracking_url=NULL,' }
    $restore += "show_address_in_cart=$($initialParts[7]),address_is_optional=$($initialParts[8]),"
    $restore += "reviews_enabled=$($initialParts[9]),administration_version=$($initialParts[10]),updated_by=NULL WHERE id=1;"
    $cleanup = @(
        'DELETE FROM commerce.store_featured_products;',
        $restore,
        "DELETE FROM commerce.products WHERE creator_account_id='$sellerId'::uuid;",
        "DELETE FROM commerce.product_categories WHERE id='$categoryId'::uuid;",
        "DELETE FROM platform.outbox_events WHERE aggregate_type IN ('store_settings','store_category');",
        "DELETE FROM platform.audit_events WHERE actor_public_id IN ('$adminId'::uuid,'$featurerId'::uuid,'$strangerId'::uuid);",
        "DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$adminId'::uuid,'$featurerId'::uuid,'$strangerId'::uuid);",
        "DELETE FROM identity.accounts WHERE id IN ('$adminId'::uuid,'$featurerId'::uuid,'$strangerId'::uuid,'$sellerId'::uuid);",
        "DELETE FROM identity.roles WHERE id IN ('$adminRoleId'::uuid,'$featurerRoleId'::uuid,'$strangerRoleId'::uuid);"
    )
    Invoke-Database ($cleanup -join ' ') | Out-Null
}
