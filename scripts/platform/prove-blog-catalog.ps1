param(
    [string]$WebBaseUrl = 'http://127.0.0.1:3000',
    [string]$ReportPath = 'docs/migration-v3/reports/blog-catalog-v3.json',
    [string]$DatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable',
    [string]$TestDatabaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3_test?sslmode=disable'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$wslAddress = ((wsl -d Ubuntu -- hostname -I).Trim() -split '\s+')[0]
if ([string]::IsNullOrWhiteSpace($wslAddress)) { throw 'Unable to resolve the Ubuntu WSL address.' }
$apiBaseUrl = "http://${wslAddress}:8081"

$authorId = [guid]::NewGuid().ToString()
$categoryId = [guid]::NewGuid().ToString()
$categoryTranslationId = [guid]::NewGuid().ToString()
$articleId = [guid]::NewGuid().ToString()
$relatedId = [guid]::NewGuid().ToString()
$draftId = [guid]::NewGuid().ToString()
$articleTranslationId = [guid]::NewGuid().ToString()
$relatedTranslationId = [guid]::NewGuid().ToString()
$draftTranslationId = [guid]::NewGuid().ToString()
$relationId = [guid]::NewGuid().ToString()
$token = "preuve$([guid]::NewGuid().ToString('N').Substring(0, 10))"
$slug = "innovation-$token"
$relatedSlug = "suite-$token"
$draftSlug = "brouillon-$token"
$seedAttempted = $false

function Invoke-Database([string]$Sql) {
    $output = & wsl -d Ubuntu -- env PGPASSWORD=lms_local_only_change_me /usr/bin/psql $DatabaseUrl -A -t -q -v ON_ERROR_STOP=1 -c $Sql
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    return ($output | Out-String).Trim()
}

function Invoke-Json([string]$Uri, [int[]]$ExpectedStatus = @(200)) {
    $response = Invoke-WebRequest -Uri $Uri -Headers @{ Accept = 'application/json'; 'Accept-Language' = 'fr' } -UseBasicParsing -SkipHttpErrorCheck
    if ([int]$response.StatusCode -notin $ExpectedStatus) { throw "Unexpected HTTP $($response.StatusCode) from ${Uri}." }
    return [ordered]@{ Status = [int]$response.StatusCode; Payload = ([string]$response.Content | ConvertFrom-Json) }
}

try {
    $seedAttempted = $true
    Invoke-Database "INSERT INTO identity.accounts(id,display_name,username,status,contact_verified) VALUES('$authorId'::uuid,'Auteure Innovation $token','auteure-$token','active',true);" | Out-Null
    Invoke-Database "INSERT INTO community.blog_categories(id,slug) VALUES('$categoryId'::uuid,'technologie-$token');" | Out-Null
    Invoke-Database "INSERT INTO community.blog_category_translations(id,category_id,locale,title,subtitle) VALUES('$categoryTranslationId'::uuid,'$categoryId'::uuid,'fr','Technologie $token','Innovations vérifiées');" | Out-Null
    Invoke-Database @"
INSERT INTO community.blog_posts(id,category_id,author_id,slug,status,view_count,study_time_minutes,comments_enabled,created_at,updated_at) VALUES
('$articleId'::uuid,'$categoryId'::uuid,'$authorId'::uuid,'$slug','published',91,8,true,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
('$relatedId'::uuid,'$categoryId'::uuid,'$authorId'::uuid,'$relatedSlug','published',17,4,true,CURRENT_TIMESTAMP - INTERVAL '1 minute',CURRENT_TIMESTAMP),
('$draftId'::uuid,'$categoryId'::uuid,'$authorId'::uuid,'$draftSlug','pending',999,3,true,CURRENT_TIMESTAMP + INTERVAL '1 minute',CURRENT_TIMESTAMP);
"@ | Out-Null
    Invoke-Database @"
INSERT INTO community.blog_post_translations(id,post_id,locale,title,subtitle,description,meta_description,content) VALUES
('$articleTranslationId'::uuid,'$articleId'::uuid,'fr','Innovation vérifiable $token','Du LMS vers l impact','Une analyse publique et sûre du parcours professionnel.','Innovation, apprentissage et impact professionnel.','<p>Cette preuve $token valide le rendu sans exécuter de contenu HTML.</p><script>window.__blogProofLeak=true</script>'),
('$relatedTranslationId'::uuid,'$relatedId'::uuid,'fr','La suite $token','Article associé','Une ressource complémentaire.','Article associé.','Contenu public complémentaire.'),
('$draftTranslationId'::uuid,'$draftId'::uuid,'fr','Secret $token','Brouillon','Ce brouillon ne doit jamais être public.','Brouillon privé.','Contenu non publié.');
"@ | Out-Null
    Invoke-Database "INSERT INTO community.blog_related_posts(id,post_id,related_post_id,display_order) VALUES('$relationId'::uuid,'$articleId'::uuid,'$relatedId'::uuid,1);" | Out-Null

    $catalog = Invoke-Json "$apiBaseUrl/api/v3/blog?locale=fr&per_page=12"
    $filtered = Invoke-Json "$apiBaseUrl/api/v3/blog?locale=fr&search=$([uri]::EscapeDataString($token))&category=technologie-$token&sort=popular&per_page=12"
    $detail = Invoke-Json "$apiBaseUrl/api/v3/blog/$slug`?locale=fr"
    $detailById = Invoke-Json "$apiBaseUrl/api/v3/blog/$articleId`?locale=fr"
    $draft = Invoke-Json "$apiBaseUrl/api/v3/blog/$draftSlug`?locale=fr" @(404)
    $categories = Invoke-Json "$apiBaseUrl/api/v3/blog/categories?locale=fr"
    $global = Invoke-Json "$apiBaseUrl/api/v3/search?q=$([uri]::EscapeDataString($token))&type=blog&locale=fr"
    $catalogPage = Invoke-WebRequest -Uri "$WebBaseUrl/blog?search=$([uri]::EscapeDataString($token))&category=technologie-$token&sort=popular" -UseBasicParsing -SkipHttpErrorCheck
    $detailPage = Invoke-WebRequest -Uri "$WebBaseUrl/blog/$slug" -UseBasicParsing -SkipHttpErrorCheck

    Push-Location (Join-Path $root 'apps\backend')
    try {
        & wsl env "LMS_TEST_POSTGRES_URL=$TestDatabaseUrl" /usr/local/go/bin/go test ./internal/community ./internal/discovery -count=1
        if ($LASTEXITCODE -ne 0) { throw 'The blog visibility, blocking or discovery integration tests failed.' }
    }
    finally { Pop-Location }

    $article = $detail.Payload.data
    $filteredItems = @($filtered.Payload.data)
    $category = @($categories.Payload.data | Where-Object { $_.public_id -eq $categoryId })
    $globalItems = @($global.Payload.data.groups | Where-Object { $_.type -eq 'blog' } | ForEach-Object { $_.items })
    $globalArticle = @($globalItems | Where-Object { $_.canonical_url -eq "/blog/$slug" })
    $privateNames = @('legacy_id', 'author_id', 'category_id', 'email', 'phone', 'deleted_at')
    $privateLeak = @($privateNames | Where-Object { $_ -in @($article.PSObject.Properties.Name) })
    $catalogHtml = [string]$catalogPage.Content
    $detailHtml = [string]$detailPage.Content

    $report = [ordered]@{
        schema_version = 1
        generated_at = (Get-Date).ToUniversalTime().ToString('o')
        endpoints = [ordered]@{ api = $apiBaseUrl; web = $WebBaseUrl }
        catalog = [ordered]@{
            status = $catalog.Status
            total = [int]$catalog.Payload.meta.pagination.total
            filtered_status = $filtered.Status
            filtered_total = [int]$filtered.Payload.meta.pagination.total
            ordered_slugs = @($filteredItems | ForEach-Object { $_.slug })
        }
        detail = [ordered]@{
            status = $detail.Status
            by_public_id_status = $detailById.Status
            public_id = [string]$article.public_id
            slug = [string]$article.slug
            related_posts = @($article.related).Count
            draft_status = $draft.Status
            category_posts = if ($category.Count) { [int]$category[0].posts } else { -1 }
            private_fields_exposed = $privateLeak
        }
        discovery = [ordered]@{
            status = $global.Status
            blog_results = $globalItems.Count
            canonical_path = if ($globalArticle.Count) { [string]$globalArticle[0].canonical_url } else { '' }
        }
        rendering = [ordered]@{
            catalog_status = [int]$catalogPage.StatusCode
            detail_status = [int]$detailPage.StatusCode
            catalog_title_present = $catalogHtml.Contains("Innovation vérifiable $token")
            detail_title_present = $detailHtml.Contains("Innovation vérifiable $token")
            related_title_present = $detailHtml.Contains("La suite $token")
            raw_script_not_rendered = -not $detailHtml.Contains('<script>window.__blogProofLeak=true</script>')
            empty_image_absent = -not $catalogHtml.Contains('<img src=""') -and -not $detailHtml.Contains('<img src=""')
        }
        security = [ordered]@{
            pending_article_hidden = $draft.Status -eq 404
            private_fields_absent = $privateLeak.Count -eq 0
            public_identifier_is_uuid = [string]$article.public_id -match '^[0-9a-f-]{36}$'
            visibility_blocking_and_discovery_tests = 'passed'
        }
    }

    if ($report.catalog.filtered_total -ne 2 -or $report.catalog.ordered_slugs[0] -ne $slug `
        -or $report.detail.related_posts -ne 1 -or $report.detail.draft_status -ne 404 `
        -or $report.detail.category_posts -ne 2 -or $report.discovery.blog_results -ne 2 `
        -or $report.discovery.canonical_path -ne "/blog/$slug" -or -not $report.rendering.catalog_title_present `
        -or -not $report.rendering.detail_title_present -or -not $report.rendering.related_title_present `
        -or -not $report.rendering.raw_script_not_rendered -or -not $report.rendering.empty_image_absent `
        -or -not $report.security.private_fields_absent -or -not $report.security.public_identifier_is_uuid) {
        throw "The public blog runtime proof is incomplete: $($report | ConvertTo-Json -Depth 10 -Compress)"
    }

    $destination = Join-Path $root $ReportPath
    New-Item -ItemType Directory -Force -Path (Split-Path $destination) | Out-Null
    $report | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $destination -Encoding UTF8
    $checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{
        report = $destination
        sha256 = $checksum
        filtered_articles = $report.catalog.filtered_total
        related_articles = $report.detail.related_posts
        category_count = $report.detail.category_posts
        global_results = $report.discovery.blog_results
        rendering = "$($report.rendering.catalog_status)|$($report.rendering.detail_status)"
        security = $report.security.visibility_blocking_and_discovery_tests
    } | ConvertTo-Json -Depth 5
}
finally {
    if ($seedAttempted) {
        try { Invoke-Database "DELETE FROM community.blog_posts WHERE id=ANY(ARRAY['$articleId'::uuid,'$relatedId'::uuid,'$draftId'::uuid]); DELETE FROM community.blog_categories WHERE id='$categoryId'::uuid; DELETE FROM identity.accounts WHERE id='$authorId'::uuid;" | Out-Null }
        catch { Write-Warning "Temporary blog proof cleanup failed: $($_.Exception.Message)" }
    }
}
