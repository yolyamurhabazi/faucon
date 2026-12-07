param(
    [string]$ApiBaseUrl = 'http://localhost:8081',
    [string]$WebBaseUrl = 'http://localhost:3000'
)

$ErrorActionPreference = 'Stop'
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$qaAccountId = 'b2820000-0000-4000-8000-000000000001'
$privatePitchStartupId = 'b2820000-0000-4000-8000-000000000002'
$draftStartupId = 'b2820000-0000-4000-8000-000000000003'
$privateProjectId = 'b2820000-0000-4000-8000-000000000004'
$draftProjectId = 'b2820000-0000-4000-8000-000000000005'
$privatePitchSlug = 'qa-private-pitch-startup'
$draftStartupSlug = 'qa-draft-startup'
$privateProjectSlug = 'qa-private-project'
$draftProjectSlug = 'qa-draft-project'
$qaEmail = 'ecosystem-private-qa@example.invalid'
$qaMobile = '+999000000282'
$secretPitchDeck = 'private/qa/secret-pitch-deck.pdf'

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
    if ($LASTEXITCODE -ne 0) { throw 'Professional ecosystem import failed.' }
}

function Invoke-PublicRequest([string]$Uri) {
    Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri $Uri -Headers @{ Accept = 'application/json'; 'Accept-Language' = 'fr' }
}

function Read-Json([object]$Response) {
    if (-not $Response.Content) { return $null }
    return $Response.Content | ConvertFrom-Json
}

function Clean-Fixtures {
    Invoke-Database @"
DELETE FROM professional.projects WHERE id IN ('$privateProjectId'::uuid,'$draftProjectId'::uuid) OR slug IN ('$privateProjectSlug','$draftProjectSlug');
DELETE FROM professional.startups WHERE id IN ('$privatePitchStartupId'::uuid,'$draftStartupId'::uuid) OR slug IN ('$privatePitchSlug','$draftStartupSlug');
DELETE FROM identity.accounts WHERE id='$qaAccountId'::uuid OR email='$qaEmail';
"@ | Out-Null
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
  (SELECT count(*) FROM migration.active_source_rows WHERE run_id=(SELECT id FROM current_run) AND table_name='startups')::text || ':' || (SELECT count(*) FROM professional.startups WHERE legacy_id IS NOT NULL)::text || '|' ||
  (SELECT count(*) FROM migration.active_source_rows WHERE run_id=(SELECT id FROM current_run) AND table_name='startup_members')::text || ':' || (SELECT count(*) FROM professional.startup_members WHERE legacy_id IS NOT NULL)::text || '|' ||
  (SELECT count(*) FROM migration.active_source_rows WHERE run_id=(SELECT id FROM current_run) AND table_name='professional_projects')::text || ':' || (SELECT count(*) FROM professional.projects WHERE legacy_id IS NOT NULL)::text || '|' ||
  (SELECT count(*) FROM migration.active_source_rows WHERE run_id=(SELECT id FROM current_run) AND table_name='skillables' AND payload->>'skillable_type'='App\\Models\\ProfessionalProject')::text || ':' || (SELECT count(*) FROM professional.project_skills project_skill JOIN professional.projects project ON project.id=project_skill.project_id WHERE project.legacy_id IS NOT NULL)::text;
"@ -Scalar
    $reconciled = $true
    foreach ($pair in $reconciliation.Split('|')) {
        $values = $pair.Split(':')
        if ($values.Count -ne 2 -or [int]$values[0] -ne [int]$values[1]) { $reconciled = $false }
    }

    $sourcePrivacy = Invoke-Database @"
SELECT COALESCE(account.email::text,'') || '|' || COALESCE(account.mobile,'')
FROM professional.projects project
JOIN identity.accounts account ON account.id=project.owner_id
WHERE project.legacy_id IS NOT NULL
ORDER BY project.legacy_id LIMIT 1;
"@ -Scalar
    $privacyValues = $sourcePrivacy.Split('|')

    Clean-Fixtures
    Invoke-Database @"
INSERT INTO identity.accounts (id,display_name,username,email,mobile,status,contact_verified)
VALUES ('$qaAccountId'::uuid,'Ecosystem Private QA','ecosystem_private_qa','$qaEmail','$qaMobile','active',true);
INSERT INTO professional.startups (id,owner_id,slug,name,pitch,sector,stage,country,pitch_deck_path,pitch_visibility,status)
VALUES
  ('$privatePitchStartupId'::uuid,'$qaAccountId'::uuid,'$privatePitchSlug','Private Pitch Startup QA','Public summary without the private deck.','QA','idea','ZA','$secretPitchDeck','private','published'),
  ('$draftStartupId'::uuid,'$qaAccountId'::uuid,'$draftStartupSlug','Draft Startup QA','This draft must stay hidden.','QA','idea','ZA',NULL,'private','draft');
INSERT INTO professional.projects (id,owner_id,slug,title,summary,visibility,status,looking_for_collaborators)
VALUES
  ('$privateProjectId'::uuid,'$qaAccountId'::uuid,'$privateProjectSlug','Private Project QA','This project must stay private.','private','published',true),
  ('$draftProjectId'::uuid,'$qaAccountId'::uuid,'$draftProjectSlug','Draft Project QA','This draft must stay hidden.','public','draft',true);
"@ | Out-Null

    $projectsResponse = Invoke-PublicRequest "$ApiBaseUrl/api/v3/projects?search=Learning&skill=python&origin=freelance&collaborators=true&sort=title&locale=fr&per_page=12"
    $projects = Read-Json $projectsResponse
    $project = @($projects.data)[0]
    $projectDetailResponse = Invoke-PublicRequest "$ApiBaseUrl/api/v3/projects/$($project.slug)?locale=fr"
    $projectDetail = Read-Json $projectDetailResponse
    $projectIDResponse = Invoke-PublicRequest "$ApiBaseUrl/api/v3/projects/$($project.public_id)?locale=fr"
    $projectID = Read-Json $projectIDResponse

    $startupsResponse = Invoke-PublicRequest "$ApiBaseUrl/api/v3/startups?search=LearnFlow&sector=EdTech&stage=mvp&country=ZA&sort=title&locale=fr&per_page=12"
    $startups = Read-Json $startupsResponse
    $startup = @($startups.data)[0]
    $startupDetailResponse = Invoke-PublicRequest "$ApiBaseUrl/api/v3/startups/$($startup.slug)?locale=fr"
    $startupDetail = Read-Json $startupDetailResponse
    $startupIDResponse = Invoke-PublicRequest "$ApiBaseUrl/api/v3/startups/$($startup.public_id)?locale=fr"
    $startupID = Read-Json $startupIDResponse

    $privateProjectList = Read-Json (Invoke-PublicRequest "$ApiBaseUrl/api/v3/projects?search=Private%20Project%20QA&locale=fr")
    $draftProjectList = Read-Json (Invoke-PublicRequest "$ApiBaseUrl/api/v3/projects?search=Draft%20Project%20QA&locale=fr")
    $privateProjectDetail = Invoke-PublicRequest "$ApiBaseUrl/api/v3/projects/$privateProjectSlug`?locale=fr"
    $draftStartupList = Read-Json (Invoke-PublicRequest "$ApiBaseUrl/api/v3/startups?search=Draft%20Startup%20QA&locale=fr")
    $draftStartupDetail = Invoke-PublicRequest "$ApiBaseUrl/api/v3/startups/$draftStartupSlug`?locale=fr"
    $privatePitchResponse = Invoke-PublicRequest "$ApiBaseUrl/api/v3/startups/$privatePitchSlug`?locale=fr"

    $projectListPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/projects?search=Learning&skill=python&origin=freelance&collaborators=true&sort=title"
    $projectPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/projects/$($project.slug)"
    $startupListPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/startups?search=LearnFlow&sector=EdTech&stage=mvp&country=ZA&sort=title"
    $startupPage = Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/startups/$($startup.slug)"

    $allPublicContent = @($projectsResponse.Content,$projectDetailResponse.Content,$projectIDResponse.Content,$startupsResponse.Content,$startupDetailResponse.Content,$startupIDResponse.Content,$privatePitchResponse.Content,$projectListPage.Content,$projectPage.Content,$startupListPage.Content,$startupPage.Content) -join "`n"

    $result.reconciliation = $reconciliation
    $result.idempotent_import_reconciled = $reconciled
    $result.project_filter_status = [int]$projectsResponse.StatusCode
    $result.project_filter_returns_expected = [int]$projects.meta.pagination.total -eq 1 -and $project.slug -eq 'learning-progress-tracker-demo'
    $result.project_detail_status = [int]$projectDetailResponse.StatusCode
    $result.project_uuid_resolves_same = [int]$projectIDResponse.StatusCode -eq 200 -and $projectID.data.slug -eq $project.slug
    $result.project_origin_is_freelance = $projectDetail.data.origin -eq 'freelance'
    $result.project_has_two_skills = @($projectDetail.data.skills).Count -eq 2
    $result.project_seeks_collaborators = [bool]$projectDetail.data.looking_for_collaborators
    $result.startup_filter_status = [int]$startupsResponse.StatusCode
    $result.startup_filter_returns_expected = [int]$startups.meta.pagination.total -eq 1 -and $startup.slug -eq 'learnflow-africa-demo'
    $result.startup_detail_status = [int]$startupDetailResponse.StatusCode
    $result.startup_uuid_resolves_same = [int]$startupIDResponse.StatusCode -eq 200 -and $startupID.data.slug -eq $startup.slug
    $result.startup_metadata_correct = $startupDetail.data.stage -eq 'mvp' -and $startupDetail.data.country -eq 'ZA' -and [int]$startupDetail.data.traction.learners -eq 120
    $result.startup_has_active_member = @($startupDetail.data.members).Count -eq 1
    $result.private_projects_hidden = [int]$privateProjectList.meta.pagination.total -eq 0 -and [int]$draftProjectList.meta.pagination.total -eq 0 -and [int]$privateProjectDetail.StatusCode -eq 404
    $result.draft_startup_hidden = [int]$draftStartupList.meta.pagination.total -eq 0 -and [int]$draftStartupDetail.StatusCode -eq 404
    $result.private_pitch_deck_hidden = [int]$privatePitchResponse.StatusCode -eq 200 -and -not $privatePitchResponse.Content.Contains($secretPitchDeck) -and -not $privatePitchResponse.Content.Contains('"pitch_deck"')
    $result.projects_page_status = [int]$projectListPage.StatusCode
    $result.project_page_status = [int]$projectPage.StatusCode
    $result.startups_page_status = [int]$startupListPage.StatusCode
    $result.startup_page_status = [int]$startupPage.StatusCode
    $result.next_pages_render_expected_content = $projectListPage.Content.Contains('Learning Progress Tracker') -and $projectPage.Content.Contains('Compétences démontrées') -and $startupListPage.Content.Contains('LearnFlow Africa') -and $startupPage.Content.Contains('Notre vision')
    $result.source_email_not_exposed = [string]::IsNullOrWhiteSpace($privacyValues[0]) -or -not $allPublicContent.Contains($privacyValues[0], [StringComparison]::OrdinalIgnoreCase)
    $result.source_mobile_not_exposed = $privacyValues.Count -lt 2 -or [string]::IsNullOrWhiteSpace($privacyValues[1]) -or -not $allPublicContent.Contains($privacyValues[1], [StringComparison]::OrdinalIgnoreCase)
    $result.qa_identity_not_exposed = -not $allPublicContent.Contains($qaEmail, [StringComparison]::OrdinalIgnoreCase) -and -not $allPublicContent.Contains($qaMobile, [StringComparison]::OrdinalIgnoreCase)
}
finally {
    Clean-Fixtures
}

$result.cleanup = Invoke-Database "SELECT (SELECT count(*) FROM professional.projects WHERE id IN ('$privateProjectId'::uuid,'$draftProjectId'::uuid) OR slug IN ('$privateProjectSlug','$draftProjectSlug'))::text || '|' || (SELECT count(*) FROM professional.startups WHERE id IN ('$privatePitchStartupId'::uuid,'$draftStartupId'::uuid) OR slug IN ('$privatePitchSlug','$draftStartupSlug'))::text || '|' || (SELECT count(*) FROM identity.accounts WHERE id='$qaAccountId'::uuid OR email='$qaEmail')::text;" -Scalar

$failed = @()
foreach ($name in @(
    'idempotent_import_reconciled','project_filter_returns_expected','project_uuid_resolves_same','project_origin_is_freelance','project_has_two_skills','project_seeks_collaborators',
    'startup_filter_returns_expected','startup_uuid_resolves_same','startup_metadata_correct','startup_has_active_member','private_projects_hidden','draft_startup_hidden','private_pitch_deck_hidden',
    'next_pages_render_expected_content','source_email_not_exposed','source_mobile_not_exposed','qa_identity_not_exposed'
)) {
    if (-not [bool]$result[$name]) { $failed += $name }
}
if ($result.project_filter_status -ne 200 -or $result.project_detail_status -ne 200 -or $result.startup_filter_status -ne 200 -or $result.startup_detail_status -ne 200 -or
    $result.projects_page_status -ne 200 -or $result.project_page_status -ne 200 -or $result.startups_page_status -ne 200 -or $result.startup_page_status -ne 200 -or $result.cleanup -ne '0|0|0') {
    $failed += 'status_or_cleanup_invariant'
}

$result | ConvertTo-Json -Depth 6
if ($failed.Count -gt 0) { throw "Ecosystem directory proof failed: $($failed -join ', ')" }
