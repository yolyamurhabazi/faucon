param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ReportPath = 'docs/migration-v3/reports/bundle-catalog-v3.json',
    [string]$DatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable',
    [string]$TestDatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3_test?sslmode=disable'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$wslAddress = ((wsl -d Ubuntu -- hostname -I).Trim() -split '\s+')[0]
if ([string]::IsNullOrWhiteSpace($wslAddress)) { throw 'Unable to resolve the Ubuntu WSL address.' }
$apiBaseUrl = "http://${wslAddress}:8081"
$bundleId = [guid]::NewGuid().ToString()
$translationId = [guid]::NewGuid().ToString()
$linkId = [guid]::NewGuid().ToString()
$token = "preuve$([guid]::NewGuid().ToString('N').Substring(0, 10))"
$slug = "pack-migration-$token"
$seedAttempted = $false

function Invoke-Database([string]$Sql) {
    $output = & wsl -d Ubuntu -- env PGPASSWORD=lms_local_only_change_me /usr/bin/psql $DatabaseUrl -A -t -q -v ON_ERROR_STOP=1 -c $Sql
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    return ($output | Out-String).Trim()
}

function Invoke-Json([string]$Uri, [int[]]$ExpectedStatus = @(200)) {
    $response = Invoke-WebRequest -Uri $Uri -Headers @{ Accept = 'application/json'; 'Accept-Language' = 'fr' } -UseBasicParsing -SkipHttpErrorCheck
    if ([int]$response.StatusCode -notin $ExpectedStatus) { throw "Unexpected HTTP $($response.StatusCode) from ${Uri}." }
    return [ordered]@{ Status = [int]$response.StatusCode; Raw = [string]$response.Content; Payload = ([string]$response.Content | ConvertFrom-Json) }
}

try {
    $seedAttempted = $true
    $inserted = Invoke-Database @"
WITH selected AS (
    SELECT course.id, course.teacher_id, course.category_id, course.currency
    FROM learning.courses course
    JOIN identity.accounts teacher ON teacher.id=course.teacher_id
    WHERE course.status='active' AND course.deleted_at IS NULL AND NOT course.is_private
      AND NOT course.only_for_students AND teacher.status='active' AND teacher.deleted_at IS NULL
    ORDER BY course.updated_at DESC,course.id LIMIT 1
)
INSERT INTO learning.bundles(id,creator_id,teacher_id,category_id,slug,status,is_private,only_for_students,
    subscription_enabled,certificate_enabled,price_minor,currency,access_days,points,created_at,updated_at)
SELECT '$bundleId'::uuid,teacher_id,teacher_id,category_id,'$slug','active',false,false,false,true,1900,currency,365,50,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP
FROM selected RETURNING id::text;
"@
    if ($inserted -notmatch "(?m)^$([regex]::Escape($bundleId))$") { throw 'No public migrated course was available to seed the bundle runtime proof.' }
    Invoke-Database "INSERT INTO learning.bundle_translations(id,bundle_id,locale,title,summary,description,seo_description) VALUES ('$translationId'::uuid,'$bundleId'::uuid,'fr','Pack migration $token','Un parcours vérifiable pour la migration.','Ce pack public regroupe des cours migrés et vérifie le catalogue Next.js.','Pack de cours migré et vérifié.');" | Out-Null
    Invoke-Database "INSERT INTO learning.bundle_courses(id,bundle_id,course_id,creator_id,display_order) SELECT '$linkId'::uuid,'$bundleId'::uuid,course.id,course.teacher_id,1 FROM learning.courses course WHERE course.status='active' AND course.deleted_at IS NULL AND NOT course.is_private AND NOT course.only_for_students ORDER BY course.updated_at DESC,course.id LIMIT 1;" | Out-Null

    $catalog = Invoke-Json "$apiBaseUrl/api/v3/bundles?locale=fr&per_page=12"
    $filtered = Invoke-Json "$apiBaseUrl/api/v3/bundles?locale=fr&search=$([uri]::EscapeDataString($token))&pricing=paid&certificate=1&sort=title&per_page=12"
    $detail = Invoke-Json "$apiBaseUrl/api/v3/bundles/$slug`?locale=fr"
    $missing = Invoke-Json "$apiBaseUrl/api/v3/bundles/pack-introuvable-$token" @(404)
    $global = Invoke-Json "$apiBaseUrl/api/v3/search?q=$([uri]::EscapeDataString($token))&type=bundles&locale=fr"
    $catalogPage = Invoke-WebRequest -Uri "$WebBaseUrl/bundles?search=$([uri]::EscapeDataString($token))" -UseBasicParsing -SkipHttpErrorCheck
    $detailPage = Invoke-WebRequest -Uri "$WebBaseUrl/bundles/$slug" -UseBasicParsing -SkipHttpErrorCheck

    Push-Location (Join-Path $root 'apps\backend')
    try {
        & wsl env "LMS_TEST_POSTGRES_URL=$TestDatabaseUrl" /usr/local/go/bin/go test ./internal/bundles -count=1
        if ($LASTEXITCODE -ne 0) { throw 'The bundle visibility and blocking integration tests failed.' }
    }
    finally { Pop-Location }

    $bundle = $detail.Payload.data
    $privateNames = @('legacy_id', 'creator_id', 'teacher_id', 'category_id', 'message_for_reviewer', 'deleted_at')
    $properties = @($bundle.PSObject.Properties.Name)
    $privateLeak = @($privateNames | Where-Object { $_ -in $properties })
    $globalGroups = @($global.Payload.data.groups)
    $globalBundleItems = @($globalGroups | Where-Object { $_.type -eq 'bundles' } | ForEach-Object { $_.items })

    $report = [ordered]@{
        schema_version = 1
        generated_at = (Get-Date).ToUniversalTime().ToString('o')
        endpoints = [ordered]@{ api = $apiBaseUrl; web = $WebBaseUrl }
        catalog = [ordered]@{
            status = $catalog.Status
            total = [int]$catalog.Payload.meta.pagination.total
            filtered_status = $filtered.Status
            filtered_total = [int]$filtered.Payload.meta.pagination.total
            filtered_slug = [string]@($filtered.Payload.data)[0].slug
        }
        detail = [ordered]@{
            status = $detail.Status
            public_id = [string]$bundle.public_id
            slug = [string]$bundle.slug
            courses = @($bundle.courses).Count
            duration_minutes = [int]$bundle.metrics.duration_minutes
            missing_status = $missing.Status
            private_fields_exposed = $privateLeak
        }
        discovery = [ordered]@{
            status = $global.Status
            bundle_results = $globalBundleItems.Count
            canonical_path = if ($globalBundleItems.Count) { [string]$globalBundleItems[0].canonical_url } else { '' }
        }
        rendering = [ordered]@{
            catalog_status = [int]$catalogPage.StatusCode
            detail_status = [int]$detailPage.StatusCode
            catalog_title_present = ([string]$catalogPage.Content).Contains("Pack migration $token")
            detail_title_present = ([string]$detailPage.Content).Contains("Pack migration $token")
            included_course_present = ([string]$detailPage.Content).Contains('Cours inclus')
            broken_empty_image_absent = -not ([string]$catalogPage.Content).Contains('<img src=""') -and -not ([string]$detailPage.Content).Contains('<img src=""')
        }
        security = [ordered]@{
            private_fields_absent = $privateLeak.Count -eq 0
            visibility_and_blocking_integration_tests = 'passed'
            public_identifier_is_uuid = [string]$bundle.public_id -match '^[0-9a-f-]{36}$'
        }
    }

    if ($report.catalog.filtered_total -ne 1 -or $report.catalog.filtered_slug -ne $slug -or $report.detail.courses -lt 1 `
        -or $report.detail.missing_status -ne 404 -or $report.discovery.bundle_results -ne 1 `
        -or $report.discovery.canonical_path -ne "/bundles/$slug" -or -not $report.rendering.catalog_title_present `
        -or -not $report.rendering.detail_title_present -or -not $report.rendering.included_course_present `
        -or -not $report.rendering.broken_empty_image_absent -or -not $report.security.private_fields_absent `
        -or -not $report.security.public_identifier_is_uuid) {
        throw 'The public bundle runtime proof is incomplete.'
    }

    $destination = Join-Path $root $ReportPath
    New-Item -ItemType Directory -Force -Path (Split-Path $destination) | Out-Null
    $report | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $destination -Encoding UTF8
    $checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{
        report = $destination
        sha256 = $checksum
        catalog_total = $report.catalog.total
        filtered_total = $report.catalog.filtered_total
        included_courses = $report.detail.courses
        global_results = $report.discovery.bundle_results
        rendering = "$($report.rendering.catalog_status)|$($report.rendering.detail_status)"
        security = $report.security.visibility_and_blocking_integration_tests
    } | ConvertTo-Json -Depth 5
}
finally {
    if ($seedAttempted) {
        try { Invoke-Database "DELETE FROM learning.bundles WHERE id='$bundleId'::uuid;" | Out-Null } catch { Write-Warning "Temporary bundle cleanup failed: $($_.Exception.Message)" }
    }
}
