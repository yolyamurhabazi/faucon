param(
    [string]$WindowsApiBaseUrl = 'http://127.0.0.1:8081',
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$LinuxApiBaseUrl = '',
    [string]$ReportPath = 'docs/migration-v3/reports/region-runtime-v3.json'
)

$ErrorActionPreference = 'Stop'
$workspace = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
if ([string]::IsNullOrWhiteSpace($LinuxApiBaseUrl)) {
    $wslAddress = ((wsl.exe -d Ubuntu -- hostname -I).Trim() -split '\s+')[0]
    $LinuxApiBaseUrl = "http://${wslAddress}:8081"
}

function Invoke-Database([string]$Sql) {
    $output = $Sql | wsl.exe -d Ubuntu -- env PGPASSWORD=lms_local_only_change_me psql -h 127.0.0.1 -p 54320 -U lms -d lms_v3 -v ON_ERROR_STOP=1 -At
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL region proof command failed.' }
    return ($output | Out-String).Trim()
}

function Request-Json([string]$Url) {
    try {
        $response = Invoke-WebRequest -UseBasicParsing -TimeoutSec 30 $Url
        return [pscustomobject]@{ response = $response; json = ($response.Content | ConvertFrom-Json) }
    } catch {
        throw "Region runtime request failed for ${Url}: $($_.Exception.Message)"
    }
}

$countryId = [guid]::NewGuid().ToString()
$provinceId = [guid]::NewGuid().ToString()
$cityId = [guid]::NewGuid().ToString()
$districtId = [guid]::NewGuid().ToString()
$legacyBase = [DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$countryLegacy = $legacyBase
$provinceLegacy = $legacyBase + 1
$cityLegacy = $legacyBase + 2
$districtLegacy = $legacyBase + 3
$insert = @"
INSERT INTO platform.regions(id,legacy_id,region_type,title,geo_center) VALUES
('$countryId',$countryLegacy,'country','Codex Proof Country',point(1.1,2.2));
INSERT INTO platform.regions(id,legacy_id,region_type,title,country_id) VALUES
('$provinceId',$provinceLegacy,'province','Codex Proof Province','$countryId');
INSERT INTO platform.regions(id,legacy_id,region_type,title,country_id,province_id) VALUES
('$cityId',$cityLegacy,'city','Codex Proof City','$countryId','$provinceId');
INSERT INTO platform.regions(id,legacy_id,region_type,title,country_id,province_id,city_id) VALUES
('$districtId',$districtLegacy,'district','Codex Proof District','$countryId','$provinceId','$cityId');
"@

$report = $null
try {
    Invoke-Database $insert | Out-Null
    $windowsCountries = Request-Json "$($WindowsApiBaseUrl.TrimEnd('/'))/api/v3/regions/countries"
    $windowsProvincesByUuid = Request-Json "$($WindowsApiBaseUrl.TrimEnd('/'))/api/v3/regions/countries/$countryId/provinces"
    $windowsProvincesByLegacy = Request-Json "$($WindowsApiBaseUrl.TrimEnd('/'))/api/v3/regions/countries/$countryLegacy/provinces"
    $windowsCities = Request-Json "$($WindowsApiBaseUrl.TrimEnd('/'))/api/v3/regions/provinces/$provinceLegacy/cities"
    $windowsDistricts = Request-Json "$($WindowsApiBaseUrl.TrimEnd('/'))/api/v3/regions/cities/$cityLegacy/districts"
    $linuxCountries = Request-Json "$($LinuxApiBaseUrl.TrimEnd('/'))/api/v3/regions/countries"
    $linuxDistricts = Request-Json "$($LinuxApiBaseUrl.TrimEnd('/'))/api/v3/regions/cities/$cityId/districts"
    $legacyCountries = Request-Json "$($WebBaseUrl.TrimEnd('/'))/regions/countries"
    $legacyProvinces = Request-Json "$($WebBaseUrl.TrimEnd('/'))/regions/provincesByCountry/$countryLegacy"
    $legacyCities = Request-Json "$($WebBaseUrl.TrimEnd('/'))/regions/citiesByProvince/$provinceLegacy"
    $legacyDistricts = Request-Json "$($WebBaseUrl.TrimEnd('/'))/regions/districtsByCity/$cityLegacy"
    $invalid = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck "$($WindowsApiBaseUrl.TrimEnd('/'))/api/v3/regions/countries/not-valid/provinces"
    $malformedUuid = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck "$($WindowsApiBaseUrl.TrimEnd('/'))/api/v3/regions/countries/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/provinces"

    $winCountry = @($windowsCountries.json.data | Where-Object public_id -eq $countryId)
    $linuxCountry = @($linuxCountries.json.data | Where-Object public_id -eq $countryId)
    $legacyCountry = @($legacyCountries.json.countries | Where-Object public_id -eq $countryId)
    $legacyProvince = @($legacyProvinces.json.provinces | Where-Object public_id -eq $provinceId)
    $legacyCity = @($legacyCities.json.cities | Where-Object public_id -eq $cityId)
    $legacyDistrict = @($legacyDistricts.json.districts | Where-Object public_id -eq $districtId)
    $migrationVersion = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;')
    $activeSourceRows = [int](Invoke-Database "SELECT count(*) FROM migration.active_source_rows WHERE table_name='regions';")

    $assertions = [ordered]@{
        migration_82_applied = $migrationVersion -eq 82
        windows_country_public = $windowsCountries.response.StatusCode -eq 200 -and $winCountry.Count -eq 1 -and [long]$winCountry[0].legacy_id -eq $countryLegacy
        uuid_and_legacy_parent_equal = ($windowsProvincesByUuid.json.data | ConvertTo-Json -Depth 6 -Compress) -ceq ($windowsProvincesByLegacy.json.data | ConvertTo-Json -Depth 6 -Compress)
        hierarchy_complete = @($windowsCities.json.data | Where-Object public_id -eq $cityId).Count -eq 1 -and @($windowsDistricts.json.data | Where-Object public_id -eq $districtId).Count -eq 1
        linux_runtime_equal = $linuxCountry.Count -eq 1 -and @($linuxDistricts.json.data | Where-Object public_id -eq $districtId).Count -eq 1
        legacy_countries_contract = $legacyCountries.json.code -eq 200 -and $legacyCountry.Count -eq 1 -and [long]$legacyCountry[0].id -eq $countryLegacy
        legacy_provinces_contract = $legacyProvinces.json.code -eq 200 -and $legacyProvince.Count -eq 1 -and [long]$legacyProvince[0].country_id -eq $countryLegacy
        legacy_cities_contract = $legacyCities.json.code -eq 200 -and $legacyCity.Count -eq 1 -and [long]$legacyCity[0].province_id -eq $provinceLegacy
        legacy_districts_contract = $legacyDistricts.json.code -eq 200 -and $legacyDistrict.Count -eq 1 -and [long]$legacyDistrict[0].city_id -eq $cityLegacy
        invalid_identifier_hidden = $invalid.StatusCode -eq 404
        malformed_uuid_hidden = $malformedUuid.StatusCode -eq 404
        no_private_fields_exposed = -not $legacyCountries.response.Content.Contains('payload') -and -not $legacyCountries.response.Content.Contains('run_id')
        empty_source_catalog_supported = $activeSourceRows -eq 0
    }
    $passed = @($assertions.Values | Where-Object { $_ -ne $true }).Count -eq 0
    $report = [ordered]@{
        schema_version = 1
        generated_at = (Get-Date).ToUniversalTime().ToString('o')
        windows_api = $WindowsApiBaseUrl
        linux_api = $LinuxApiBaseUrl
        web = $WebBaseUrl
        fixture = [ordered]@{ country_public_id = $countryId; country_legacy_id = $countryLegacy }
        source_region_rows = $activeSourceRows
        assertions = $assertions
        result = if ($passed) { 'passed' } else { 'failed' }
    }
} finally {
    Invoke-Database "DELETE FROM platform.regions WHERE id IN ('$districtId','$cityId','$provinceId','$countryId');" | Out-Null
}

$remaining = [int](Invoke-Database "SELECT count(*) FROM platform.regions WHERE id IN ('$districtId','$cityId','$provinceId','$countryId');")
$report.assertions.cleanup_complete = $remaining -eq 0
if ($remaining -ne 0) { $report.result = 'failed' }
$absoluteReport = Join-Path $workspace $ReportPath
$directory = Split-Path $absoluteReport -Parent
if (-not (Test-Path $directory)) { New-Item -ItemType Directory -Path $directory | Out-Null }
$report | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $absoluteReport -Encoding utf8
$report | ConvertTo-Json -Depth 8
if ($report.result -ne 'passed') { exit 1 }
