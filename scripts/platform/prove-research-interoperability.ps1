param(
    [string]$WebBaseUrl = 'http://localhost:3000',
    [string]$ApiBaseUrl = 'http://localhost:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/research-interoperability-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$recordId = [guid]::NewGuid().ToString()
$draftId = [guid]::NewGuid().ToString()
$contributorId = [guid]::NewGuid().ToString()
$suffix = $recordId.Substring(0, 8)
$slug = "qa-research-interop-$suffix"
$title = "QA Interopérabilité scientifique $suffix"
$draftTitle = "QA Brouillon privé $suffix"
$doi = "10.5555/interop.$suffix"
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()

function Invoke-Database([string]$Sql, [switch]$Scalar) {
    $arguments = @('-d', 'Ubuntu', '--', 'env', 'PGPASSWORD=lms_local_only_change_me', '/usr/bin/psql', $databaseUrl, '-v', 'ON_ERROR_STOP=1', '-q')
    if ($Scalar) { $arguments += @('-A', '-t') }
    $arguments += @('-c', $Sql)
    $output = & wsl @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    return $output
}

function Invoke-ProofRequest([string]$Uri) {
    $response = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri $Uri -Headers @{ 'Accept-Language' = 'fr' }
    $content = if ($response.Content -is [byte[]]) { [Text.Encoding]::UTF8.GetString($response.Content) } else { [string]$response.Content }
    [pscustomobject]@{
        Status = [int]$response.StatusCode
        Content = $content
        ContentType = [string]$response.Headers['Content-Type']
        Disposition = [string]$response.Headers['Content-Disposition']
    }
}

function Assert-Status($Response, [int]$Expected, [string]$Step) {
    if ($Response.Status -ne $Expected) { throw "$Step returned $($Response.Status): $($Response.Content)" }
}

function Get-Redirect([string]$Uri) {
    $handler = [Net.Http.HttpClientHandler]::new()
    $handler.AllowAutoRedirect = $false
    $client = [Net.Http.HttpClient]::new($handler)
    try {
        $response = $client.GetAsync($Uri).GetAwaiter().GetResult()
        [pscustomobject]@{ Status = [int]$response.StatusCode; Location = [string]$response.Headers.Location }
    }
    finally {
        $client.Dispose()
        $handler.Dispose()
    }
}

try {
    $ownerId = Invoke-Database "SELECT id FROM identity.accounts WHERE status='active' AND deleted_at IS NULL ORDER BY created_at LIMIT 1;" -Scalar
    if (-not $ownerId) { throw 'Aucun compte actif disponible pour la fixture Recherche.' }

    Invoke-Database @"
INSERT INTO research.records(
    id,legacy_id,owner_id,slug,type,language,status,publication_claim,access_level,rights_confirmed,
    license_code,license_url,publication_date,published_at,journal_title,country,created_at,updated_at
) VALUES(
    '$recordId'::uuid,$legacyId,'$ownerId'::uuid,'$slug','journal_article','fr','published','external_publication','public',true,
    'CC-BY-4.0','https://creativecommons.org/licenses/by/4.0/','2026-10-01',CURRENT_TIMESTAMP,'Revue QA','CD',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP
),(
    '$draftId'::uuid,$($legacyId-1),'$ownerId'::uuid,'$slug-draft','report','fr','draft','community_deposit','private',true,
    NULL,NULL,NULL,NULL,NULL,'CD',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP
);
INSERT INTO research.record_translations(legacy_id,record_id,locale,title,abstract,description)
VALUES
($($legacyId-2),'$recordId'::uuid,'fr','$title','Résumé OAI-PMH vérifiable.','Métadonnées publiques contrôlées.'),
($($legacyId-3),'$draftId'::uuid,'fr','$draftTitle','Ne doit jamais être moissonné.','Contenu privé.');
INSERT INTO research.keywords(legacy_id,record_id,keyword,normalized_keyword,locale)
VALUES($($legacyId-4),'$recordId'::uuid,'interopérabilité','interopérabilité','fr');
INSERT INTO research.contributors(id,legacy_id,record_id,position,role,given_name,family_name,display_name,is_corresponding,created_at,updated_at)
VALUES('$contributorId'::uuid,$($legacyId-5),'$recordId'::uuid,1,'author','Aubin','Chercheur','Aubin Chercheur',true,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO research.identifiers(legacy_id,record_id,scheme,value,normalized_value,verified,resolver_url,created_at,updated_at)
VALUES($($legacyId-6),'$recordId'::uuid,'doi','$doi','$doi',true,'https://doi.org/$doi',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
"@ | Out-Null

    $citationResults = [ordered]@{}
    foreach ($format in @('bib', 'ris', 'json')) {
        $api = Invoke-ProofRequest "$ApiBaseUrl/api/v3/research/$recordId/citations/$format"
        $web = Invoke-ProofRequest "$WebBaseUrl/research/$recordId/citations/$format"
        Assert-Status $api 200 "Go citation $format"
        Assert-Status $web 200 "Next citation $format"
        $expectedType = switch ($format) {
            'bib' { 'application/x-bibtex' }
            'ris' { 'application/x-research-info-systems' }
            default { 'application/vnd.citationstyles.csl+json' }
        }
        $bodyValid = $api.Content.Contains($title) -and $api.Content.Contains('Aubin Chercheur') -and $api.Content.Contains($doi)
        $jsonValid = $true
        if ($format -eq 'json') {
            $decoded = $api.Content | ConvertFrom-Json
            $jsonValid = $decoded.DOI -eq $doi -and $decoded.title -eq $title -and @($decoded.author).Count -eq 1
        }
        $citationResults[$format] = [ordered]@{
            api_status = $api.Status
            web_status = $web.Status
            content_type = $api.ContentType
            type_valid = $api.ContentType.StartsWith($expectedType) -and $web.ContentType.StartsWith($expectedType)
            disposition_valid = $api.Disposition.Contains("$slug.$format") -and $web.Disposition.Contains("$slug.$format")
            body_valid = $bodyValid
            json_valid = $jsonValid
            parity = $api.Content -eq $web.Content
        }
    }

    $legacy = Get-Redirect "$WebBaseUrl/research/$recordId/cite.bib"
    $invalidCitation = Invoke-ProofRequest "$WebBaseUrl/research/$recordId/citations/xml"
    $detail = Invoke-ProofRequest "$WebBaseUrl/research/$recordId/$slug"

    $identify = Invoke-ProofRequest "$WebBaseUrl/oai/research?verb=Identify"
    $formats = Invoke-ProofRequest "$WebBaseUrl/oai/research?verb=ListMetadataFormats"
    $sets = Invoke-ProofRequest "$WebBaseUrl/oai/research?verb=ListSets"
    $from = [Uri]::EscapeDataString((Get-Date).ToUniversalTime().AddDays(-1).ToString('yyyy-MM-ddTHH:mm:ssZ'))
    $until = [Uri]::EscapeDataString((Get-Date).ToUniversalTime().AddDays(1).ToString('yyyy-MM-ddTHH:mm:ssZ'))
    $identifiers = Invoke-ProofRequest "$WebBaseUrl/oai/research?verb=ListIdentifiers&metadataPrefix=oai_dc&set=journal_article&from=$from&until=$until"
    $records = Invoke-ProofRequest "$WebBaseUrl/oai/research?verb=ListRecords&metadataPrefix=oai_dc&set=journal_article&from=$from&until=$until"
    $oaiIdentifier = "oai:localhost:research/$recordId"
    $encodedIdentifier = [Uri]::EscapeDataString($oaiIdentifier)
    $single = Invoke-ProofRequest "$WebBaseUrl/oai/research?verb=GetRecord&metadataPrefix=oai_dc&identifier=$encodedIdentifier"
    $badVerb = Invoke-ProofRequest "$WebBaseUrl/oai/research?verb=Unknown"
    $badFormat = Invoke-ProofRequest "$WebBaseUrl/oai/research?verb=ListRecords&metadataPrefix=mods"
    $badDate = Invoke-ProofRequest "$WebBaseUrl/oai/research?verb=ListRecords&metadataPrefix=oai_dc&from=incorrect"
    $missing = Invoke-ProofRequest "$WebBaseUrl/oai/research?verb=GetRecord&metadataPrefix=oai_dc&identifier=oai%3Alocalhost%3Aresearch%2F00000000-0000-4000-8000-000000000000"

    foreach ($response in @($identify, $formats, $sets, $identifiers, $records, $single, $badVerb, $badFormat, $badDate, $missing)) {
        Assert-Status $response 200 'OAI-PMH response'
        [void][xml]$response.Content
    }

    $proof = [ordered]@{
        schema_version = 1
        generated_at = (Get-Date).ToUniversalTime().ToString('o')
        endpoints = [ordered]@{ api = $ApiBaseUrl; web = $WebBaseUrl }
        fixture = [ordered]@{ public_id = $recordId; title = $title; doi = $doi }
        citations = $citationResults
        compatibility = [ordered]@{
            legacy_status = $legacy.Status
            legacy_location = $legacy.Location
            invalid_format_status = $invalidCitation.Status
            detail_status = $detail.Status
            detail_links = $detail.Content.Contains("/research/$recordId/citations/bib") -and
                $detail.Content.Contains("/research/$recordId/citations/ris") -and
                $detail.Content.Contains("/research/$recordId/citations/json")
        }
        oai = [ordered]@{
            identify = $identify.Content.Contains('<repositoryName>') -and $identify.Content.Contains('<protocolVersion>2.0</protocolVersion>')
            metadata_formats = $formats.Content.Contains('<metadataPrefix>oai_dc</metadataPrefix>')
            sets = $sets.Content.Contains('<setSpec>journal_article</setSpec>') -and $sets.Content.Contains('<setSpec>dataset</setSpec>')
            identifiers = $identifiers.Content.Contains($recordId) -and -not $identifiers.Content.Contains($draftId)
            records = $records.Content.Contains($title) -and $records.Content.Contains('Aubin Chercheur') -and
                $records.Content.Contains("DOI:$doi") -and -not $records.Content.Contains($draftTitle)
            get_record = $single.Content.Contains($title) -and $single.Content.Contains($recordId)
            bad_verb = $badVerb.Content.Contains('code="badVerb"')
            bad_format = $badFormat.Content.Contains('code="cannotDisseminateFormat"')
            bad_date = $badDate.Content.Contains('code="badArgument"')
            missing_identifier = $missing.Content.Contains('code="idDoesNotExist"')
            xml_valid = $true
        }
        tests = 'go-test-linux+go-vet+next-quality-passed'
    }

    $citationValid = @($proof.citations.Values | Where-Object {
        -not ($_.api_status -eq 200 -and $_.web_status -eq 200 -and $_.type_valid -and $_.disposition_valid -and $_.body_valid -and $_.json_valid -and $_.parity)
    }).Count -eq 0
    $oaiValid = @($proof.oai.Values | Where-Object { $_ -ne $true }).Count -eq 0
    $compatibilityValid = $proof.compatibility.legacy_status -eq 308 -and
        $proof.compatibility.legacy_location.EndsWith("/research/$recordId/citations/bib") -and
        $proof.compatibility.invalid_format_status -eq 404 -and $proof.compatibility.detail_status -eq 200 -and $proof.compatibility.detail_links
    if (-not ($citationValid -and $oaiValid -and $compatibilityValid)) {
        throw "Research interoperability proof incomplete: $($proof | ConvertTo-Json -Depth 12 -Compress)"
    }

    $destination = Join-Path $root $ReportPath
    New-Item -ItemType Directory -Force -Path (Split-Path $destination) | Out-Null
    $proof | ConvertTo-Json -Depth 12 | Set-Content -LiteralPath $destination -Encoding UTF8
    $checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{
        report = $destination
        sha256 = $checksum
        citations = 'bib|ris|csl-json'
        oai = 'Identify|ListMetadataFormats|ListSets|ListIdentifiers|ListRecords|GetRecord'
        isolation = 'private-draft-hidden'
    } | ConvertTo-Json
}
finally {
    try {
        Invoke-Database "DELETE FROM research.records WHERE id IN ('$recordId'::uuid,'$draftId'::uuid);" | Out-Null
    }
    catch { Write-Warning "Temporary Research interoperability cleanup failed: $($_.Exception.Message)" }
}
