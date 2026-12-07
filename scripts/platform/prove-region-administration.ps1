param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/region-administration-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath
$adminId, $roleId, $sessionId = 1..3 | ForEach-Object { [guid]::NewGuid().ToString() }
$keys = 1..12 | ForEach-Object { [guid]::NewGuid().ToString() }
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$suffix = $adminId.Substring(0, 8)
$countryId, $otherCountryId, $provinceId, $cityId, $districtId = '', '', '', '', ''

function New-SessionSecret {
    $bytes = [byte[]]::new(32); $random = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $random.GetBytes($bytes) } finally { $random.Dispose() }
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+','-').Replace('/','_')
    $digest = [Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($raw))
    [pscustomobject]@{ Raw=$raw; Hash=([BitConverter]::ToString($digest)-replace'-','').ToLowerInvariant() }
}
function Invoke-Database([string]$Sql,[switch]$Scalar) {
    $arguments = @('-d','Ubuntu','--','env','PGPASSWORD=lms_local_only_change_me','psql','-h','127.0.0.1','-p','54320','-U','lms','-d','lms_v3','-v','ON_ERROR_STOP=1','-q')
    if ($Scalar) { $arguments += @('-A','-t') }; $arguments += @('-c',$Sql)
    $output = & wsl.exe @arguments; if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }; $output
}
function Invoke-JsonRequest {
    param([string]$Method,[string]$Uri,[string]$Cookie='',[string]$Csrf='',[string]$Key='',[string]$Body='')
    $headers = @{ Accept='application/json' }; if ($Cookie) { $headers.Cookie=$Cookie }; if ($Csrf) { $headers['X-CSRF-Token']=$Csrf }; if ($Key) { $headers['Idempotency-Key']=$Key }
    $request = @{ UseBasicParsing=$true; Method=$Method; Uri=$Uri; Headers=$headers }; if ($Body) { $request.ContentType='application/json'; $request.Body=$Body }
    try { $response=Invoke-WebRequest @request; $status=[int]$response.StatusCode; $raw=[string]$response.Content }
    catch { if (-not $_.Exception.Response) { throw }; $status=[int]$_.Exception.Response.StatusCode; $raw=if ($_.ErrorDetails.Message) { [string]$_.ErrorDetails.Message } else { '' } }
    $payload=if ($raw) { $raw | ConvertFrom-Json } else { $null }; [pscustomobject]@{ Status=$status; Payload=$payload; Raw=$raw }
}
function New-RegionBody([string]$Type,[string]$Title,[double]$Latitude,[double]$Longitude,[string]$Country='',[string]$Province='',[string]$City='',[long]$Version=0) {
    $body=[ordered]@{type=$Type;title=$Title;country_id=$Country;province_id=$Province;city_id=$City;latitude=$Latitude;longitude=$Longitude}
    if($Version-gt 0){$body.version=$Version}; $body|ConvertTo-Json -Compress
}

$session, $csrf = (New-SessionSecret), (New-SessionSecret)
$cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"
try {
    Invoke-Database @"
INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES('$adminId'::uuid,'region-admin-$suffix@example.test','Administrateur Régions QA','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$adminId'::uuid,1);
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,$legacyId,'qa_regions_$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed) SELECT $legacyId-row_number() OVER(), '$roleId'::uuid,id,true FROM identity.permissions WHERE code IN ('admin_regions_countries','admin_regions_provinces','admin_regions_cities','admin_regions_districts','admin_regions_create','admin_regions_edit','admin_regions_delete');
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$adminId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES('$sessionId'::uuid,'$adminId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
"@ | Out-Null

    $anonymous=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/regions/countries"
    $initial=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/regions/countries?page=1" -Cookie $cookie
    $page=Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/panel/admin/regions?type=countries" -Headers @{Cookie=$cookie}
    $countryBody=New-RegionBody 'country' "Congo QA $suffix" -4.0383 21.7587
    $created=Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/regions" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] -Body $countryBody
    $countryId=[string]$created.Payload.data.region.public_id; $countryVersion=[long]$created.Payload.data.region.version
    $createReplay=Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/regions" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] -Body $countryBody
    $conflict=Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/regions" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[0] -Body (New-RegionBody 'country' 'Autre pays QA' 0 0)
    $other=Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/regions" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[1] -Body (New-RegionBody 'country' "Angola QA $suffix" -11.2 17.87)
    $otherCountryId=[string]$other.Payload.data.region.public_id
    $province=Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/regions" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[2] -Body (New-RegionBody 'province' "Kongo Central QA $suffix" -5.9023 14.7659 $countryId)
    $provinceId=[string]$province.Payload.data.region.public_id
    $city=Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/regions" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[3] -Body (New-RegionBody 'city' "Matadi QA $suffix" -5.817 13.45 $countryId $provinceId)
    $cityId=[string]$city.Payload.data.region.public_id
    $district=Invoke-JsonRequest POST "$WebBaseUrl/api/v3/admin/regions" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[4] -Body (New-RegionBody 'district' "Ville Basse QA $suffix" -5.82 13.46 $countryId $provinceId $cityId)
    $districtId=[string]$district.Payload.data.region.public_id; $districtVersion=[long]$district.Payload.data.region.version
    $invalidHierarchy=Invoke-JsonRequest POST "$ApiBaseUrl/api/v3/admin/regions" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[5] -Body (New-RegionBody 'city' 'Hiérarchie invalide QA' 0 0 $otherCountryId $provinceId)
    $filtered=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/regions/districts?search=$suffix&page=1" -Cookie $cookie
    $detail=Invoke-JsonRequest GET "$WebBaseUrl/api/v3/admin/regions/$districtId" -Cookie $cookie
    $updatedBody=New-RegionBody 'district' "Ville Haute QA $suffix" -5.81 13.47 $countryId $provinceId $cityId $districtVersion
    $updated=Invoke-JsonRequest PATCH "$WebBaseUrl/api/v3/admin/regions/$districtId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[6] -Body $updatedBody
    $updatedVersion=[long]$updated.Payload.data.region.version
    $updateReplay=Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/regions/$districtId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[6] -Body $updatedBody
    $stale=Invoke-JsonRequest PATCH "$ApiBaseUrl/api/v3/admin/regions/$districtId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[7] -Body (New-RegionBody 'district' 'Version périmée QA' -5.8 13.4 $countryId $provinceId $cityId $districtVersion)
    $inUse=Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/regions/$countryId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[8] -Body (@{version=$countryVersion}|ConvertTo-Json -Compress)
    $deleted=Invoke-JsonRequest DELETE "$WebBaseUrl/api/v3/admin/regions/$districtId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[9] -Body (@{version=$updatedVersion}|ConvertTo-Json -Compress)
    $deleteReplay=Invoke-JsonRequest DELETE "$ApiBaseUrl/api/v3/admin/regions/$districtId" -Cookie $cookie -Csrf $csrf.Raw -Key $keys[9] -Body (@{version=$updatedVersion}|ConvertTo-Json -Compress)
    $missing=Invoke-JsonRequest GET "$ApiBaseUrl/api/v3/admin/regions/$districtId" -Cookie $cookie
    $publicCountries=Invoke-JsonRequest GET "$WebBaseUrl/regions/countries"
    $journal=Invoke-Database "SELECT (SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type='region')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='region' AND aggregate_id IN ('$countryId','$otherCountryId','$provinceId','$cityId','$districtId'))::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='region' AND aggregate_id IN ('$countryId','$otherCountryId','$provinceId','$cityId','$districtId') AND (payload::text ILIKE '%title%' OR payload::text ILIKE '%latitude%' OR payload::text ILIKE '%longitude%'))::text;" -Scalar
    $journalParts=$journal-split'\|'
    $legacyPage=(& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/regions/countries"|Out-String).Trim()-split'\|',2
    $legacyNew=(& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/regions/new"|Out-String).Trim()-split'\|',2
    $legacyEdit=(& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/regions/$countryId/edit"|Out-String).Trim()-split'\|',2
    $legacyChildren=(& curl.exe -sS -o NUL -w '%{http_code}|%{redirect_url}' "$WebBaseUrl/admin/regions/provincesByCountry/$countryId"|Out-String).Trim()-split'\|',2
    $migrationVersion=[int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)
    $assertions=[ordered]@{
        migration_103_applied=$migrationVersion-ge 103
        anonymous_administration_rejected=$anonymous.Status-eq 401
        native_catalog_is_paginated=$initial.Status-eq 200-and $null-ne$initial.Payload.meta.pagination
        next_admin_page_preserves_current_design=[int]$page.StatusCode-eq 200-and $page.Content.Contains('Pays, provinces, villes et districts')-and $page.Content.Contains('RÉFÉRENTIEL GÉOGRAPHIQUE')
        country_creation_and_exact_replay_work=$created.Status-eq 201-and $countryVersion-eq 1-and $createReplay.Status-eq 201-and [bool]$createReplay.Payload.data.reused-and [string]$createReplay.Payload.data.region.public_id-eq$countryId
        conflicting_replay_is_rejected=$conflict.Status-eq 409-and [string]$conflict.Payload.error.code-eq'idempotency_conflict'
        full_hierarchy_is_created=$province.Status-eq 201-and $city.Status-eq 201-and $district.Status-eq 201-and [string]$district.Payload.data.region.city_id-eq$cityId
        inconsistent_hierarchy_is_rejected=$invalidHierarchy.Status-eq 422-and [string]$invalidHierarchy.Payload.error.code-eq'invalid_hierarchy'
        filters_and_detail_are_native=$filtered.Status-eq 200-and @($filtered.Payload.data).Count-eq 1-and [string]$detail.Payload.data.province_id-eq$provinceId
        update_is_versioned_and_replay_safe=$updated.Status-eq 200-and $updatedVersion-eq 2-and $updateReplay.Status-eq 200-and [bool]$updateReplay.Payload.data.reused
        stale_version_is_rejected=$stale.Status-eq 409-and [string]$stale.Payload.error.code-eq'version_conflict'
        parent_with_children_cannot_be_deleted=$inUse.Status-eq 409-and [string]$inUse.Payload.error.code-eq'region_in_use'
        child_deletion_and_replay_are_exact=$deleted.Status-eq 200-and [string]$deleted.Payload.data.region_id-eq$districtId-and $deleteReplay.Status-eq 200-and [bool]$deleteReplay.Payload.data.reused-and $missing.Status-eq 404
        public_compatibility_catalog_sees_native_data=$publicCountries.Status-eq 200-and @($publicCountries.Payload.countries|Where-Object public_id -eq $countryId).Count-eq 1
        audit_and_safe_outbox_are_complete=[int]$journalParts[0]-eq 7-and [int]$journalParts[1]-eq 7-and [int]$journalParts[2]-eq 0
        legacy_routes_redirect_safely=[int]$legacyPage[0]-eq 308-and [string]$legacyPage[1]-eq"$WebBaseUrl/panel/admin/regions?type=countries"-and [int]$legacyNew[0]-eq 308-and [string]$legacyNew[1]-eq"$WebBaseUrl/panel/admin/regions?mode=create"-and [int]$legacyEdit[0]-eq 308-and [string]$legacyEdit[1]-eq"$WebBaseUrl/panel/admin/regions?region=$countryId"-and [int]$legacyChildren[0]-eq 308-and [string]$legacyChildren[1]-eq"$WebBaseUrl/regions/provincesByCountry/$countryId"
        api_and_web_are_both_live=(Invoke-WebRequest -UseBasicParsing "$ApiBaseUrl/health/live").StatusCode-eq 200-and (Invoke-WebRequest -UseBasicParsing "$WebBaseUrl/api/health").StatusCode-eq 200
    }
    $passed=-not($assertions.Values-contains$false)
    $report=[ordered]@{schema_version=1;generated_at=(Get-Date).ToUniversalTime().ToString('o');passed=$passed;evidence=@{migration_version=$migrationVersion;country_public_id=$countryId;province_public_id=$provinceId;city_public_id=$cityId;district_public_id=$districtId;created_version=$districtVersion;updated_version=$updatedVersion;audits=[int]$journalParts[0];outbox_events=[int]$journalParts[1]};assertions=$assertions}
    New-Item -ItemType Directory -Force -Path(Split-Path $reportFile -Parent)|Out-Null; $report|ConvertTo-Json -Depth 10|Set-Content $reportFile -Encoding utf8
    $hash=(Get-FileHash $reportFile -Algorithm SHA256).Hash.ToLowerInvariant(); [ordered]@{report=$reportFile;sha256=$hash;passed=$passed;assertions=$assertions}|ConvertTo-Json -Depth 10
    if(-not$passed){exit 1}
}
finally {
    foreach($id in @($districtId,$cityId,$provinceId,$otherCountryId,$countryId)){if($id){Invoke-Database "DELETE FROM platform.regions WHERE id='$id'::uuid;"|Out-Null}}
    Invoke-Database "DELETE FROM platform.outbox_events WHERE aggregate_type='region' AND aggregate_id IN ('$countryId','$otherCountryId','$provinceId','$cityId','$districtId'); DELETE FROM platform.audit_events WHERE actor_public_id='$adminId'::uuid AND resource_type='region'; DELETE FROM platform.idempotency_keys WHERE owner_public_id='$adminId'::uuid; DELETE FROM identity.accounts WHERE id='$adminId'::uuid; DELETE FROM identity.roles WHERE id='$roleId'::uuid;" | Out-Null
}
