#requires -Version 7.0
<#
    Preuve des tranches J2 et J3 d'admin/jobs : les types de contrat et les
    niveaux d'experience. Les deux referentiels sont jumeaux dans la source —
    meme ecran, meme formulaire, meme validation, deux permissions distinctes —
    donc chaque invariant est verifie sur les deux, pas sur un seul.

    Trois defauts de la source sont corriges ici.

    1. La suppression n'interrogeait rien, et la clef etrangere des offres est
       `ON DELETE SET NULL` : supprimer un type de contrat vidait
       silencieusement le champ de chaque offre qui le portait. La cible
       repond 409 et l'offre garde son referentiel.
    2. Deux entrees pouvaient porter le meme titre dans la meme langue, ce qui
       rend le choix d'une offre ambigu. L'unicite est garantie par la base,
       insensible a la casse et aux espaces de bordure.
    3. L'icone etait validee comme obligatoire par le formulaire mais restait
       facultative en base.

    La preuve verifie aussi que les deux permissions restent separees : une
    session qui ne porte que `admin_jobs_employment_types` recoit 403 sur les
    niveaux d'experience.
#>
param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/job-referential-administration-v3.json',
    [string]$Distribution = 'Ubuntu',
    [string]$Database = 'lms_v3_test'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath

$adminId = [guid]::NewGuid().ToString()
$halfId = [guid]::NewGuid().ToString()
$employerId = [guid]::NewGuid().ToString()
$adminRoleId = [guid]::NewGuid().ToString()
$halfRoleId = [guid]::NewGuid().ToString()
$sessionId = [guid]::NewGuid().ToString()
$halfSessionId = [guid]::NewGuid().ToString()
$keys = 1..40 | ForEach-Object { [guid]::NewGuid().ToString() }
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

function New-EntryBody {
    param([string]$Title, [string]$Icon = 'jobs/qa/referentiel.svg', [string]$Locale = 'fr',
        [bool]$Active = $true, [int]$Version = 0)
    $body = [ordered]@{}
    if ($Version -gt 0) { $body.version = $Version }
    $body.locale = $Locale
    $body.title = $Title
    $body.icon_path = $Icon
    $body.active = $Active
    $body | ConvertTo-Json -Compress
}

$session = New-SessionSecret
$csrf = New-SessionSecret
$cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"
$halfSession = New-SessionSecret
$halfCsrf = New-SessionSecret
$halfCookie = "lms_session_v3=$($halfSession.Raw); lms_csrf_v3=$($halfCsrf.Raw)"

$catalog = Get-Content -Raw (Join-Path $root 'docs/migration-v3/data-catalog.mysql.json') | ConvertFrom-Json
$sourceTables = @('job_employment_types', 'job_employment_type_translations',
    'job_experience_levels', 'job_experience_level_translations') |
    ForEach-Object { $name = $_; $catalog.tables | Where-Object table -eq $name }

# Les deux referentiels sont vides des deux cotes : la preuve le certifie, et
# verifie a la fin qu'elle n'a laisse aucune ligne.
$fingerprintSql = @"
SELECT (SELECT count(*) FROM professional.job_employment_types)::text
    ||'|'||(SELECT count(*) FROM professional.job_experience_levels)::text
    ||'|'||(SELECT count(*) FROM professional.job_employment_type_translations)::text
    ||'|'||(SELECT count(*) FROM professional.job_experience_level_translations)::text;
"@
$initialFingerprint = Invoke-Database $fingerprintSql -Scalar

$referentials = [ordered]@{
    'employment-types'  = @{ Permission = 'admin_jobs_employment_types'; Table = 'professional.job_employment_types'; Column = 'employment_type_id'; Resource = 'job_employment_type'; Screen = 'TYPES DE CONTRAT' }
    'experience-levels' = @{ Permission = 'admin_jobs_experience_levels'; Table = 'professional.job_experience_levels'; Column = 'experience_level_id'; Resource = 'job_experience_level'; Screen = 'NIVEAUX D' + [char]0x2019 + 'EXP' + [char]0x00C9 + 'RIENCE' }
}
$observed = [ordered]@{}
$createdIds = @()
$jobIds = @()

try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
    ('$adminId'::uuid,'job-referential-admin-$suffix@example.test','Administrateur Referentiels QA','active',true),
    ('$halfId'::uuid,'job-referential-half-$suffix@example.test','Administrateur Partiel QA','active',true),
    ('$employerId'::uuid,'job-referential-employer-$suffix@example.test','Employeur Referentiels QA','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES
    ('$adminId'::uuid,1),('$halfId'::uuid,1),('$employerId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES
    ('$adminRoleId'::uuid,$legacyId,'qa_job_referentials_$suffix',false),
    ('$halfRoleId'::uuid,$($legacyId - 1),'qa_job_referentials_half_$suffix',false);
-- Le role complet porte les deux permissions.
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
    SELECT $($legacyId - 100)-row_number() OVER(),'$adminRoleId'::uuid,id,true FROM identity.permissions
    WHERE code IN ('admin_jobs_employment_types','admin_jobs_experience_levels');
-- Le role partiel ne porte que les types de contrat : les deux permissions de
-- la source restent deux droits distincts.
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
    SELECT $($legacyId - 200)-row_number() OVER(),'$halfRoleId'::uuid,id,true FROM identity.permissions
    WHERE code='admin_jobs_employment_types';
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES
    ('$adminId'::uuid,'$adminRoleId'::uuid,true),
    ('$halfId'::uuid,'$halfRoleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
    ('$sessionId'::uuid,'$adminId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
    ('$halfSessionId'::uuid,'$halfId'::uuid,decode('$($halfSession.Hash)','hex'),decode('$($halfCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
"@ | Out-Null

    $migrationVersion = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)
    $structuralGuards = [int](Invoke-Database @"
SELECT (
  (SELECT count(*) FROM information_schema.columns
    WHERE table_schema='professional' AND table_name IN ('job_employment_types','job_experience_levels')
      AND column_name IN ('administration_version','created_by'))
+ (SELECT count(*) FROM information_schema.columns
    WHERE table_schema='professional' AND table_name IN ('job_employment_types','job_experience_levels')
      AND column_name='icon_path' AND is_nullable='NO')
+ (SELECT count(*) FROM pg_indexes WHERE schemaname='professional'
    AND indexname IN ('professional_job_employment_type_title_unique','professional_job_experience_level_title_unique'))
+ (SELECT count(*) FROM information_schema.columns
    WHERE table_schema='professional' AND table_name IN ('job_employment_type_translations','job_experience_level_translations')
      AND column_name='title' AND character_maximum_length=255)
)::int;
"@ -Scalar)
    # La clef etrangere des offres est bien `SET NULL` : c'est ce que la
    # suppression de la source declenchait, et ce que la cible n'atteint plus.
    $setNullKeys = [int](Invoke-Database @"
SELECT count(*)::int FROM pg_constraint
WHERE conrelid='professional.jobs'::regclass AND confdeltype='n'
  AND confrelid IN ('professional.job_employment_types'::regclass,'professional.job_experience_levels'::regclass);
"@ -Scalar)

    $anonymous = Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/job-employment-types"
    # Les deux permissions restent separees.
    $halfReadsOwn = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/job-employment-types" -Cookie $halfCookie
    $halfReadsOther = Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/job-experience-levels" -Cookie $halfCookie
    $halfWritesOther = Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/job-experience-levels" -Cookie $halfCookie -Csrf $halfCsrf.Raw -Key $keys[0] `
        -Body (New-EntryBody -Title "Interdit QA $suffix")

    $keyIndex = 1
    foreach ($slug in $referentials.Keys) {
        $meta = $referentials[$slug]
        $base = "/api/v3/admin/job-$slug"
        $title = "Entree QA $slug $suffix"

        $created = Invoke-JsonRequest POST "$WebBaseUrl$base" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[$keyIndex++] `
            -Body (New-EntryBody -Title $title)
        $entryId = [string]$created.Payload.data.entry.public_id
        if ($entryId) { $createdIds += @{ Table = $meta.Table; Id = $entryId } }

        # Le meme titre, autre casse, autres espaces : refuse.
        $duplicate = Invoke-JsonRequest POST "$ApiBaseUrl$base" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[$keyIndex++] `
            -Body (New-EntryBody -Title ("  " + $title.ToUpperInvariant() + "  "))
        # Le meme titre dans une autre langue : accepte.
        $translated = Invoke-JsonRequest PATCH "$ApiBaseUrl$base/$entryId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[$keyIndex++] `
            -Body (New-EntryBody -Title $title -Locale 'en' -Version 1)

        $detail = Invoke-JsonRequest GET "$WebBaseUrl$base/$entryId" -Cookie $cookie
        $version = [int]$detail.Payload.data.version

        # Entrees que la source acceptait.
        $withoutIcon = Invoke-JsonRequest POST "$ApiBaseUrl$base" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[$keyIndex++] `
            -Body (New-EntryBody -Title "Sans icone QA $slug $suffix" -Icon '   ')
        $shortTitle = Invoke-JsonRequest POST "$ApiBaseUrl$base" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[$keyIndex++] `
            -Body (New-EntryBody -Title 'ab')
        $unknownKey = Invoke-JsonRequest POST "$ApiBaseUrl$base" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[$keyIndex++] `
            -Body ('{"locale":"fr","title":"Cle inconnue QA","icon_path":"jobs/qa/x.svg","active":true,"enable":"on"}')
        # La base refuse une icone vide, meme sans passer par l'API.
        $iconRefused = Test-DatabaseRefusal "INSERT INTO $($meta.Table)(icon_path,active) VALUES('   ',true);"

        # Rejeu exact, conflit de cle, version perimee.
        $replayKey = $keys[$keyIndex++]
        $firstReplay = Invoke-JsonRequest PATCH "$ApiBaseUrl$base/$entryId" -Cookie $cookie -Csrf $csrf.Raw -Key $replayKey `
            -Body (New-EntryBody -Title $title -Version $version)
        $secondReplay = Invoke-JsonRequest PATCH "$ApiBaseUrl$base/$entryId" -Cookie $cookie -Csrf $csrf.Raw -Key $replayKey `
            -Body (New-EntryBody -Title $title -Version $version)
        $keyConflict = Invoke-JsonRequest PATCH "$ApiBaseUrl$base/$entryId" -Cookie $cookie -Csrf $csrf.Raw -Key $replayKey `
            -Body (New-EntryBody -Title "$title renomme" -Version ([int]$firstReplay.Payload.data.entry.version))
        $stale = Invoke-JsonRequest PATCH "$ApiBaseUrl$base/$entryId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[$keyIndex++] `
            -Body (New-EntryBody -Title $title -Version $version)
        $currentVersion = [int]$firstReplay.Payload.data.entry.version

        # Une offre s'accroche : la suppression devient impossible, et l'offre
        # garde son referentiel.
        $jobId = [guid]::NewGuid().ToString()
        $jobIds += $jobId
        Invoke-Database @"
INSERT INTO professional.jobs(id,creator_id,slug,status,work_arrangement,payment_type,payment_period,currency,$($meta.Column))
VALUES('$jobId'::uuid,'$employerId'::uuid,'qa-offre-$slug-$suffix','published','remote','fixed_amount','month','EUR','$entryId'::uuid);
"@ | Out-Null
        $usedDetail = Invoke-JsonRequest GET "$ApiBaseUrl$base/$entryId" -Cookie $cookie
        $deleteWhileUsed = Invoke-JsonRequest DELETE "$ApiBaseUrl$base/$entryId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[$keyIndex++] `
            -Body (@{ version = $currentVersion } | ConvertTo-Json -Compress)
        $stillAttached = [int](Invoke-Database "SELECT count(*)::int FROM professional.jobs WHERE id='$jobId'::uuid AND $($meta.Column)='$entryId'::uuid;" -Scalar)

        $listing = Invoke-JsonRequest GET "$WebBaseUrl$base`?search=$suffix&page=1" -Cookie $cookie
        $listed = $listing.Payload.data | Where-Object public_id -eq $entryId

        # L'offre partie, la suppression passe, et son rejeu rend le meme recu.
        Invoke-Database "DELETE FROM professional.jobs WHERE id='$jobId'::uuid;" | Out-Null
        $deleteKey = $keys[$keyIndex++]
        $deleted = Invoke-JsonRequest DELETE "$WebBaseUrl$base/$entryId" -Cookie $cookie -Csrf $csrf.Raw -Key $deleteKey `
            -Body (@{ version = $currentVersion } | ConvertTo-Json -Compress)
        $deletedTwice = Invoke-JsonRequest DELETE "$ApiBaseUrl$base/$entryId" -Cookie $cookie -Csrf $csrf.Raw -Key $deleteKey `
            -Body (@{ version = $currentVersion } | ConvertTo-Json -Compress)
        $gone = Invoke-JsonRequest GET "$ApiBaseUrl$base/$entryId" -Cookie $cookie
        if ($deleted.Status -eq 200) { $createdIds = $createdIds | Where-Object { $_.Id -ne $entryId } }

        $screen = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/job-$slug" -Headers @{ Cookie = $cookie }

        $journal = Invoke-Database @"
SELECT (SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type='$($meta.Resource)')::text
    ||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='$($meta.Resource)')::text
    ||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='$($meta.Resource)'
        AND (payload::text ILIKE '%Entree QA%' OR payload::text ILIKE '%referentiel.svg%'))::text;
"@ -Scalar
        $journalParts = $journal -split '\|'

        $legacy = [ordered]@{
            index  = Get-RedirectResult "/admin/jobs/$slug"
            create = Get-RedirectResult "/admin/jobs/$slug/create"
            store  = Get-RedirectResult "/admin/jobs/$slug/store"
            edit   = Get-RedirectResult "/admin/jobs/$slug/$entryId/edit"
            update = Get-RedirectResult "/admin/jobs/$slug/$entryId/update"
            delete = Get-RedirectResult "/admin/jobs/$slug/$entryId/delete"
        }

        $observed[$slug] = [ordered]@{
            created = $created; duplicate = $duplicate; translated = $translated; detail = $detail
            withoutIcon = $withoutIcon; shortTitle = $shortTitle; unknownKey = $unknownKey
            iconRefused = $iconRefused; secondReplay = $secondReplay; keyConflict = $keyConflict
            stale = $stale; usedDetail = $usedDetail; deleteWhileUsed = $deleteWhileUsed
            stillAttached = $stillAttached; listed = $listed; listing = $listing
            deleted = $deleted; deletedTwice = $deletedTwice; gone = $gone
            screen = $screen; journal = $journalParts; legacy = $legacy; entryId = $entryId
            screenMarker = $meta.Screen
        }
    }

    $apiLive = (Invoke-WebRequest -UseBasicParsing "$ApiBaseUrl/health/live").StatusCode
    $webLive = (Invoke-WebRequest -UseBasicParsing "$WebBaseUrl/api/health").StatusCode

    $employment = $observed['employment-types']
    $experience = $observed['experience-levels']
    $both = @($employment, $experience)

    $all = { param($predicate) -not (@($both | ForEach-Object { & $predicate $_ }) -contains $false) }

    $assertions = [ordered]@{
        source_catalog_is_exact = $catalog.exact_counts -and -not (@($sourceTables | ForEach-Object { [string]$_.row_count_kind -eq 'exact' -and [int]$_.row_count -eq 0 }) -contains $false)
        migration_119_applied = $migrationVersion -ge 119
        the_two_referentials_are_writable_and_bounded = $structuralGuards -eq 10
        the_job_foreign_keys_still_set_null = $setNullKeys -eq 2
        anonymous_administration_rejected = $anonymous.Status -eq 401
        the_two_permissions_stay_separate = $halfReadsOwn.Status -eq 200 -and $halfReadsOther.Status -eq 403 -and $halfWritesOther.Status -eq 403
        creation_works_on_both = & $all { param($r) $r.created.Status -eq 201 -and [int]$r.created.Payload.data.entry.version -eq 1 -and [int]$r.created.Payload.data.entry.job_count -eq 0 }
        a_duplicate_title_is_refused_on_both = & $all { param($r) $r.duplicate.Status -eq 409 -and [string]$r.duplicate.Payload.error.code -eq 'duplicate_title' }
        the_same_title_in_another_locale_is_allowed = & $all { param($r) $r.translated.Status -eq 200 -and @($r.detail.Payload.data.translations).Count -eq 2 }
        an_entry_without_icon_is_refused_by_api_and_database = & $all { param($r) $r.withoutIcon.Status -eq 422 -and $r.iconRefused }
        a_short_title_and_an_unknown_key_are_refused = & $all { param($r) $r.shortTitle.Status -eq 422 -and $r.unknownKey.Status -eq 422 }
        replay_is_exact_and_conflicts_are_refused = & $all { param($r) $r.secondReplay.Status -eq 200 -and [bool]$r.secondReplay.Payload.data.reused -and $r.keyConflict.Status -eq 409 -and [string]$r.keyConflict.Payload.error.code -eq 'idempotency_conflict' -and $r.stale.Status -eq 409 -and [string]$r.stale.Payload.error.code -eq 'version_conflict' }
        an_entry_carried_by_a_job_cannot_be_deleted = & $all { param($r) $r.deleteWhileUsed.Status -eq 409 -and [string]$r.deleteWhileUsed.Payload.error.code -eq 'referential_in_use' -and $r.stillAttached -eq 1 }
        the_listing_counts_the_jobs = & $all { param($r) $r.listing.Status -eq 200 -and $r.listed -and [int]$r.listed.job_count -eq 1 }
        deletion_succeeds_once_free_and_replays_exactly = & $all { param($r) $r.deleted.Status -eq 200 -and [string]$r.deleted.Payload.data.entry_id -eq $r.entryId -and $r.deletedTwice.Status -eq 200 -and [bool]$r.deletedTwice.Payload.data.reused -and $r.gone.Status -eq 404 }
        next_admin_pages_preserve_current_design = & $all { param($r) [int]$r.screen.StatusCode -eq 200 -and $r.screen.Content.Contains($r.screenMarker) }
        audit_and_safe_outbox_are_complete = & $all { param($r) [int]$r.journal[0] -ge 4 -and [int]$r.journal[1] -ge 4 -and [int]$r.journal[2] -eq 0 }
        legacy_routes_redirect_without_get_mutations = & $all { param($r) $r.legacy.index.Status -eq 308 -and $r.legacy.create.Status -eq 308 -and $r.legacy.store.Status -eq 308 -and $r.legacy.edit.Status -eq 308 -and $r.legacy.update.Status -eq 308 -and $r.legacy.delete.Status -eq 308 -and $r.legacy.delete.Location.EndsWith("?entry=$($r.entryId)") }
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
            structural_guards = $structuralGuards
            source_rows = 0
            initial_fingerprint = $initialFingerprint
            employment_audits = [int]$employment.journal[0]
            experience_audits = [int]$experience.journal[0]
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
    foreach ($jobId in $jobIds) { $cleanup += "DELETE FROM professional.jobs WHERE id='$jobId'::uuid;" }
    foreach ($entry in $createdIds) { $cleanup += "DELETE FROM $($entry.Table) WHERE id='$($entry.Id)'::uuid;" }
    $cleanup += @(
        "DELETE FROM professional.job_employment_types WHERE created_by='$adminId'::uuid;",
        "DELETE FROM professional.job_experience_levels WHERE created_by='$adminId'::uuid;",
        "DELETE FROM platform.outbox_events WHERE aggregate_type IN ('job_employment_type','job_experience_level');",
        "DELETE FROM platform.audit_events WHERE actor_public_id IN ('$adminId'::uuid,'$halfId'::uuid);",
        "DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$adminId'::uuid,'$halfId'::uuid);",
        "DELETE FROM identity.accounts WHERE id IN ('$adminId'::uuid,'$halfId'::uuid,'$employerId'::uuid);",
        "DELETE FROM identity.roles WHERE id IN ('$adminRoleId'::uuid,'$halfRoleId'::uuid);"
    )
    Invoke-Database ($cleanup -join ' ') | Out-Null
    $finalFingerprint = Invoke-Database $fingerprintSql -Scalar
    if ($finalFingerprint -ne $initialFingerprint) {
        Write-Error "L'empreinte des referentiels a change : $initialFingerprint -> $finalFingerprint"
    }
}
