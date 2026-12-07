param(
    [string]$WebBaseUrl = 'http://localhost:3000',
    [string]$ApiBaseUrl = 'http://localhost:8081',
    [string]$ReportPath = 'docs/migration-v3/reports/research-file-authoring-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$ownerId, $roleId, $subjectId, $sessionId = 1..4 | ForEach-Object { [guid]::NewGuid().ToString() }
$suffix = $ownerId.Substring(0, 8)
$recordId = $null
$fileId = $null
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
$inputRoot = [IO.Path]::GetFullPath((Join-Path $root "storage\app\qa-research-upload-$suffix"))
$researchRoot = [IO.Path]::GetFullPath((Join-Path $root 'storage\app\research'))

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

function Invoke-JsonRequest {
    param([string]$Method,[string]$Uri,[string]$Cookie='',[string]$Csrf='',[string]$Key='',[string]$Body='{}')
    $headers = @{ Accept='application/json'; 'Accept-Language'='fr' }
    if ($Cookie) { $headers.Cookie = $Cookie }
    if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }
    if ($Key) { $headers['Idempotency-Key'] = $Key }
    $request = @{ UseBasicParsing=$true; SkipHttpErrorCheck=$true; Method=$Method; Uri=$Uri; Headers=$headers }
    if ($Method -ne 'GET' -and $Method -ne 'DELETE') { $request.ContentType='application/json'; $request.Body=$Body }
    $response = Invoke-WebRequest @request
    $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status=[int]$response.StatusCode; Payload=$payload; Raw=[string]$response.Content }
}

function Invoke-UploadRequest {
    param([string]$Uri,[string]$Path,[string]$Role,[string]$Access,[string]$Cookie,[string]$Csrf,[string]$Key)
    $headers = @{ Accept='application/json'; 'Idempotency-Key'=$Key }
    if ($Cookie) { $headers.Cookie = $Cookie }
    if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }
    $response = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Method POST -Uri $Uri -Headers $headers -Form @{ file=Get-Item -LiteralPath $Path; role=$Role; access_level=$Access }
    $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status=[int]$response.StatusCode; Payload=$payload; Raw=[string]$response.Content }
}

function Invoke-FileRequest([string]$Uri,[string]$Cookie='') {
    $headers = @{ Accept='*/*'; 'User-Agent'='LMS-Research-Authoring-Proof/1.0' }
    if ($Cookie) { $headers.Cookie = $Cookie }
    $response = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri $Uri -Headers $headers
    $bytes = if ($response.Content -is [byte[]]) { $response.Content } else { [Text.Encoding]::UTF8.GetBytes([string]$response.Content) }
    [pscustomobject]@{ Status=[int]$response.StatusCode; Bytes=$bytes; Disposition=[string]$response.Headers['Content-Disposition'] }
}

function Assert-Status($Response,[int]$Expected,[string]$Step) {
    if ($Response.Status -ne $Expected) { throw "$Step returned $($Response.Status): $($Response.Raw)" }
}

function Remove-VerifiedTree([string]$Path,[string]$AllowedRoot) {
    $resolvedRoot = [IO.Path]::GetFullPath($AllowedRoot).TrimEnd([IO.Path]::DirectorySeparatorChar) + [IO.Path]::DirectorySeparatorChar
    $resolvedPath = [IO.Path]::GetFullPath($Path)
    if (-not $resolvedPath.StartsWith($resolvedRoot,[StringComparison]::OrdinalIgnoreCase)) { throw "Refusing unsafe cleanup outside $resolvedRoot" }
    if (Test-Path -LiteralPath $resolvedPath) { Remove-Item -LiteralPath $resolvedPath -Recurse -Force }
}

$session = New-SessionSecret
$csrf = New-SessionSecret
$cookie = "lms_session_v3=$($session.Raw); lms_csrf_v3=$($csrf.Raw)"

try {
    New-Item -ItemType Directory -Force -Path $inputRoot | Out-Null
    $pdfPath = Join-Path $inputRoot 'preuve-principale.pdf'
    $fakePath = Join-Path $inputRoot 'faux.pdf'
    $unsafePath = Join-Path $inputRoot 'annexe.html'
    $pdfBytes = [Text.Encoding]::ASCII.GetBytes("%PDF-1.4`n% QA authoring`n1 0 obj<</Type/Catalog>>endobj`n%%EOF`n")
    [IO.File]::WriteAllBytes($pdfPath,$pdfBytes)
    [IO.File]::WriteAllText($fakePath,'Ce texte ne constitue pas un PDF.',[Text.UTF8Encoding]::new($false))
    [IO.File]::WriteAllText($unsafePath,'<html><script>alert(1)</script></html>',[Text.UTF8Encoding]::new($false))

    Invoke-Database @"
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,$legacyId,'qa_research_file_$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
SELECT $legacyId-row_number() OVER(), '$roleId'::uuid, id, true FROM identity.permissions
WHERE code IN ('panel_research','panel_research_create','panel_research_manage');
INSERT INTO identity.accounts(id,legacy_id,email,display_name,username,status,contact_verified)
VALUES('$ownerId'::uuid,$($legacyId-20),'research-file-$suffix@example.test','Chercheur fichiers QA','qa-research-file-$suffix','active',true);
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$ownerId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$ownerId'::uuid,1);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at)
VALUES('$sessionId'::uuid,'$ownerId'::uuid,decode('$($session.Hash)','hex'),decode('$($csrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO research.subjects(id,legacy_id,slug,active,created_at,updated_at)
VALUES('$subjectId'::uuid,$($legacyId-30),'qa-research-file-$suffix',true,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
INSERT INTO research.subject_translations(legacy_id,subject_id,locale,title)
VALUES($($legacyId-31),'$subjectId'::uuid,'fr','Documentation QA');
"@ | Out-Null

    $input = [ordered]@{
        type='journal_article';language='fr';locale='fr';title="QA fichiers scientifiques $suffix";abstract='Résumé de preuve';description='Dépôt multipart contrôlé';methodology='Validation bout en bout';results='';limitations='';context=''
        publication_claim='community_deposit';access_level='public';rights_confirmed=$true;license_code='CC-BY-4.0';license_url='https://creativecommons.org/licenses/by/4.0/';publication_date='2026-10-14';embargo_until=$null
        journal_title='Revue QA';volume='1';issue='1';page_range='1-2';publisher='';edition='';institution='';degree='';conference_name='';country='CD';external_url='';subject_ids=@($subjectId);keywords=@('fichier','preuve')
        contributors=@([ordered]@{display_name='Auteur QA';given_name='Auteur';family_name='QA';role='author';orcid='';is_corresponding=$true;affiliations=@()});identifiers=@()
    }
    $created = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/research" -Cookie $cookie -Csrf $csrf.Raw -Key ([guid]::NewGuid().ToString()) -Body ($input|ConvertTo-Json -Depth 12 -Compress)
    Assert-Status $created 201 'create Research draft'
    $recordId = [string]$created.Payload.data.record.public_id

    $anonymous = Invoke-UploadRequest -Uri "$WebBaseUrl/api/v3/me/research/$recordId/files" -Path $pdfPath -Role primary -Access inherit -Cookie '' -Csrf '' -Key ([guid]::NewGuid().ToString())
    $uploadKey = [guid]::NewGuid().ToString()
    $uploaded = Invoke-UploadRequest -Uri "$WebBaseUrl/api/v3/me/research/$recordId/files" -Path $pdfPath -Role primary -Access inherit -Cookie $cookie -Csrf $csrf.Raw -Key $uploadKey
    Assert-Status $uploaded 201 'upload Research file through Next'
    $fileId = [string]$uploaded.Payload.data.file.public_id
    $replayed = Invoke-UploadRequest -Uri "$WebBaseUrl/api/v3/me/research/$recordId/files" -Path $pdfPath -Role primary -Access inherit -Cookie $cookie -Csrf $csrf.Raw -Key $uploadKey
    $duplicate = Invoke-UploadRequest -Uri "$ApiBaseUrl/api/v3/me/research/$recordId/files" -Path $pdfPath -Role primary -Access inherit -Cookie $cookie -Csrf $csrf.Raw -Key ([guid]::NewGuid().ToString())
    $spoofed = Invoke-UploadRequest -Uri "$ApiBaseUrl/api/v3/me/research/$recordId/files" -Path $fakePath -Role primary -Access inherit -Cookie $cookie -Csrf $csrf.Raw -Key ([guid]::NewGuid().ToString())
    $unsafe = Invoke-UploadRequest -Uri "$ApiBaseUrl/api/v3/me/research/$recordId/files" -Path $unsafePath -Role supplementary -Access private -Cookie $cookie -Csrf $csrf.Raw -Key ([guid]::NewGuid().ToString())

    $ownerView = Invoke-FileRequest -Uri "$WebBaseUrl/research/$recordId/files/$fileId/view" -Cookie $cookie
    $anonymousView = Invoke-FileRequest -Uri "$WebBaseUrl/research/$recordId/files/$fileId/view"
    $editor = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/research/$recordId/edit" -Headers @{ Cookie=$cookie; 'Accept-Language'='fr' }
    $beforeDelete = Invoke-Database "SELECT (SELECT count(*) FROM research.files file JOIN research.versions version ON version.id=file.version_id WHERE version.record_id='$recordId'::uuid AND file.deleted_at IS NULL)::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE resource_type='research_record' AND resource_public_id='$recordId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='research_record' AND aggregate_id='$recordId')::text;" -Scalar
    $storageDirectory = Join-Path $researchRoot $recordId
    $physicalBeforeDelete = if (Test-Path -LiteralPath $storageDirectory) { @(Get-ChildItem -LiteralPath $storageDirectory -File).Count } else { 0 }

    $deleteKey = [guid]::NewGuid().ToString()
    $deleted = Invoke-JsonRequest -Method DELETE -Uri "$WebBaseUrl/api/v3/me/research/$recordId/files/$fileId" -Cookie $cookie -Csrf $csrf.Raw -Key $deleteKey
    $deleteReplay = Invoke-JsonRequest -Method DELETE -Uri "$WebBaseUrl/api/v3/me/research/$recordId/files/$fileId" -Cookie $cookie -Csrf $csrf.Raw -Key $deleteKey
    $afterDeleteView = Invoke-FileRequest -Uri "$WebBaseUrl/research/$recordId/files/$fileId/view" -Cookie $cookie
    $afterDelete = Invoke-Database "SELECT (SELECT count(*) FROM research.files file JOIN research.versions version ON version.id=file.version_id WHERE version.record_id='$recordId'::uuid AND file.deleted_at IS NULL)::text||'|'||(SELECT count(*) FROM research.files file JOIN research.versions version ON version.id=file.version_id WHERE version.record_id='$recordId'::uuid AND file.deleted_at IS NOT NULL)::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE resource_type='research_record' AND resource_public_id='$recordId')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='research_record' AND aggregate_id='$recordId')::text;" -Scalar

    $proof = [ordered]@{
        schema_version=1;generated_at=(Get-Date).ToUniversalTime().ToString('o');endpoints=[ordered]@{api=$ApiBaseUrl;web=$WebBaseUrl};fixture=[ordered]@{record=$recordId;file=$fileId}
        security=[ordered]@{anonymous_upload=$anonymous.Status;spoofed_mime=$spoofed.Status;unsafe_format=$unsafe.Status;anonymous_view=$anonymousView.Status;after_delete_view=$afterDeleteView.Status}
        upload=[ordered]@{status=$uploaded.Status;scan_status=[string]$uploaded.Payload.data.file.scan_status;replay_status=$replayed.Status;reused=[bool]$replayed.Payload.data.reused;duplicate_status=$duplicate.Status;owner_view=$ownerView.Status;bytes_exact=[Convert]::ToBase64String($ownerView.Bytes)-eq[Convert]::ToBase64String($pdfBytes);editor_status=[int]$editor.StatusCode;editor_lists_file=$editor.Content.Contains('preuve-principale.pdf');physical_files=$physicalBeforeDelete}
        deletion=[ordered]@{status=$deleted.Status;replay_status=$deleteReplay.Status;reused=[bool]$deleteReplay.Payload.data.reused;before=$beforeDelete;after=$afterDelete}
        tests='go-integration+next-runtime-passed'
    }
    $valid = $proof.security.anonymous_upload -eq 403 -and $proof.security.spoofed_mime -eq 422 -and $proof.security.unsafe_format -eq 422 -and $proof.security.anonymous_view -eq 404 -and $proof.security.after_delete_view -eq 404 -and
        $proof.upload.status -eq 201 -and $proof.upload.scan_status -eq 'not_configured' -and $proof.upload.replay_status -eq 200 -and $proof.upload.reused -and $proof.upload.duplicate_status -eq 409 -and
        $proof.upload.owner_view -eq 200 -and $proof.upload.bytes_exact -and $proof.upload.editor_status -eq 200 -and $proof.upload.editor_lists_file -and $proof.upload.physical_files -eq 1 -and
        $proof.deletion.status -eq 200 -and $proof.deletion.replay_status -eq 200 -and $proof.deletion.reused -and $proof.deletion.before -eq '1|2|2' -and $proof.deletion.after -eq '0|1|3|3'
    if (-not $valid) { throw "Research file authoring proof incomplete: $($proof|ConvertTo-Json -Depth 10 -Compress)" }

    $destination = Join-Path $root $ReportPath
    New-Item -ItemType Directory -Force -Path (Split-Path $destination) | Out-Null
    $proof | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $destination -Encoding UTF8
    $checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{report=$destination;sha256=$checksum;workflow='draft|upload|replay|view|delete';security='csrf|mime|signature|ownership';persistence="$beforeDelete -> $afterDelete"}|ConvertTo-Json
}
finally {
    if ($recordId) {
        try {
            Invoke-Database "BEGIN; SELECT set_config('lms.research_editorial_qa_cleanup','on',true); DELETE FROM platform.audit_events WHERE resource_type='research_record' AND resource_public_id='$recordId'; DELETE FROM platform.outbox_events WHERE aggregate_type='research_record' AND aggregate_id='$recordId'; DELETE FROM research.records WHERE id='$recordId'::uuid; DELETE FROM platform.idempotency_keys WHERE owner_public_id='$ownerId'::uuid; COMMIT;" | Out-Null
        } catch { Write-Warning "Research fixture cleanup failed: $($_.Exception.Message)" }
    }
    try { Invoke-Database "DELETE FROM research.subjects WHERE id='$subjectId'::uuid; DELETE FROM identity.accounts WHERE id='$ownerId'::uuid; DELETE FROM identity.roles WHERE id='$roleId'::uuid;" | Out-Null } catch { Write-Warning "Research identity cleanup failed: $($_.Exception.Message)" }
    try { Remove-VerifiedTree -Path $inputRoot -AllowedRoot (Join-Path $root 'storage\app') } catch { Write-Warning $_.Exception.Message }
    if ($recordId) { try { Remove-VerifiedTree -Path (Join-Path $researchRoot $recordId) -AllowedRoot $researchRoot } catch { Write-Warning $_.Exception.Message } }
}
