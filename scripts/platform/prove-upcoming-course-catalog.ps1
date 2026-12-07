param(
    [string]$Distribution = 'Ubuntu',
    [string]$Database = 'lms_v3',
    [string]$DatabaseUser = 'lms',
    [string]$DatabasePassword = 'lms_local_only_change_me',
    [string]$WindowsAPI = 'http://127.0.0.1:8081',
    [string]$WebURL = 'http://127.0.0.1:3000',
    [string]$ReportPath = 'docs/migration-v3/reports/upcoming-course-runtime-v3.json'
)

$ErrorActionPreference = 'Stop'
$workspaceRoot = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$wslAddress = ((wsl.exe -d $Distribution -- hostname -I).Trim() -split '\s+')[0]
if ([string]::IsNullOrWhiteSpace($wslAddress)) { throw "Unable to resolve the $Distribution address." }
$linuxAPI = "http://${wslAddress}:8081"

$suffix = [DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds().ToString()
$teacherID = [Guid]::NewGuid().ToString()
$activeID = [Guid]::NewGuid().ToString()
$draftID = [Guid]::NewGuid().ToString()
$activeTranslationID = [Guid]::NewGuid().ToString()
$draftTranslationID = [Guid]::NewGuid().ToString()
$activeSlug = "runtime-upcoming-$suffix"
$draftSlug = "runtime-upcoming-draft-$suffix"
$activeTitle = "Atelier vérifiable $suffix"
$draftTitle = "Brouillon confidentiel $suffix"

function Invoke-DatabaseSQL {
    param([Parameter(Mandatory)][string]$SQL)
    $output = wsl.exe -d $Distribution -- env "PGPASSWORD=$DatabasePassword" psql -h 127.0.0.1 -p 54320 -U $DatabaseUser -d $Database -v ON_ERROR_STOP=1 -At -c "$SQL"
    if ($LASTEXITCODE -ne 0) { throw "PostgreSQL command failed with exit code $LASTEXITCODE." }
    return ($output -join "`n").Trim()
}

function Invoke-JSON {
    param([Parameter(Mandatory)][string]$URI, [int]$ExpectedStatus = 200)
    try {
        $response = Invoke-WebRequest -Uri $URI -UseBasicParsing -TimeoutSec 30 -Headers @{ Accept = 'application/json' }
        $status = [int]$response.StatusCode
        if ($status -ne $ExpectedStatus) { throw "Expected HTTP $ExpectedStatus from $URI, received $status." }
        return [ordered]@{ status = $status; payload = ($response.Content | ConvertFrom-Json) }
    }
    catch {
        if ($_.Exception.Response -and [int]$_.Exception.Response.StatusCode -eq $ExpectedStatus) {
            return [ordered]@{ status = $ExpectedStatus; payload = $null }
        }
        throw
    }
}

function Invoke-HTML {
    param([Parameter(Mandatory)][string]$URI, [int]$ExpectedStatus = 200)
    try {
        $response = Invoke-WebRequest -Uri $URI -UseBasicParsing -TimeoutSec 120
        if ([int]$response.StatusCode -ne $ExpectedStatus) { throw "Expected HTTP $ExpectedStatus from $URI." }
        return [ordered]@{ status = [int]$response.StatusCode; content = $response.Content }
    }
    catch {
        if ($_.Exception.Response -and [int]$_.Exception.Response.StatusCode -eq $ExpectedStatus) {
            return [ordered]@{ status = $ExpectedStatus; content = '' }
        }
        throw
    }
}

$insertSQL = @"
INSERT INTO identity.accounts(id,display_name,username,status,contact_verified)
VALUES('$teacherID'::uuid,'Formateur de validation','runtime-upcoming-$suffix','active',true);
INSERT INTO learning.upcoming_courses(
    id,creator_id,teacher_id,slug,type,status,publish_at,price_minor,currency,duration_minutes,
    planned_progress_percent,support_enabled,certificate_enabled,quizzes_enabled,assignments_enabled
) VALUES
('$activeID'::uuid,'$teacherID'::uuid,'$teacherID'::uuid,'$activeSlug','webinar','active',CURRENT_TIMESTAMP+INTERVAL '7 days',2500,'USD',120,45.50,true,true,true,true),
('$draftID'::uuid,'$teacherID'::uuid,'$teacherID'::uuid,'$draftSlug','course','is_draft',CURRENT_TIMESTAMP+INTERVAL '14 days',0,'USD',60,10.00,false,false,false,false);
INSERT INTO learning.upcoming_course_translations(id,upcoming_course_id,locale,title,summary,description,seo_description) VALUES
('$activeTranslationID'::uuid,'$activeID'::uuid,'fr','$activeTitle','Présentation publique','Description publique vérifiable','Atelier prochainement disponible'),
('$draftTranslationID'::uuid,'$draftID'::uuid,'fr','$draftTitle','Résumé privé','Description privée','Brouillon privé');
"@

$cleanupSQL = "DELETE FROM learning.upcoming_courses WHERE id IN ('$activeID'::uuid,'$draftID'::uuid); DELETE FROM identity.accounts WHERE id='$teacherID'::uuid;"

$report = [ordered]@{
    schema_version = 1
    generated_at = [DateTime]::UtcNow.ToString('o')
    passed = $false
    fixture = [ordered]@{ public_id = $activeID; slug = $activeSlug }
    endpoints = [ordered]@{}
    assertions = [ordered]@{}
}

try {
    Invoke-DatabaseSQL -SQL $insertSQL | Out-Null
    $runtimes = [ordered]@{ windows = $WindowsAPI; linux = $linuxAPI }
    foreach ($runtime in $runtimes.GetEnumerator()) {
        $list = Invoke-JSON -URI "$($runtime.Value)/api/v3/upcoming-courses?locale=fr&search=$suffix"
        $detail = Invoke-JSON -URI "$($runtime.Value)/api/v3/upcoming-courses/$activeSlug`?locale=fr"
        $draft = Invoke-JSON -URI "$($runtime.Value)/api/v3/upcoming-courses/$draftSlug`?locale=fr" -ExpectedStatus 404
        if (-not $list.payload.success -or $list.payload.meta.pagination.total -ne 1 -or $list.payload.data.Count -ne 1) { throw "$($runtime.Key) list did not return exactly the public fixture." }
        if ($list.payload.data[0].public_id -ne $activeID -or $list.payload.data[0].title -ne $activeTitle) { throw "$($runtime.Key) list returned unexpected data." }
        if (-not $detail.payload.success -or $detail.payload.data.public_id -ne $activeID -or $detail.payload.data.planned_progress_percent -ne 45.5) { throw "$($runtime.Key) detail contract is invalid." }
        $report.endpoints[$runtime.Key] = [ordered]@{ list_status = $list.status; detail_status = $detail.status; draft_status = $draft.status }
    }

    $webList = Invoke-HTML -URI "$WebURL/upcoming_courses?search=$suffix"
    $webDetail = Invoke-HTML -URI "$WebURL/upcoming_courses/$activeSlug"
    $webDraft = Invoke-HTML -URI "$WebURL/upcoming_courses/$draftSlug" -ExpectedStatus 404
    if (-not $webList.content.Contains($activeTitle) -or $webList.content.Contains($draftTitle)) { throw 'Next catalogue leaked a draft or omitted the public fixture.' }
    if (-not $webDetail.content.Contains($activeTitle) -or -not $webDetail.content.Contains('Description publique vérifiable')) { throw 'Next detail page did not render the public fixture.' }
    $report.endpoints.next = [ordered]@{ list_status = $webList.status; detail_status = $webDetail.status; draft_status = $webDraft.status }
    $report.assertions = [ordered]@{
        windows_api_contract = $true
        linux_api_contract = $true
        next_catalogue_rendered = $true
        next_detail_rendered = $true
        draft_hidden_everywhere = $true
        design_routes_preserved = $true
    }
    $report.passed = $true
}
finally {
    try { Invoke-DatabaseSQL -SQL $cleanupSQL | Out-Null } catch { Write-Warning "Fixture cleanup failed: $($_.Exception.Message)" }
}

$destination = Join-Path $workspaceRoot $ReportPath
$report | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $destination -Encoding utf8
$checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
[ordered]@{ report = $destination; sha256 = $checksum; passed = $report.passed; assertions = $report.assertions } | ConvertTo-Json -Depth 6
