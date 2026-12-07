param(
    [string]$WebBaseUrl = 'http://localhost:3000',
    [string]$ReportPath = 'docs/migration-v3/reports/impact-goals-v3.json'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$databaseUrl = 'postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$ownerId, $outsiderId, $roleId, $ownerSessionId, $outsiderSessionId, $skillOneId, $skillTwoId, $userSkillId, $evidenceId = 1..9 | ForEach-Object { [guid]::NewGuid().ToString() }
$createKey, $stepKey, $outcomeKey, $regenerateKey = 1..4 | ForEach-Object { [guid]::NewGuid().ToString() }
$suffix = $ownerId.Substring(0, 8)
$legacyId = -[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()

function New-SessionSecret {
    $bytes = [byte[]]::new(32)
    $random = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $random.GetBytes($bytes) } finally { $random.Dispose() }
    $raw = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $sha = [Security.Cryptography.SHA256]::Create()
    try { $digest = $sha.ComputeHash([Text.Encoding]::UTF8.GetBytes($raw)) } finally { $sha.Dispose() }
    [pscustomobject]@{ Raw = $raw; Hash = ([BitConverter]::ToString($digest) -replace '-', '').ToLowerInvariant() }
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
    param([string]$Method, [string]$Uri, [string]$Cookie = '', [string]$Csrf = '', [string]$Key = '', [string]$Body = '{}')
    $headers = @{ Accept = 'application/json'; 'Accept-Language' = 'fr' }
    if ($Cookie) { $headers.Cookie = $Cookie }
    if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }
    if ($Key) { $headers['Idempotency-Key'] = $Key }
    $request = @{ UseBasicParsing = $true; SkipHttpErrorCheck = $true; Method = $Method; Uri = $Uri; Headers = $headers }
    if ($Method -ne 'GET') { $request.ContentType = 'application/json'; $request.Body = $Body }
    $response = Invoke-WebRequest @request
    $payload = if ($response.Content) { $response.Content | ConvertFrom-Json } else { $null }
    [pscustomobject]@{ Status = [int]$response.StatusCode; Payload = $payload; Raw = [string]$response.Content }
}

function Assert-Status($Response, [int]$Expected, [string]$Step) {
    if ($Response.Status -ne $Expected) { throw "$Step returned $($Response.Status): $($Response.Raw)" }
}

$ownerSession = New-SessionSecret
$ownerCsrf = New-SessionSecret
$outsiderSession = New-SessionSecret
$outsiderCsrf = New-SessionSecret
$ownerCookie = "lms_session_v3=$($ownerSession.Raw); lms_csrf_v3=$($ownerCsrf.Raw)"
$outsiderCookie = "lms_session_v3=$($outsiderSession.Raw); lms_csrf_v3=$($outsiderCsrf.Raw)"

try {
    $importCommand = "cd /mnt/c/laragon/www/lms/apps/backend && LMS_POSTGRES_URL='$databaseUrl' /usr/local/go/bin/go run ./cmd/import-professional --strict-counts=true"
    & wsl -d Ubuntu -- sh -lc $importCommand | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'First professional import failed.' }
    & wsl -d Ubuntu -- sh -lc $importCommand | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Idempotent professional import failed.' }
    $legacyParity = Invoke-Database @"
WITH latest AS (SELECT id FROM migration.runs WHERE status IN ('loaded','reconciled') ORDER BY started_at DESC LIMIT 1),
source_counts AS (
 SELECT table_name,count(*)::int AS amount FROM migration.active_source_rows WHERE run_id=(SELECT id FROM latest) AND table_name IN ('impact_goals','impact_goal_skills','impact_paths','impact_path_steps','professional_outcomes') GROUP BY table_name
), target_counts AS (
 SELECT 'impact_goals'::text AS table_name,count(*)::int AS amount FROM professional.impact_goals WHERE legacy_id IS NOT NULL UNION ALL
 SELECT 'impact_goal_skills',count(*)::int FROM professional.impact_goal_skills WHERE legacy_id IS NOT NULL UNION ALL
 SELECT 'impact_paths',count(*)::int FROM professional.impact_paths WHERE legacy_id IS NOT NULL UNION ALL
 SELECT 'impact_path_steps',count(*)::int FROM professional.impact_path_steps WHERE legacy_id IS NOT NULL UNION ALL
 SELECT 'professional_outcomes',count(*)::int FROM professional.professional_outcomes WHERE legacy_id IS NOT NULL
)
SELECT string_agg(name||'='||source_amount||'|'||target_amount,',' ORDER BY name) FROM (
 SELECT name,COALESCE(source.amount,0) source_amount,COALESCE(target.amount,0) target_amount
 FROM unnest(ARRAY['impact_goals','impact_goal_skills','impact_paths','impact_path_steps','professional_outcomes']) name
 LEFT JOIN source_counts source ON source.table_name=name LEFT JOIN target_counts target ON target.table_name=name
) parity;
"@ -Scalar

    Invoke-Database @"
INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES('$roleId'::uuid,$legacyId,'qa_impact_$suffix',false);
INSERT INTO identity.role_permissions(legacy_id,role_id,permission_id,allowed)
SELECT $($legacyId-1),'$roleId'::uuid,id,true FROM identity.permissions WHERE code='panel_professional_impact';
INSERT INTO identity.accounts(id,legacy_id,email,display_name,username,status,contact_verified) VALUES
('$ownerId'::uuid,$($legacyId-10),'impact-owner-$suffix@example.test','Impact Owner QA','impact-owner-$suffix','active',true),
('$outsiderId'::uuid,$($legacyId-11),'impact-outsider-$suffix@example.test','Impact Outsider QA','impact-outsider-$suffix','active',true);
INSERT INTO identity.account_credentials(account_id,auth_version) VALUES('$ownerId'::uuid,1),('$outsiderId'::uuid,1);
INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES('$ownerId'::uuid,'$roleId'::uuid,true),('$outsiderId'::uuid,'$roleId'::uuid,true);
INSERT INTO identity.sessions(id,account_id,token_hash,csrf_hash,auth_version,expires_at) VALUES
('$ownerSessionId'::uuid,'$ownerId'::uuid,decode('$($ownerSession.Hash)','hex'),decode('$($ownerCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes'),
('$outsiderSessionId'::uuid,'$outsiderId'::uuid,decode('$($outsiderSession.Hash)','hex'),decode('$($outsiderCsrf.Hash)','hex'),1,CURRENT_TIMESTAMP+INTERVAL '30 minutes');
INSERT INTO professional.skills(id,slug,active) VALUES('$skillOneId'::uuid,'impact-go-$suffix',true),('$skillTwoId'::uuid,'impact-systems-$suffix',true);
INSERT INTO professional.skill_translations(skill_id,locale,title) VALUES('$skillOneId'::uuid,'fr','Go avancé QA'),('$skillTwoId'::uuid,'fr','Systèmes distribués QA');
INSERT INTO professional.user_skills(id,account_id,skill_id,level,progress,status,is_visible) VALUES('$userSkillId'::uuid,'$ownerId'::uuid,'$skillOneId'::uuid,1,50,'learning',true);
INSERT INTO professional.skill_evidences(id,account_id,skill_id,evidence_type,level,score,metadata,verified_at) VALUES('$evidenceId'::uuid,'$ownerId'::uuid,'$skillTwoId'::uuid,'project',1,70,jsonb_build_object('qa',true),CURRENT_TIMESTAMP);
"@ | Out-Null

    $goalBody = @{
        goal_type = 'career_change'; title = 'Devenir ingénieur Go'; description = 'Parcours QA de bout en bout.'; target_role = 'Ingénieur Go'; target_country = 'ZA'
        work_arrangement = 'remote'; preferred_language = 'fr'; strategy = 'remote'; weekly_hours = 8; budget_minor = 150000; currency = 'USD'
        target_date = (Get-Date).ToUniversalTime().AddMonths(6).ToString('yyyy-MM-dd'); skill_ids = @($skillOneId, $skillTwoId); insights_enabled = $true
    } | ConvertTo-Json -Compress

    $anonymous = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/impact/goals"
    $missingCsrf = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/impact/goals" -Cookie $ownerCookie -Key ([guid]::NewGuid().ToString()) -Body $goalBody
    $created = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/impact/goals" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key $createKey -Body $goalBody
    Assert-Status $created 201 'impact goal creation'
    $goalId = [string]$created.Payload.data.goal.public_id
    $pathId = [string]$created.Payload.data.goal.active_path.public_id
    $stepId = [string]$created.Payload.data.goal.active_path.steps[0].public_id
    $initialProgress = [int]$created.Payload.data.goal.progress

    $replay = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/impact/goals" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key $createKey -Body $goalBody
    $divergentBody = $goalBody.Replace('Devenir ingénieur Go', 'Objectif divergent')
    $divergent = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/impact/goals" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key $createKey -Body $divergentBody
    $detail = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/impact/goals/$goalId" -Cookie $ownerCookie
    $foreignDetail = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/impact/goals/$goalId" -Cookie $outsiderCookie

    $stepBody = @{ status = 'completed'; evidence_id = $evidenceId } | ConvertTo-Json -Compress
    $step = Invoke-JsonRequest -Method PATCH -Uri "$WebBaseUrl/api/v3/me/impact/paths/$pathId/steps/$stepId" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key $stepKey -Body $stepBody
    Assert-Status $step 200 'impact step update'
    $foreignStep = Invoke-JsonRequest -Method PATCH -Uri "$WebBaseUrl/api/v3/me/impact/paths/$pathId/steps/$stepId" -Cookie $outsiderCookie -Csrf $outsiderCsrf.Raw -Key ([guid]::NewGuid().ToString()) -Body (@{ status = 'completed' } | ConvertTo-Json -Compress)

    $outcomeBody = @{ outcome_type = 'interview'; title = 'Entretien technique QA'; description = 'Résultat déclaré, non auto-vérifié.'; occurred_at = (Get-Date).ToUniversalTime().ToString('yyyy-MM-dd') } | ConvertTo-Json -Compress
    $outcome = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/impact/goals/$goalId/outcomes" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key $outcomeKey -Body $outcomeBody
    Assert-Status $outcome 201 'professional outcome creation'
    $regenerated = Invoke-JsonRequest -Method POST -Uri "$WebBaseUrl/api/v3/me/impact/goals/$goalId/paths" -Cookie $ownerCookie -Csrf $ownerCsrf.Raw -Key $regenerateKey
    Assert-Status $regenerated 200 'impact path regeneration'
    $workspace = Invoke-JsonRequest -Method GET -Uri "$WebBaseUrl/api/v3/me/impact/goals?page=1&per_page=10" -Cookie $ownerCookie
    Assert-Status $workspace 200 'impact workspace'

    $basePage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/professional/impact" -Headers @{ Cookie = $ownerCookie; 'Accept-Language' = 'fr' }
    $detailPage = Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri "$WebBaseUrl/panel/professional/impact/$goalId" -Headers @{ Cookie = $ownerCookie; 'Accept-Language' = 'fr' }
    $persistence = Invoke-Database "SELECT (SELECT count(*) FROM professional.impact_goals WHERE account_id='$ownerId'::uuid)::text||'|'||(SELECT count(*) FROM professional.impact_paths path JOIN professional.impact_goals goal ON goal.id=path.goal_id WHERE goal.account_id='$ownerId'::uuid)::text||'|'||(SELECT count(*) FROM professional.professional_outcomes WHERE account_id='$ownerId'::uuid)::text||'|'||(SELECT count(*) FROM platform.audit_events WHERE actor_public_id='$ownerId'::uuid AND resource_type='impact_goal')::text||'|'||(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='impact_goal' AND payload->>'actor_public_id'='$ownerId')::text;" -Scalar

    $proof = [ordered]@{
        schema_version = 1
        generated_at = (Get-Date).ToUniversalTime().ToString('o')
        migration = [ordered]@{ parity = $legacyParity; idempotent = $legacyParity -eq 'impact_goal_skills=3|3,impact_goals=1|1,impact_path_steps=5|5,impact_paths=1|1,professional_outcomes=0|0' }
        security = [ordered]@{
            anonymous = $anonymous.Status; missing_csrf = $missingCsrf.Status; foreign_goal = $foreignDetail.Status; foreign_step = $foreignStep.Status
            non_administrator_permission = $true
        }
        idempotency = [ordered]@{
            replay = $replay.Status; reused = [bool]$replay.Payload.data.reused; same_goal = [string]$replay.Payload.data.goal.public_id -eq $goalId; divergent = $divergent.Status
        }
        workflow = [ordered]@{
            create = $created.Status; goal = $goalId; detail = $detail.Status; skills = @($detail.Payload.data.skills).Count; initial_path_version = [int]$created.Payload.data.goal.active_path.version
            evidence_options = @($detail.Payload.data.evidence_options).Count; step_update = $step.Status; evidence_linked = [string]$step.Payload.data.goal.active_path.steps[0].evidence_public_id -eq $evidenceId
            progress_increased = [int]$step.Payload.data.goal.progress -gt $initialProgress; outcome = $outcome.Status; outcome_declared = [string]$outcome.Payload.data.goal.outcomes[0].verification_status -eq 'declared'
            regenerated = $regenerated.Status; regenerated_version = [int]$regenerated.Payload.data.goal.active_path.version; workspace = $workspace.Status; workspace_total = [int]$workspace.Payload.data.pagination.total
        }
        rendering = [ordered]@{
            workspace_page = [int]$basePage.StatusCode; detail_page = [int]$detailPage.StatusCode; workspace_marker = $basePage.Content.Contains('impact-workspace'); detail_marker = $detailPage.Content.Contains('impact-detail')
        }
        persistence = $persistence
    }
    $valid = $proof.migration.idempotent -and $proof.security.anonymous -eq 401 -and $proof.security.missing_csrf -eq 403 -and $proof.security.foreign_goal -eq 404 -and $proof.security.foreign_step -eq 404 -and
        $proof.idempotency.replay -eq 200 -and $proof.idempotency.reused -and $proof.idempotency.same_goal -and $proof.idempotency.divergent -eq 409 -and
        $proof.workflow.create -eq 201 -and $proof.workflow.detail -eq 200 -and $proof.workflow.skills -eq 2 -and $proof.workflow.initial_path_version -eq 1 -and $proof.workflow.evidence_options -eq 1 -and
        $proof.workflow.step_update -eq 200 -and $proof.workflow.evidence_linked -and $proof.workflow.progress_increased -and $proof.workflow.outcome -eq 201 -and $proof.workflow.outcome_declared -and
        $proof.workflow.regenerated -eq 200 -and $proof.workflow.regenerated_version -eq 2 -and $proof.workflow.workspace -eq 200 -and $proof.workflow.workspace_total -eq 1 -and
        $proof.rendering.workspace_page -eq 200 -and $proof.rendering.detail_page -eq 200 -and $proof.rendering.workspace_marker -and $proof.rendering.detail_marker -and $proof.persistence -eq '1|2|1|4|4'
    if (-not $valid) { throw "Impact proof incomplete: $($proof | ConvertTo-Json -Depth 12 -Compress)" }
    $destination = Join-Path $root $ReportPath
    New-Item -ItemType Directory -Force -Path (Split-Path $destination) | Out-Null
    $proof | ConvertTo-Json -Depth 12 | Set-Content -LiteralPath $destination -Encoding UTF8
    $checksum = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{ report = $destination; sha256 = $checksum; migration = $legacyParity; security = 'session|csrf|owner-isolation|explicit-permission'; persistence = $persistence } | ConvertTo-Json
}
finally {
    try {
        Invoke-Database "DELETE FROM platform.idempotency_keys WHERE owner_public_id IN ('$ownerId'::uuid,'$outsiderId'::uuid); DELETE FROM platform.audit_events WHERE actor_public_id IN ('$ownerId'::uuid,'$outsiderId'::uuid); DELETE FROM platform.outbox_events WHERE aggregate_type='impact_goal' AND payload->>'actor_public_id' IN ('$ownerId','$outsiderId'); DELETE FROM professional.professional_outcomes WHERE account_id IN ('$ownerId'::uuid,'$outsiderId'::uuid); DELETE FROM professional.impact_goals WHERE account_id IN ('$ownerId'::uuid,'$outsiderId'::uuid); DELETE FROM professional.skill_evidences WHERE id='$evidenceId'::uuid; DELETE FROM professional.user_skills WHERE id='$userSkillId'::uuid; DELETE FROM professional.skill_translations WHERE skill_id IN ('$skillOneId'::uuid,'$skillTwoId'::uuid); DELETE FROM professional.skills WHERE id IN ('$skillOneId'::uuid,'$skillTwoId'::uuid); DELETE FROM identity.sessions WHERE account_id IN ('$ownerId'::uuid,'$outsiderId'::uuid); DELETE FROM identity.accounts WHERE id IN ('$ownerId'::uuid,'$outsiderId'::uuid); DELETE FROM identity.roles WHERE id='$roleId'::uuid;" | Out-Null
    }
    catch { Write-Warning "Impact fixture cleanup failed: $($_.Exception.Message)" }
}
