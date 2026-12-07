#requires -Version 7.0
<#
    Preuve de la tranche J1 d'admin/jobs : les categories d'offres d'emploi.
    C'est la premiere tranche du domaine.

    Quatre defauts de la source sont corriges ici, et chacun a son assertion.

    1. La suppression n'interrogeait aucune dependance. Supprimer une
       categorie effacait ses sous-categories en cascade et laissait les
       offres rattachees sans categorie. La cible refuse en 409.
    2. La position d'affichage etait calculee par `count(*) + 1` : deux
       creations simultanees recevaient la meme. La cible la tient d'une
       contrainte unique differable par parent.
    3. `JobsCategoryController@search` n'appelait jamais `authorize()` : tout
       compte d'administration lisait les titres des categories. La liste de
       choix qui la remplace exige `admin_jobs_categories`.
    4. Le sous-titre d'une sous-categorie etait lu sans validation, alors que
       celui de la categorie etait obligatoire. La cible l'exige aux deux
       niveaux.

    La profondeur de l'arbre n'etait bornee par rien : la cible la borne a
    deux niveaux par un declencheur de la base, teste ici en SQL direct.
#>
param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/job-category-administration-v3.json',
    [string]$Distribution = 'Ubuntu',
    [string]$Database = 'lms_v3_test'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath

$adminId = [guid]::NewGuid().ToString()
$strangerId = [guid]::NewGuid().ToString()
$employerId = [guid]::NewGuid().ToString()
$adminRoleId = [guid]::NewGuid().ToString()
$strangerRoleId = [guid]::NewGuid().ToString()
$sessionId = [guid]::NewGuid().ToString()
$strangerSessionId = [guid]::NewGuid().ToString()
$jobId = [guid]::NewGuid().ToString()
$keys = 1..24 | ForEach-Object { [guid]::NewGuid().ToString() }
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

# Test-DatabaseRefusal attend l'echec : c'est la garde de la base qu'on mesure.
function Test-DatabaseRefusal {
    param([string]$Sql)
    $arguments = @(
        '-d', $Distribution, '--', 'env', 'PGPASSWORD=lms_local_only_change_me',
        'psql', '-h', '127.0.0.1', '-p', '54320', '-U', 'lms', '-d', $Database,
        '-v', 'ON_ERROR_STOP=1', '-q', '-c', $Sql
    )
    & wsl.exe @arguments *> $null
    $LASTEXITCODE -ne 0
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

function New-CategoryBody {
    param(
        [string]$Title,
        [string]$Subtitle = 'Sous-titre QA',
        [string]$Icon = 'jobs/qa/categorie.svg',
        [bool]$Active = $true,
        [int]$Version = 0,
        [string]$SeoTitle = '',
        [string]$SeoDescription = '',
        [array]$Children = @()
    )
    $body = [ordered]@{}
    if ($Version -gt 0) { $body.version = $Version }
    $body.locale = 'fr'
    $body.title = $Title
    $body.subtitle = $Subtitle
    $body.icon_path = $Icon
    $body.active = $Active
    $body.bottom_seo_title = $SeoTitle
    $body.bottom_seo_description = $SeoDescription
    $body.sub_categories = @($Children)
    $body | ConvertTo-Json -Compress -Depth 6
}

function New-ChildBody {
    param([string]$Title, [string]$PublicId = '', [string]$Subtitle = 'Sous-titre enfant QA', [string]$Icon = 'jobs/qa/enfant.svg')
    $child = [ordered]@{}
    if ($PublicId) { $child.public_id = $PublicId }
    $child.title = $Title
    $child.subtitle = $Subtitle
    $child.icon_path = $Icon
    $child.active = $true
    $child
}

$session = New-SessionSecret
$csrf = New-SessionSecret
$cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"
$strangerSession = New-SessionSecret
$strangerCsrf = New-SessionSecret
$strangerCookie = "lms_session_v3=$($strangerSession.Raw); lms_csrf_v3=$($strangerCsrf.Raw)"

$catalog = Get-Content -Raw (Join-Path $root 'docs/migration-v3/data-catalog.mysql.json') | ConvertFrom-Json
$sourceCategories = $catalog.tables | Where-Object table -eq 'job_categories'
$sourceTranslations = $catalog.tables | Where-Object table -eq 'job_category_translations'

# Empreinte des lignes deja presentes : la preuve ne doit en changer aucune.
$fingerprintSql = @"
SELECT count(*)::text||'|'||COALESCE(md5(string_agg(category.id::text||':'||category.display_order::text,',' ORDER BY category.id)),'vide')
FROM professional.job_categories category;
"@
$initialFingerprint = Invoke-Database $fingerprintSql -Scalar

$categoryId = ''
$otherCategoryId = ''

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
    ('$adminId'::uuid,'job-category-admin-$suffix@example.test','Administrateur Categories QA','active',true),
    ('$strangerId'::uuid,'job-category-stranger-$suffix@example.test','Curieux Categories QA','active',true),
    ('$employerId'::uuid,'job-category-employer-$suffix@example.test','Employeur Categories QA','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES
    ('$adminId'::uuid,1),('$strangerId'::uuid,1),('$employerId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES
    ('$adminRoleId'::uuid,$legacyId,'qa_job_categories_$suffix',false),
    ('$strangerRoleId'::uuid,$($legacyId - 1),'qa_job_categories_stranger_$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
    SELECT $($legacyId - 100)-row_number() OVER(),'$adminRoleId'::uuid,id,true FROM identity.permissions
    WHERE code='admin_jobs_categories';
-- Le curieux porte une autre permission d'emploi : il est administrateur, et
-- la source lui laissait pourtant lire les categories.
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
    SELECT $($legacyId - 200)-row_number() OVER(),'$strangerRoleId'::uuid,id,true FROM identity.permissions
    WHERE code='admin_jobs_lists';
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES
    ('$adminId'::uuid,'$adminRoleId'::uuid,true),
    ('$strangerId'::uuid,'$strangerRoleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
    ('$sessionId'::uuid,'$adminId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
    ('$strangerSessionId'::uuid,'$strangerId'::uuid,decode('$($strangerSession.Hash)','hex'),decode('$($strangerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
"@ | Out-Null

    $migrationVersion = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)
    $orderGuard = [int](Invoke-Database @"
SELECT count(*)::int FROM pg_constraint
WHERE conrelid='professional.job_categories'::regclass
  AND conname IN ('professional_job_category_order_unique','professional_job_category_order_valid')
  AND (conname<>'professional_job_category_order_unique' OR condeferrable);
"@ -Scalar)
    $depthGuard = [int](Invoke-Database @"
SELECT count(*)::int FROM pg_trigger
WHERE tgrelid='professional.job_categories'::regclass AND NOT tgisinternal
  AND tgname='professional_job_categories_depth_bounded';
"@ -Scalar)
    $seoColumns = [int](Invoke-Database @"
SELECT count(*)::int FROM information_schema.columns
WHERE table_schema='professional' AND table_name='job_category_translations'
  AND column_name IN ('bottom_seo_title','bottom_seo_description');
"@ -Scalar)

    # Lectures refusees : l'anonyme, puis l'administrateur sans la permission.
    $anonymous = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/job-categories"
    $forbiddenList = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/job-categories" -Cookie $strangerCookie
    # La recherche de la source n'avait aucun controle : son remplacement en a un.
    $forbiddenOptions = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/job-categories/options" -Cookie $strangerCookie

    # Creation : deux categories de suite recoivent deux positions distinctes.
    $created = Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/job-categories" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] `
        -Body (New-CategoryBody -Title "Technologie QA $suffix" -SeoTitle "SEO bas de page QA $suffix" -SeoDescription 'Texte SEO de bas de page QA.' `
            -Children @((New-ChildBody -Title "Developpement QA $suffix"), (New-ChildBody -Title "Reseaux QA $suffix")))
    $categoryId = [string]$created.Payload.data.category.public_id
    $otherCreated = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/job-categories" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[1] `
        -Body (New-CategoryBody -Title "Industrie QA $suffix")
    $otherCategoryId = [string]$otherCreated.Payload.data.category.public_id

    $detail = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/job-categories/$categoryId" -Cookie $cookie
    $firstChildId = [string]$detail.Payload.data.sub_categories[0].public_id
    $secondChildId = [string]$detail.Payload.data.sub_categories[1].public_id
    $version = [int]$detail.Payload.data.version

    # La base borne l'arbre a deux niveaux : un petit-enfant est refuse.
    $depthRefused = Test-DatabaseRefusal @"
INSERT INTO professional.job_categories(parent_id,icon_path,display_order,active)
VALUES('$firstChildId'::uuid,'jobs/qa/trop-profond.svg',1,true);
"@
    # Et la position reste unique par parent.
    $orderRefused = Test-DatabaseRefusal @"
INSERT INTO professional.job_categories(parent_id,icon_path,display_order,active)
VALUES('$categoryId'::uuid,'jobs/qa/doublon.svg',1,true);
"@

    # Rejeu exact, conflit de cle, version perimee.
    $replayKey = $keys[2]
    $firstReplay = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/job-categories/$categoryId" -Cookie $cookie -Csrf $csrf.Raw -Key $replayKey `
        -Body (New-CategoryBody -Title "Technologie QA $suffix" -Version $version -SeoTitle "SEO bas de page QA $suffix" `
            -Children @((New-ChildBody -Title "Developpement QA $suffix" -PublicId $firstChildId), (New-ChildBody -Title "Reseaux QA $suffix" -PublicId $secondChildId)))
    $secondReplay = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/job-categories/$categoryId" -Cookie $cookie -Csrf $csrf.Raw -Key $replayKey `
        -Body (New-CategoryBody -Title "Technologie QA $suffix" -Version $version -SeoTitle "SEO bas de page QA $suffix" `
            -Children @((New-ChildBody -Title "Developpement QA $suffix" -PublicId $firstChildId), (New-ChildBody -Title "Reseaux QA $suffix" -PublicId $secondChildId)))
    $keyConflict = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/job-categories/$categoryId" -Cookie $cookie -Csrf $csrf.Raw -Key $replayKey `
        -Body (New-CategoryBody -Title "Technologie QA renommee $suffix" -Version ([int]$firstReplay.Payload.data.category.version))
    $stale = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/job-categories/$categoryId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[3] `
        -Body (New-CategoryBody -Title "Technologie QA perimee $suffix" -Version $version)
    $currentVersion = [int]$firstReplay.Payload.data.category.version

    # Validations que la source n'avait pas.
    $childWithoutSubtitle = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/job-categories/$categoryId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[4] `
        -Body (New-CategoryBody -Title "Technologie QA $suffix" -Version $currentVersion `
            -Children @((New-ChildBody -Title "Developpement QA $suffix" -PublicId $firstChildId -Subtitle 'ab')))
    $shortTitle = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/job-categories" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[5] `
        -Body (New-CategoryBody -Title 'ab')
    $withoutIcon = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/job-categories" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[6] `
        -Body (New-CategoryBody -Title "Sans icone QA $suffix" -Icon '')
    # Une sous-categorie d'une autre branche ne peut pas etre adoptee.
    $foreignChild = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/job-categories/$otherCategoryId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[7] `
        -Body (New-CategoryBody -Title "Industrie QA $suffix" -Version ([int]$otherCreated.Payload.data.category.version) `
            -Children @((New-ChildBody -Title "Developpement vole QA $suffix" -PublicId $firstChildId)))

    # La branche est posee entiere : l'enfant absent de l'envoi est retire, et
    # les positions sont renumerotees sans trou.
    $pruned = Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/job-categories/$categoryId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[8] `
        -Body (New-CategoryBody -Title "Technologie QA $suffix" -Version $currentVersion -SeoTitle "SEO bas de page QA $suffix" `
            -Children @((New-ChildBody -Title "Reseaux QA $suffix" -PublicId $secondChildId)))
    $prunedVersion = [int]$pruned.Payload.data.category.version

    # Une offre s'accroche a la sous-categorie restante.
    Invoke-Database @"
INSERT INTO professional.jobs(id,creator_id,category_id,slug,status,work_arrangement,payment_type,payment_period,currency)
VALUES('$jobId'::uuid,'$employerId'::uuid,'$secondChildId'::uuid,'qa-offre-$suffix','published','remote','fixed_amount','month','EUR');
"@ | Out-Null

    # Retirer une sous-categorie qui porte une offre est refuse : la source
    # l'effacait en cascade et laissait l'offre sans categorie.
    $prunedWhileUsed = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/job-categories/$categoryId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[9] `
        -Body (New-CategoryBody -Title "Technologie QA $suffix" -Version $prunedVersion)
    # Et supprimer la categorie qui la porte l'est aussi.
    $deleteWhileUsed = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/job-categories/$categoryId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[10] `
        -Body (@{ version = $prunedVersion } | ConvertTo-Json -Compress)

    $listing = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/job-categories?search=QA+$suffix&page=1" -Cookie $cookie
    $listed = $listing.Payload.data | Where-Object public_id -eq $categoryId
    $options = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/job-categories/options" -Cookie $cookie

    # L'offre partie, la branche se vide, puis la categorie se supprime.
    Invoke-Database "DELETE FROM professional.jobs WHERE id='$jobId'::uuid;" | Out-Null
    $emptied = Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/job-categories/$categoryId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[11] `
        -Body (New-CategoryBody -Title "Technologie QA $suffix" -Version $prunedVersion)
    $deleted = Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/admin/job-categories/$categoryId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[12] `
        -Body (@{ version = [int]$emptied.Payload.data.category.version } | ConvertTo-Json -Compress)
    # Le rejeu reutilise la meme cle : c'est ce qui en fait un rejeu.
    $deletedTwice = Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/job-categories/$categoryId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[12] `
        -Body (@{ version = [int]$emptied.Payload.data.category.version } | ConvertTo-Json -Compress)
    $categoryId = ''

    $screen = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/job-categories" -Headers @{ Cookie = $cookie }

    # Journal : ni titre, ni sous-titre, ni contenu SEO dans les charges.
    $journal = Invoke-Database @"
SELECT (SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type='job_category')::text
    ||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='job_category')::text
    ||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='job_category'
        AND (payload::text ILIKE '%Technologie%' OR payload::text ILIKE '%SEO bas de page%'
          OR payload::text ILIKE '%Sous-titre%' OR payload::text ILIKE '%categorie.svg%'))::text
    ||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid
        AND resource_type='job_category' AND context->>'contains_private_data'<>'false')::text;
"@ -Scalar
    $journalParts = $journal -split '\|'

    # Les sept anciennes URL, dont la mutation par GET.
    $rowsBeforeRedirect = [int](Invoke-Database 'SELECT count(*)::int FROM professional.job_categories;' -Scalar)
    $legacyIndex = Get-RedirectResult '/admin/jobs/categories'
    $legacyCreate = Get-RedirectResult '/admin/jobs/categories/create'
    $legacySearch = Get-RedirectResult '/admin/jobs/categories/search'
    $legacyStore = Get-RedirectResult '/admin/jobs/categories/store'
    $legacyEdit = Get-RedirectResult "/admin/jobs/categories/$otherCategoryId/edit"
    $legacyUpdate = Get-RedirectResult "/admin/jobs/categories/$otherCategoryId/update"
    $legacyDelete = Get-RedirectResult "/admin/jobs/categories/$otherCategoryId/delete"
    $rowsAfterRedirect = [int](Invoke-Database 'SELECT count(*)::int FROM professional.job_categories;' -Scalar)

    $apiLive = (Invoke-WebRequest -UseBasicParsing "$ApiBaseUrl/health/live").StatusCode
    $webLive = (Invoke-WebRequest -UseBasicParsing "$WebBaseUrl/api/health").StatusCode

    $assertions = [ordered]@{
        source_catalog_is_exact = $catalog.exact_counts -and [string]$sourceCategories.row_count_kind -eq 'exact' -and [string]$sourceTranslations.row_count_kind -eq 'exact'
        migration_118_applied = $migrationVersion -ge 118
        the_order_is_unique_per_parent_and_deferrable = $orderGuard -eq 2
        the_tree_is_bounded_to_two_levels = $depthGuard -eq 1 -and $depthRefused
        a_duplicate_position_is_refused_by_the_database = $orderRefused
        the_bottom_seo_fields_exist = $seoColumns -eq 2
        anonymous_administration_rejected = $anonymous.Status -eq 401
        permission_is_required_for_the_listing = $forbiddenList.Status -eq 403
        the_unguarded_search_is_replaced_by_a_guarded_read = $forbiddenOptions.Status -eq 403 -and $options.Status -eq 200
        creation_assigns_a_free_position = $created.Status -eq 201 -and $otherCreated.Status -eq 201 -and [int]$created.Payload.data.category.display_order -ge 1 -and [int]$otherCreated.Payload.data.category.display_order -eq ([int]$created.Payload.data.category.display_order + 1)
        the_children_are_created_in_order = @($detail.Payload.data.sub_categories).Count -eq 2 -and [int]$detail.Payload.data.sub_categories[0].display_order -eq 1 -and [int]$detail.Payload.data.sub_categories[1].display_order -eq 2
        the_bottom_seo_content_survives = [string]$detail.Payload.data.bottom_seo_title -eq "SEO bas de page QA $suffix" -and [string]$detail.Payload.data.bottom_seo_description -eq 'Texte SEO de bas de page QA.'
        replay_is_exact_and_conflicts_are_refused = $secondReplay.Status -eq 200 -and [bool]$secondReplay.Payload.data.reused -and $keyConflict.Status -eq 409 -and [string]$keyConflict.Payload.error.code -eq 'idempotency_conflict' -and $stale.Status -eq 409 -and [string]$stale.Payload.error.code -eq 'version_conflict'
        a_sub_category_subtitle_is_required_too = $childWithoutSubtitle.Status -eq 422
        a_title_and_an_icon_are_required = $shortTitle.Status -eq 422 -and $withoutIcon.Status -eq 422
        a_foreign_sub_category_is_refused = $foreignChild.Status -eq 422 -and [string]$foreignChild.Payload.error.code -eq 'invalid_sub_category'
        the_branch_is_posed_entirely = $pruned.Status -eq 200 -and @($pruned.Payload.data.category.sub_categories).Count -eq 1 -and [string]$pruned.Payload.data.category.sub_categories[0].public_id -eq $secondChildId -and [int]$pruned.Payload.data.category.sub_categories[0].display_order -eq 1
        a_sub_category_carrying_a_job_is_never_dropped = $prunedWhileUsed.Status -eq 409 -and [string]$prunedWhileUsed.Payload.error.code -eq 'category_in_use'
        a_category_in_use_cannot_be_deleted = $deleteWhileUsed.Status -eq 409 -and [string]$deleteWhileUsed.Payload.error.code -eq 'category_in_use'
        the_listing_counts_the_whole_sub_tree = $listing.Status -eq 200 -and $listed -and [int]$listed.sub_category_count -eq 1 -and [int]$listed.job_count -eq 0 -and [int]$listed.job_count_with_sub_categories -eq 1
        # `sub_categories` est omis quand la branche est vide : on compte les
        # elements reellement presents, pas un nul enveloppe dans un tableau.
        deletion_succeeds_once_the_branch_is_empty = $emptied.Status -eq 200 -and @($emptied.Payload.data.category.sub_categories | Where-Object { $_ }).Count -eq 0 -and $deleted.Status -eq 200 -and [string]$deleted.Payload.data.category_id -eq [string]$emptied.Payload.data.category.public_id
        deletion_replay_is_exact = $deletedTwice.Status -eq 200 -and [bool]$deletedTwice.Payload.data.reused
        next_admin_page_preserves_current_design = [int]$screen.StatusCode -eq 200 -and $screen.Content.Contains("CATÉGORIES D" + [char]0x2019 + "OFFRES")
        audit_and_safe_outbox_are_complete = [int]$journalParts[0] -ge 5 -and [int]$journalParts[1] -ge 5 -and [int]$journalParts[2] -eq 0 -and [int]$journalParts[3] -eq 0
        legacy_routes_redirect_without_get_mutations = $legacyIndex.Status -eq 308 -and $legacyIndex.Location -eq "$WebBaseUrl/panel/admin/job-categories" -and $legacyCreate.Status -eq 308 -and $legacyCreate.Location -eq "$WebBaseUrl/panel/admin/job-categories?mode=create" -and $legacySearch.Status -eq 308 -and $legacyStore.Status -eq 308 -and $legacyEdit.Status -eq 308 -and $legacyEdit.Location -eq "$WebBaseUrl/panel/admin/job-categories?category=$otherCategoryId" -and $legacyUpdate.Status -eq 308 -and $legacyDelete.Status -eq 308 -and $legacyDelete.Location -eq "$WebBaseUrl/panel/admin/job-categories?category=$otherCategoryId" -and $rowsAfterRedirect -eq $rowsBeforeRedirect
        api_and_web_are_both_live = $apiLive -eq 200 -and $webLive -eq 200
    }

    $passed = -not ($assertions.Values -contains $false)
    $report = [ordered]@{
        schema_version = 1
        generated_at = (Get-Date).ToUniversalTime().ToString('o')
        passed = $passed
        evidence = @{
            database = $Database
            migration_version = $migrationVersion
            source_categories = [int]$sourceCategories.row_count
            source_translations = [int]$sourceTranslations.row_count
            initial_fingerprint = $initialFingerprint
            audits = [int]$journalParts[0]
            outbox_events = [int]$journalParts[1]
            emptying_status = $emptied.Status
            deletion_status = $deleted.Status
            deletion_replay_status = $deletedTwice.Status
            first_position = [int]$created.Payload.data.category.display_order
            second_position = [int]$otherCreated.Payload.data.category.display_order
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
        "DELETE FROM professional.jobs WHERE id='$jobId'::uuid;"
    )
    foreach ($id in @($categoryId, $otherCategoryId)) {
        if ($id) {
            $cleanup += "DELETE FROM professional.job_categories WHERE parent_id='$id'::uuid;"
            $cleanup += "DELETE FROM professional.job_categories WHERE id='$id'::uuid;"
        }
    }
    $cleanup += @(
        "DELETE FROM platform.outbox_events WHERE aggregate_type='job_category';",
        "DELETE FROM platform.audit_events WHERE actor_public_id IN ('$adminId'::uuid,'$strangerId'::uuid);",
        "DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$adminId'::uuid,'$strangerId'::uuid);",
        "DELETE FROM identity.accounts WHERE id IN ('$adminId'::uuid,'$strangerId'::uuid,'$employerId'::uuid);",
        "DELETE FROM identity.roles WHERE id IN ('$adminRoleId'::uuid,'$strangerRoleId'::uuid);"
    )
    Invoke-Database ($cleanup -join ' ') | Out-Null
    # L'empreinte finale est mesuree apres le nettoyage : rien d'anterieur n'a bouge.
    $finalFingerprint = Invoke-Database $fingerprintSql -Scalar
    if ($finalFingerprint -ne $initialFingerprint) {
        Write-Error "L'empreinte des categories pre-existantes a change : $initialFingerprint -> $finalFingerprint"
    }
}
