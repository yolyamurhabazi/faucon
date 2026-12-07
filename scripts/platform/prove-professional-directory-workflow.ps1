param(
    [string]$ApiBaseUrl = 'http://localhost:8081',
    [string]$WebBaseUrl = 'http://localhost:3000'
)

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$privateAccountId = 'b2810000-0000-4000-8000-000000000001'
$privateProfileId = 'b2810000-0000-4000-8000-000000000002'
$privateSlug = 'qa-private-professional-profile'
$privateName = 'Profil confidentiel QA'
$privateEmail = 'private-professional-qa@example.invalid'
$privateMobile = '+999000000001'

function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('--', 'env', 'PGPASSWORD=lms_local_only_change_me', 'psql', $databaseUrl, '-v', 'ON_ERROR_STOP=1', '-q')
    if ($Scalar) { $arguments += @('-A', '-t') }
    $arguments += @('-c', $Sql)
    $output = & wsl @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    return $output
}

function Invoke-ProfessionalImport {
    $command = "cd /mnt/c/laragon/www/lms/apps/backend && LMS_POSTGRES_URL='$databaseUrl' /usr/local/go/bin/go run ./cmd/import-professional --strict-counts=true"
    & wsl -d Ubuntu -- bash -lc $command | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Professional import failed.' }
}

function Invoke-PublicRequest([string]$Uri) {
    Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri $Uri -Headers @{ Accept = 'application/json'; 'Accept-Language' = 'fr' }
}

function Read-Json([object]$Response) {
    if (-not $Response.Content) { return $null }
    return $Response.Content | ConvertFrom-Json
}

function Contains-PrivateValue([string]$Content, [string]$Value) {
    return -not [string]::IsNullOrWhiteSpace($Value) -and $Content.Contains($Value, [StringComparison]::OrdinalIgnoreCase)
}

$result = [ordered]@{}

try {
    Invoke-ProfessionalImport
    Invoke-ProfessionalImport

    $reconciliation = Invoke-Database @"
WITH current_run AS (
  SELECT id FROM migration.runs
  WHERE status IN ('loaded','reconciled')
    AND EXISTS (SELECT 1 FROM migration.active_source_rows row WHERE row.run_id=migration.runs.id)
  ORDER BY started_at DESC LIMIT 1
)
SELECT
  (SELECT count(*) FROM migration.active_source_rows WHERE run_id=(SELECT id FROM current_run) AND table_name='skill_categories')::text || ':' || (SELECT count(*) FROM professional.skill_categories WHERE legacy_id IS NOT NULL)::text || '|' ||
  (SELECT count(*) FROM migration.active_source_rows WHERE run_id=(SELECT id FROM current_run) AND table_name='skill_category_translations')::text || ':' || (SELECT count(*) FROM professional.skill_category_translations WHERE legacy_id IS NOT NULL)::text || '|' ||
  (SELECT count(*) FROM migration.active_source_rows WHERE run_id=(SELECT id FROM current_run) AND table_name='skills')::text || ':' || (SELECT count(*) FROM professional.skills WHERE legacy_id IS NOT NULL)::text || '|' ||
  (SELECT count(*) FROM migration.active_source_rows WHERE run_id=(SELECT id FROM current_run) AND table_name='skill_translations')::text || ':' || (SELECT count(*) FROM professional.skill_translations WHERE legacy_id IS NOT NULL)::text || '|' ||
  (SELECT count(*) FROM migration.active_source_rows WHERE run_id=(SELECT id FROM current_run) AND table_name='professional_profiles')::text || ':' || (SELECT count(*) FROM professional.profiles WHERE legacy_id IS NOT NULL)::text || '|' ||
  (SELECT count(*) FROM migration.active_source_rows WHERE run_id=(SELECT id FROM current_run) AND table_name='user_skills')::text || ':' || (SELECT count(*) FROM professional.user_skills WHERE legacy_id IS NOT NULL)::text || '|' ||
  (SELECT count(*) FROM migration.active_source_rows WHERE run_id=(SELECT id FROM current_run) AND table_name='skill_evidences')::text || ':' || (SELECT count(*) FROM professional.skill_evidences WHERE legacy_id IS NOT NULL)::text;
"@ -Scalar
    $pairs = $reconciliation.Split('|')
    $reconciled = $true
    foreach ($pair in $pairs) {
        $values = $pair.Split(':')
        if ($values.Count -ne 2 -or [int]$values[0] -ne [int]$values[1]) { $reconciled = $false }
    }

    $sourceProfile = Invoke-Database @"
SELECT profile.id::text || '|' || profile.slug || '|' || COALESCE(account.email::text,'') || '|' || COALESCE(account.mobile,'')
FROM professional.profiles profile
JOIN identity.accounts account ON account.id=profile.account_id
WHERE profile.legacy_id IS NOT NULL
ORDER BY profile.legacy_id
LIMIT 1;
"@ -Scalar
    $source = $sourceProfile.Split('|')
    $publicId = $source[0]
    $slug = $source[1]
    $sourceEmail = $source[2]
    $sourceMobile = $source[3]

    Invoke-Database @"
DELETE FROM professional.profiles WHERE id='$privateProfileId'::uuid OR slug='$privateSlug';
DELETE FROM identity.accounts WHERE id='$privateAccountId'::uuid OR email='$privateEmail';
INSERT INTO identity.accounts (id,display_name,username,email,mobile,status,contact_verified)
VALUES ('$privateAccountId'::uuid,'$privateName','qa_private_professional','$privateEmail','$privateMobile','active',true);
INSERT INTO professional.profiles (id,account_id,slug,professional_title,summary,availability,location,preferred_work_arrangement,is_public)
VALUES ('$privateProfileId'::uuid,'$privateAccountId'::uuid,'$privateSlug','Titre privé QA','Ce résumé ne doit jamais être public.','open_to_freelance','Lieu privé QA','remote',false);
"@ | Out-Null

    $detailResponse = Invoke-PublicRequest "$ApiBaseUrl/api/v3/profiles/$slug`?locale=fr"
    $detail = Read-Json $detailResponse
    $idResponse = Invoke-PublicRequest "$ApiBaseUrl/api/v3/profiles/$publicId`?locale=fr"
    $idDetail = Read-Json $idResponse
    $combinedResponse = Invoke-PublicRequest "$ApiBaseUrl/api/v3/profiles?search=Python&skill=python&availability=open_to_both&location=Johannesburg&work_arrangement=remote&sort=title&locale=fr&per_page=12"
    $combined = Read-Json $combinedResponse
    $freelancerResponse = Invoke-PublicRequest "$ApiBaseUrl/api/v3/freelancers?search=Python&skill=python&location=Johannesburg&work_arrangement=remote&sort=title&locale=fr&per_page=12"
    $freelancers = Read-Json $freelancerResponse
    $privateSearchResponse = Invoke-PublicRequest "$ApiBaseUrl/api/v3/profiles?search=$([uri]::EscapeDataString($privateName))&locale=fr"
    $privateSearch = Read-Json $privateSearchResponse
    $privateDetailResponse = Invoke-PublicRequest "$ApiBaseUrl/api/v3/profiles/$privateSlug`?locale=fr"

    $portfolioPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/portfolios?search=Python&skill=python&availability=open_to_both&location=Johannesburg&work_arrangement=remote&sort=title"
    $freelancerPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/freelancers?search=Python&skill=python&location=Johannesburg&work_arrangement=remote&sort=title"
    $detailPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/portfolio/$slug"
    $qrImage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/qr/$publicId/image.svg"
    try {
        $qrRedirect = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/qr/$publicId" -MaximumRedirection 0 -ErrorAction Stop
    }
    catch {
        $qrRedirect = $_.Exception.Response
    }

    $publicContent = @(
        $detailResponse.Content,
        $idResponse.Content,
        $combinedResponse.Content,
        $freelancerResponse.Content,
        $portfolioPage.Content,
        $freelancerPage.Content,
        $detailPage.Content
    ) -join "`n"

    $result.reconciliation = $reconciliation
    $result.idempotent_import_reconciled = $reconciled
    $result.api_detail_status = [int]$detailResponse.StatusCode
    $result.api_public_id_resolves_same_profile = [int]$idResponse.StatusCode -eq 200 -and $idDetail.data.slug -eq $slug
    $result.api_visible_skill_count = @($detail.data.skills).Count
    $result.api_verified_evidence = [int]$detail.data.metrics.verified_evidence
    $result.combined_filter_status = [int]$combinedResponse.StatusCode
    $result.combined_filter_total = [int]$combined.meta.pagination.total
    $result.combined_filter_returns_profile = @($combined.data | Where-Object slug -eq $slug).Count -eq 1
    $result.freelancer_filter_status = [int]$freelancerResponse.StatusCode
    $result.freelancer_filter_returns_profile = @($freelancers.data | Where-Object slug -eq $slug).Count -eq 1
    $result.portfolios_page_status = [int]$portfolioPage.StatusCode
    $result.portfolios_page_preserves_filters = $portfolioPage.Content.Contains('Python') -and $portfolioPage.Content.Contains('Johannesburg')
    $result.freelancers_page_status = [int]$freelancerPage.StatusCode
    $result.portfolio_detail_status = [int]$detailPage.StatusCode
    $result.portfolio_detail_contains_skills = $detailPage.Content.Contains('Compétences') -and $detailPage.Content.Contains('Développement web')
    $result.qr_svg_status = [int]$qrImage.StatusCode
    $result.qr_svg_is_real_image = [string]$qrImage.Headers['Content-Type'] -like 'image/svg+xml*' -and $qrImage.Content.Contains('<svg') -and $qrImage.Content.Contains('<path')
    $result.qr_redirect_status = [int]$qrRedirect.StatusCode
    $result.qr_redirect_is_stable = [string]$qrRedirect.Headers.Location -like "*/portfolio/$slug`?source=qr"
    $result.private_search_total = [int]$privateSearch.meta.pagination.total
    $result.private_detail_status = [int]$privateDetailResponse.StatusCode
    $result.private_profile_hidden = [int]$privateSearch.meta.pagination.total -eq 0 -and [int]$privateDetailResponse.StatusCode -eq 404 -and -not $publicContent.Contains($privateName)
    $result.source_email_not_exposed = -not (Contains-PrivateValue $publicContent $sourceEmail)
    $result.source_mobile_not_exposed = -not (Contains-PrivateValue $publicContent $sourceMobile)
}
finally {
    Invoke-Database @"
DELETE FROM professional.profiles WHERE id='$privateProfileId'::uuid OR slug='$privateSlug';
DELETE FROM identity.accounts WHERE id='$privateAccountId'::uuid OR email='$privateEmail';
"@ | Out-Null
}

$cleanup = Invoke-Database "SELECT (SELECT count(*) FROM professional.profiles WHERE id='$privateProfileId'::uuid OR slug='$privateSlug')::text || '|' || (SELECT count(*) FROM identity.accounts WHERE id='$privateAccountId'::uuid OR email='$privateEmail')::text;" -Scalar
$result.cleanup = $cleanup

$failed = @()
foreach ($name in @(
    'idempotent_import_reconciled',
    'api_public_id_resolves_same_profile',
    'combined_filter_returns_profile',
    'freelancer_filter_returns_profile',
    'portfolios_page_preserves_filters',
    'portfolio_detail_contains_skills',
    'qr_svg_is_real_image',
    'qr_redirect_is_stable',
    'private_profile_hidden',
    'source_email_not_exposed',
    'source_mobile_not_exposed'
)) {
    if (-not [bool]$result[$name]) { $failed += $name }
}
if ($result.api_detail_status -ne 200 -or $result.combined_filter_status -ne 200 -or $result.freelancer_filter_status -ne 200 -or
    $result.portfolios_page_status -ne 200 -or $result.freelancers_page_status -ne 200 -or $result.portfolio_detail_status -ne 200 -or
    $result.qr_svg_status -ne 200 -or $result.qr_redirect_status -ne 307 -or $result.private_detail_status -ne 404 -or $result.cleanup -ne '0|0') {
    $failed += 'status_or_cleanup_invariant'
}

$result | ConvertTo-Json -Depth 6
if ($failed.Count -gt 0) { throw "Professional directory proof failed: $($failed -join ', ')" }
