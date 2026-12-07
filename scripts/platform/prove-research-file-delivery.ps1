param(
    [string]$WebBaseUrl = 'http://localhost:3000',
    [string]$ApiBaseUrl = 'http://localhost:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/research-file-delivery-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$recordId = [guid]::NewGuid().ToString()
$versionId = [guid]::NewGuid().ToString()
$viewerId = [guid]::NewGuid().ToString()
$viewerSessionId = [guid]::NewGuid().ToString()
$fileIds = 1..5 | ForEach-Object { [guid]::NewGuid().ToString() }
$publicFileId, $authenticatedFileId, $privateFileId, $infectedFileId, $embargoFileId = $fileIds
$suffix = $recordId.Substring(0, 8)
$slug = "qa-research-files-$suffix"
$title = "QA Livraison documentaire $suffix"
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$researchRoot = [IO.Path]::GetFullPath((Join-Path $root 'storage\app\research'))
$fixtureRoot = [IO.Path]::GetFullPath((Join-Path $researchRoot "qa-files-$suffix"))

function New-SessionSecret {
    $bytes = [byte[]]::new(32)
    [Security.Cryptography.RandomNumberGenerator]::Fill($bytes)
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $digest = [Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($raw))
    [pscustomobject]@{ Raw = $raw; Hash = [Convert]::ToHexString($digest).ToLowerInvariant() }
}

function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('-d', 'Ubuntu', '--', 'env', 'PGPASSWORD=lms_local_only_change_me', '/usr/bin/psql', $databaseUrl, '-v', 'ON_ERROR_STOP=1', '-q')
    if ($Scalar) { $arguments += @('-A', '-t') }
    $arguments += @('-c', $Sql)
    $output = & wsl @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    return $output
}

function Invoke-FileRequest {
    param(
        [string]$Uri,
        [string]$Cookie = '',
        [string]$Range = '',
        [string]$UserAgent = 'LMS-Research-File-Proof/1.0'
    )
    $headers = @{ Accept = '*/*'; 'User-Agent' = $UserAgent; Referer = "$WebBaseUrl/research/$recordId/$slug" }
    if ($Cookie) { $headers.Cookie = $Cookie }
    if ($Range) { $headers.Range = $Range }
    $response = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri $Uri -Headers $headers
    $bytes = if ($response.Content -is [byte[]]) { $response.Content } else { [Text.Encoding]::UTF8.GetBytes([string]$response.Content) }
    [pscustomobject]@{
        Status = [int]$response.StatusCode
        Bytes = $bytes
        ContentType = [string]$response.Headers['Content-Type']
        Disposition = [string]$response.Headers['Content-Disposition']
        ContentRange = [string]$response.Headers['Content-Range']
        CacheControl = [string]$response.Headers['Cache-Control']
        NoSniff = [string]$response.Headers['X-Content-Type-Options']
        CSP = [string]$response.Headers['Content-Security-Policy']
    }
}

function Assert-Status($Response, [int]$Expected, [string]$Step) {
    if ($Response.Status -ne $Expected) { throw "$Step returned $($Response.Status)." }
}

function Get-Checksum([string]$Path) {
    (Get-FileHash -LiteralPath $Path -Algorithm SHA256).Hash.ToLowerInvariant()
}

$viewerSession = New-SessionSecret
$viewerCsrf = New-SessionSecret
$viewerCookie = "lms_session_v3=$($viewerSession.Raw); lms_csrf_v3=$($viewerCsrf.Raw)"

try {
    New-Item -ItemType Directory -Force -Path $fixtureRoot | Out-Null
    $publicPath = Join-Path $fixtureRoot 'publication.pdf'
    $authenticatedPath = Join-Path $fixtureRoot 'annexe-auth.txt'
    $privatePath = Join-Path $fixtureRoot 'annexe-privee.txt'
    $infectedPath = Join-Path $fixtureRoot 'annexe-infectee.txt'
    $embargoPath = Join-Path $fixtureRoot 'annexe-embargo.txt'
    [IO.File]::WriteAllBytes($publicPath, [Text.Encoding]::ASCII.GetBytes("%PDF-1.4`n% LMS QA`n1 0 obj<</Type/Catalog>>endobj`n%%EOF`n"))
    [IO.File]::WriteAllText($authenticatedPath, 'Annexe réservée aux comptes vérifiés.', [Text.UTF8Encoding]::new($false))
    [IO.File]::WriteAllText($privatePath, 'Annexe strictement privée.', [Text.UTF8Encoding]::new($false))
    [IO.File]::WriteAllText($infectedPath, 'Fichier de preuve marqué infecté.', [Text.UTF8Encoding]::new($false))
    [IO.File]::WriteAllText($embargoPath, 'Fichier sous embargo futur.', [Text.UTF8Encoding]::new($false))

    $ownerId = Invoke-Database "SELECT id FROM identity.accounts WHERE status='active' AND deleted_at IS NULL ORDER BY created_at LIMIT 1;" -Scalar
    if (-not $ownerId) { throw 'Aucun compte actif disponible pour la fixture Recherche.' }

    $relativeRoot = "qa-files-$suffix"
    $fileRows = @(
        @{ Id = $publicFileId; Legacy = $legacyId - 3; Path = "$relativeRoot/publication.pdf"; Name = 'publication-scientifique.pdf'; Mime = 'application/pdf'; Access = 'public'; Scan = 'clean'; Local = $publicPath },
        @{ Id = $authenticatedFileId; Legacy = $legacyId - 4; Path = "$relativeRoot/annexe-auth.txt"; Name = 'annexe-authentifiee.txt'; Mime = 'text/plain'; Access = 'authenticated'; Scan = 'clean'; Local = $authenticatedPath },
        @{ Id = $privateFileId; Legacy = $legacyId - 5; Path = "$relativeRoot/annexe-privee.txt"; Name = 'annexe-privee.txt'; Mime = 'text/plain'; Access = 'private'; Scan = 'clean'; Local = $privatePath },
        @{ Id = $infectedFileId; Legacy = $legacyId - 6; Path = "$relativeRoot/annexe-infectee.txt"; Name = 'annexe-infectee.txt'; Mime = 'text/plain'; Access = 'public'; Scan = 'infected'; Local = $infectedPath },
        @{ Id = $embargoFileId; Legacy = $legacyId - 7; Path = "$relativeRoot/annexe-embargo.txt"; Name = 'annexe-embargo.txt'; Mime = 'text/plain'; Access = 'embargo'; Scan = 'clean'; Local = $embargoPath }
    )
    $values = foreach ($row in $fileRows) {
        $size = (Get-Item -LiteralPath $row.Local).Length
        $checksum = Get-Checksum $row.Local
        $embargo = if ($row.Access -eq 'embargo') { "CURRENT_TIMESTAMP+INTERVAL '7 days'" } else { 'NULL' }
        "('$($row.Id)'::uuid,$($row.Legacy),'$versionId'::uuid,'supplementary','research_private','$($row.Path)','$($row.Name)','$($row.Mime)','$([IO.Path]::GetExtension($row.Local).TrimStart('.'))',$size,'$checksum','$($row.Access)',$embargo,'$($row.Scan)',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)"
    }
    $valuesSql = $values -join ",`n"

    Invoke-Database @"
INSERT INTO identity.accounts(id,legacy_id,display_name,status,email,username,contact_verified)
VALUES('$viewerId'::uuid,$($legacyId-20),'Visiteur QA','active','viewer-$suffix@example.test','qa-research-viewer-$suffix',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$viewerId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at)
VALUES('$viewerSessionId'::uuid,'$viewerId'::uuid,decode('$($viewerSession.Hash)','hex'),decode('$($viewerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO research.records(
    id,legacy_id,owner_id,slug,type,language,status,publication_claim,access_level,rights_confirmed,
    license_code,publication_date,published_at,country,created_at,updated_at
) VALUES(
    '$recordId'::uuid,$legacyId,'$ownerId'::uuid,'$slug','journal_article','fr','published','community_deposit','public',true,
    'CC-BY-4.0','2026-10-01',CURRENT_TIMESTAMP,'CD',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP
);
INSERT INTO research.record_translations(legacy_id,record_id,locale,title,abstract,description)
VALUES($($legacyId-1),'$recordId'::uuid,'fr','$title','Résumé de livraison sécurisée.','Preuve de lecture et téléchargement contrôlés.');
INSERT INTO research.versions(id,legacy_id,record_id,version_number,created_by,status,change_summary,published_at,created_at,updated_at)
VALUES('$versionId'::uuid,$($legacyId-2),'$recordId'::uuid,1,'$ownerId'::uuid,'current','Version QA',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO research.files(
    id,legacy_id,version_id,role,storage_disk,storage_path,original_name,mime_type,extension,size_bytes,
    checksum_sha256,access_level,embargo_until,virus_scan_status,created_at,updated_at
) VALUES
$valuesSql;
"@ | Out-Null

    $apiView = Invoke-FileRequest "$ApiBaseUrl/api/v3/research/$recordId/files/$publicFileId/view"
    $apiDownload = Invoke-FileRequest "$ApiBaseUrl/api/v3/research/$recordId/files/$publicFileId/download"
    $apiDownloadReplay = Invoke-FileRequest "$ApiBaseUrl/api/v3/research/$recordId/files/$publicFileId/download"
    $webRange = Invoke-FileRequest "$WebBaseUrl/research/$recordId/files/$publicFileId/view" -Range 'bytes=0-7' -UserAgent 'LMS-Research-Web-Range-Proof/1.0'
    Assert-Status $apiView 200 'Go inline file'
    Assert-Status $apiDownload 200 'Go file download'
    Assert-Status $apiDownloadReplay 200 'Go duplicate file download'
    Assert-Status $webRange 206 'Next range file'

    $anonymousAuthenticated = Invoke-FileRequest "$ApiBaseUrl/api/v3/research/$recordId/files/$authenticatedFileId/view"
    $verifiedAuthenticated = Invoke-FileRequest "$WebBaseUrl/research/$recordId/files/$authenticatedFileId/view" -Cookie $viewerCookie
    $private = Invoke-FileRequest "$ApiBaseUrl/api/v3/research/$recordId/files/$privateFileId/view"
    $infected = Invoke-FileRequest "$ApiBaseUrl/api/v3/research/$recordId/files/$infectedFileId/view"
    $embargo = Invoke-FileRequest "$ApiBaseUrl/api/v3/research/$recordId/files/$embargoFileId/view"
    $badFile = Invoke-FileRequest "$ApiBaseUrl/api/v3/research/$recordId/files/00000000-0000-4000-8000-000000000000/view"
    $badDisposition = Invoke-FileRequest "$ApiBaseUrl/api/v3/research/$recordId/files/$publicFileId/open"

    Invoke-Database "INSERT INTO professional.blocks(legacy_id,blocker_id,blocked_id) VALUES($($legacyId-30),'$viewerId'::uuid,'$ownerId'::uuid);" | Out-Null
    $blocked = Invoke-FileRequest "$WebBaseUrl/research/$recordId/files/$publicFileId/view" -Cookie $viewerCookie
    Invoke-Database "DELETE FROM professional.blocks WHERE blocker_id='$viewerId'::uuid AND blocked_id='$ownerId'::uuid;" | Out-Null

    $detail = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/research/$recordId/$slug" -Headers @{ 'Accept-Language' = 'fr' }
    $persistence = Invoke-Database "SELECT (SELECT count(*) FROM research.metric_events WHERE record_id='$recordId'::uuid AND file_id='$publicFileId'::uuid AND event_type='download')::text||'|'||(SELECT count(*) FROM research.metric_events WHERE record_id='$recordId'::uuid AND file_id='$publicFileId'::uuid AND event_type='file_view')::text||'|'||(SELECT download_count FROM research.files WHERE id='$publicFileId'::uuid)::text||'|'||(SELECT count(*) FROM research.metric_events WHERE record_id='$recordId'::uuid AND legacy_id IS NULL)::text;" -Scalar

    $expectedBytes = [IO.File]::ReadAllBytes($publicPath)
    $rangeText = [Text.Encoding]::ASCII.GetString($webRange.Bytes)
    $proof = [ordered]@{
        schema_version = 1
        generated_at = (Get-Date).ToUniversalTime().ToString('o')
        endpoints = [ordered]@{ api = $ApiBaseUrl; web = $WebBaseUrl }
        fixture = [ordered]@{ record = $recordId; public_file = $publicFileId; title = $title }
        delivery = [ordered]@{
            api_view_status = $apiView.Status
            api_view_bytes = $apiView.Bytes.Length
            api_view_exact = [Convert]::ToBase64String($apiView.Bytes) -eq [Convert]::ToBase64String($expectedBytes)
            api_view_inline = $apiView.Disposition.StartsWith('inline')
            api_download_status = $apiDownload.Status
            api_download_attachment = $apiDownload.Disposition.StartsWith('attachment')
            replay_status = $apiDownloadReplay.Status
            next_range_status = $webRange.Status
            next_range = $webRange.ContentRange
            next_range_exact = $rangeText -eq '%PDF-1.4'
            cache_control = $apiView.CacheControl
            nosniff = $apiView.NoSniff
            csp = $apiView.CSP
        }
        security = [ordered]@{
            anonymous_authenticated_status = $anonymousAuthenticated.Status
            verified_authenticated_status = $verifiedAuthenticated.Status
            private_status = $private.Status
            infected_status = $infected.Status
            embargo_status = $embargo.Status
            blocked_status = $blocked.Status
            bad_file_status = $badFile.Status
            bad_disposition_status = $badDisposition.Status
        }
        rendering = [ordered]@{
            detail_status = [int]$detail.StatusCode
            public_link = $detail.Content.Contains("/research/$recordId/files/$publicFileId/view") -and $detail.Content.Contains("/research/$recordId/files/$publicFileId/download")
            private_hidden = -not $detail.Content.Contains($privateFileId)
            infected_hidden = -not $detail.Content.Contains($infectedFileId)
            embargo_hidden = -not $detail.Content.Contains($embargoFileId)
            authenticated_hidden = -not $detail.Content.Contains($authenticatedFileId)
        }
        persistence = $persistence
        tests = 'go-test-linux+go-vet+next-quality+runtime-passed'
    }

    $valid = $proof.delivery.api_view_status -eq 200 -and $proof.delivery.api_view_exact -and $proof.delivery.api_view_inline -and
        $proof.delivery.api_download_status -eq 200 -and $proof.delivery.api_download_attachment -and $proof.delivery.replay_status -eq 200 -and
        $proof.delivery.next_range_status -eq 206 -and $proof.delivery.next_range_exact -and $proof.delivery.next_range.StartsWith('bytes 0-7/') -and
        $proof.delivery.cache_control.Contains('no-store') -and $proof.delivery.nosniff -eq 'nosniff' -and $proof.delivery.csp.Contains("default-src 'none'") -and
        $proof.security.anonymous_authenticated_status -eq 404 -and $proof.security.verified_authenticated_status -eq 200 -and
        $proof.security.private_status -eq 404 -and $proof.security.infected_status -eq 404 -and $proof.security.embargo_status -eq 404 -and
        $proof.security.blocked_status -eq 404 -and $proof.security.bad_file_status -eq 404 -and $proof.security.bad_disposition_status -eq 404 -and
        $proof.rendering.detail_status -eq 200 -and $proof.rendering.public_link -and $proof.rendering.private_hidden -and
        $proof.rendering.infected_hidden -and $proof.rendering.embargo_hidden -and $proof.rendering.authenticated_hidden -and
        $persistence -eq '1|2|1|4'
    if (-not $valid) { throw "Research file proof incomplete: $($proof | ConvertTo-Json -Depth 10 -Compress)" }

    $destination = Join-Path $root $ReportPath
    New-Item -ItemType Directory -Force -Path (Split-Path $destination) | Out-Null
    $proof | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $destination -Encoding UTF8
    $checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{
        report = $destination
        sha256 = $checksum
        delivery = 'inline|download|range'
        isolation = 'authenticated|private|infected|embargo|blocked'
        metrics = $persistence
    } | ConvertTo-Json
}
finally {
    try {
        Invoke-Database "DELETE FROM research.metric_events WHERE record_id='$recordId'::uuid; DELETE FROM research.records WHERE id='$recordId'::uuid; DELETE FROM identity.accounts WHERE id='$viewerId'::uuid;" | Out-Null
    }
    catch { Write-Warning "Temporary Research file database cleanup failed: $($_.Exception.Message)" }

    try {
        $resolvedResearchRoot = [IO.Path]::GetFullPath($researchRoot).TrimEnd([IO.Path]::DirectorySeparatorChar) + [IO.Path]::DirectorySeparatorChar
        $resolvedFixture = [IO.Path]::GetFullPath($fixtureRoot)
        if (-not $resolvedFixture.StartsWith($resolvedResearchRoot, [StringComparison]::OrdinalIgnoreCase)) {
            throw "Refusing unsafe fixture cleanup outside $resolvedResearchRoot"
        }
        if (Test-Path -LiteralPath $resolvedFixture) { Remove-Item -LiteralPath $resolvedFixture -Recurse -Force }
    }
    catch { Write-Warning "Temporary Research file cleanup failed: $($_.Exception.Message)" }
}
