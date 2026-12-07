param(
    [string]$WindowsAPI = 'http://127.0.0.1:8081',
    [string]$WebURL = 'http://127.0.0.1:3000',
    [string]$ReportPath = 'docs/migration-v3/reports/research-directories-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath
$linuxAddress = ((wsl -d Ubuntu -- hostname -I).Trim() -split '\s+')[0]
if ([string]::IsNullOrWhiteSpace($linuxAddress)) { throw 'Unable to resolve the WSL API address.' }
$linuxAPI = "http://${linuxAddress}:8081"
$accountID = [guid]::NewGuid().ToString()
$publicRecordID = [guid]::NewGuid().ToString()
$privateRecordID = [guid]::NewGuid().ToString()
$publicAuthorID = [guid]::NewGuid().ToString()
$privateAuthorID = [guid]::NewGuid().ToString()
$subjectID = [guid]::NewGuid().ToString()
$suffix = ([guid]::NewGuid().ToString('N')).Substring(0, 10)
$subjectSlug = "qa-research-$suffix"
$orcid = "qa-orcid-$suffix"
$legacyBase = -([DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds())

function Invoke-PsqlScalar {
    param([string]$Sql)
    $result = $Sql | wsl -d Ubuntu -- env PGPASSWORD=lms_local_only_change_me psql -v ON_ERROR_STOP=1 -h 127.0.0.1 -p 54320 -U lms -d lms_v3 -At
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL verification failed.' }
    return ($result | Out-String).Trim()
}

function Invoke-Json {
    param([string]$Uri)
    try {
        $response = Invoke-WebRequest -Uri $Uri -UseBasicParsing -TimeoutSec 20 -Headers @{ Accept = 'application/json' }
        return @{ status = [int]$response.StatusCode; payload = ($response.Content | ConvertFrom-Json) }
    }
    catch {
        if ($null -eq $_.Exception.Response -or [string]::IsNullOrWhiteSpace([string]$_.ErrorDetails.Message)) { throw }
        return @{ status = [int]$_.Exception.Response.StatusCode; payload = ([string]$_.ErrorDetails.Message | ConvertFrom-Json) }
    }
}

try {
    $seed = @"
INSERT INTO identity.accounts (id, legacy_id, display_name, status)
VALUES ('$accountID'::uuid, $legacyBase, 'QA Research Directories', 'active');
INSERT INTO research.subjects (id, legacy_id, slug, active, created_at, updated_at)
VALUES ('$subjectID'::uuid, $legacyBase, '$subjectSlug', true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
INSERT INTO research.subject_translations (legacy_id, subject_id, locale, title, description)
VALUES ($legacyBase, '$subjectID'::uuid, 'fr', 'Domaine QA $suffix', 'Domaine temporaire utilisé par la preuve automatisée.');
INSERT INTO research.records (id, legacy_id, owner_id, slug, type, language, status, publication_claim, access_level, rights_confirmed, published_at, created_at, updated_at)
VALUES
('$publicRecordID'::uuid, $legacyBase, '$accountID'::uuid, 'publication-qa-$suffix', 'journal_article', 'fr', 'published', 'community_deposit', 'public', true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
('$privateRecordID'::uuid, $($legacyBase - 1), '$accountID'::uuid, 'publication-privee-qa-$suffix', 'journal_article', 'fr', 'draft', 'community_deposit', 'private', true, NULL, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
INSERT INTO research.record_translations (legacy_id, record_id, locale, title, abstract)
VALUES
($legacyBase, '$publicRecordID'::uuid, 'fr', 'Publication QA $suffix', 'Publication publique temporaire.'),
($($legacyBase - 1), '$privateRecordID'::uuid, 'fr', 'Publication privée QA $suffix', 'Ce contenu ne doit jamais être visible.');
INSERT INTO research.record_subjects (legacy_id, record_id, subject_id, is_primary)
VALUES ($legacyBase, '$publicRecordID'::uuid, '$subjectID'::uuid, true);
INSERT INTO research.contributors (id, legacy_id, record_id, position, role, display_name, orcid, orcid_verified, is_corresponding, created_at, updated_at)
VALUES
('$publicAuthorID'::uuid, $legacyBase, '$publicRecordID'::uuid, 1, 'author', 'Auteur QA $suffix', '$orcid', false, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
('$privateAuthorID'::uuid, $($legacyBase - 1), '$privateRecordID'::uuid, 1, 'author', 'Auteur privé QA $suffix', NULL, false, false, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
"@
    Invoke-PsqlScalar $seed | Out-Null

    $windowsAuthor = Invoke-Json "$WindowsAPI/api/v3/research/authors/${publicAuthorID}?locale=fr&per_page=12"
    $linuxAuthor = Invoke-Json "$linuxAPI/api/v3/research/authors/${publicAuthorID}?locale=fr&per_page=12"
    $privateAuthor = Invoke-Json "$WindowsAPI/api/v3/research/authors/${privateAuthorID}?locale=fr"
    $orcidCatalog = Invoke-Json "$WindowsAPI/api/v3/research?author=$orcid&locale=fr&per_page=12"
    $authorPage = Invoke-WebRequest "$WebURL/research/authors/$publicAuthorID" -UseBasicParsing -TimeoutSec 20
    $subjectPage = Invoke-WebRequest "$WebURL/research/subjects/$subjectSlug" -UseBasicParsing -TimeoutSec 20

    $assertions = [ordered]@{
        windows_author_public = $windowsAuthor.status -eq 200 -and $windowsAuthor.payload.data.contributor.public_id -eq $publicAuthorID
        linux_author_public = $linuxAuthor.status -eq 200 -and $linuxAuthor.payload.data.contributor.public_id -eq $publicAuthorID
        runtime_contract_equal = ($windowsAuthor.payload.data | ConvertTo-Json -Compress -Depth 20) -eq ($linuxAuthor.payload.data | ConvertTo-Json -Compress -Depth 20)
        private_author_hidden = $privateAuthor.status -eq 404 -and $privateAuthor.payload.error.code -eq 'not_found'
        exact_orcid_filter = $orcidCatalog.status -eq 200 -and @($orcidCatalog.payload.data).Count -eq 1 -and $orcidCatalog.payload.data[0].public_id -eq $publicRecordID
        author_page_native = $authorPage.StatusCode -eq 200 -and $authorPage.Content.Contains("Auteur QA $suffix") -and $authorPage.Content.Contains('Auteur scientifique')
        subject_page_native = $subjectPage.StatusCode -eq 200 -and $subjectPage.Content.Contains("Domaine QA $suffix") -and $subjectPage.Content.Contains('Domaine scientifique')
    }
    $passed = -not ($assertions.Values -contains $false)
    $report = [ordered]@{
        schema_version = 1
        generated_at = (Get-Date).ToUniversalTime().ToString('o')
        passed = $passed
        runtimes = @{ windows_api = $WindowsAPI; linux_api = $linuxAPI; next = $WebURL }
        evidence = @{ author_public_id = $publicAuthorID; subject_slug = $subjectSlug; public_record_id = $publicRecordID }
        assertions = $assertions
    }
    New-Item -ItemType Directory -Force -Path (Split-Path $reportFile -Parent) | Out-Null
    $report | ConvertTo-Json -Depth 8 | Set-Content -Path $reportFile -Encoding utf8
    $hash = (Get-FileHash $reportFile -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{ report = $reportFile; sha256 = $hash; passed = $passed; assertions = $assertions } | ConvertTo-Json -Depth 8
    if (-not $passed) { exit 1 }
}
finally {
    $cleanup = "DELETE FROM research.records WHERE id IN ('$publicRecordID'::uuid,'$privateRecordID'::uuid); DELETE FROM research.subjects WHERE id='$subjectID'::uuid; DELETE FROM identity.accounts WHERE id='$accountID'::uuid;"
    try { Invoke-PsqlScalar $cleanup | Out-Null } catch { Write-Warning "Research directory proof cleanup failed: $($_.Exception.Message)" }
}
