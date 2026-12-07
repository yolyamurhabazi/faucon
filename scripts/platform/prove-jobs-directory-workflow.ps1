param(
    [string]$ApiBaseUrl = 'http://localhost:8081',
    [string]$WebBaseUrl = 'http://localhost:3000'
)

$ErrorActionPreference='Stop'
$databaseUrl='postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable'
$qaAccountId='b2830000-0000-4000-8000-000000000001'
$privateJobId='b2830000-0000-4000-8000-000000000002'
$draftJobId='b2830000-0000-4000-8000-000000000003'
$privateSlug='qa-private-job'
$draftSlug='qa-draft-job'
$qaEmail='jobs-private-qa@example.invalid'
$qaMobile='+999000000283'

function Invoke-Database([string]$Sql,[switch]$Scalar){$arguments=@('--','env','PGPASSWORD=lms_local_only_change_me','psql',$databaseUrl,'-v','ON_ERROR_STOP=1','-q');if($Scalar){$arguments+=@('-A','-t')};$arguments+=@('-c',$Sql);$output=& wsl @arguments;if($LASTEXITCODE -ne 0){throw 'PostgreSQL command failed.'};if($Scalar){return ($output|Out-String).Trim()};return $output}
function Invoke-ProfessionalImport{$command="cd /mnt/c/laragon/www/lms/apps/backend && LMS_POSTGRES_URL='$databaseUrl' /usr/local/go/bin/go run ./cmd/import-professional --strict-counts=true";& wsl -d Ubuntu -- bash -lc $command|Out-Null;if($LASTEXITCODE -ne 0){throw 'Professional import failed.'}}
function Invoke-PublicRequest([string]$Uri){Invoke-WebRequest -UseBasicParsing -SkipHttpErrorCheck -Uri $Uri -Headers @{Accept='application/json';'Accept-Language'='fr'}}
function Read-Json([object]$Response){if(-not $Response.Content){return $null};return $Response.Content|ConvertFrom-Json}
function Clean-Fixtures{Invoke-Database @"
DELETE FROM professional.job_translations WHERE job_id IN ('$privateJobId'::uuid,'$draftJobId'::uuid);
DELETE FROM professional.jobs WHERE id IN ('$privateJobId'::uuid,'$draftJobId'::uuid) OR slug IN ('$privateSlug','$draftSlug');
DELETE FROM identity.accounts WHERE id='$qaAccountId'::uuid OR email='$qaEmail';
"@|Out-Null}

$result=[ordered]@{}
try{
  Invoke-ProfessionalImport;Invoke-ProfessionalImport
  $reconciliation=Invoke-Database @"
WITH current_run AS (SELECT id FROM migration.runs WHERE status IN ('loaded','reconciled') AND EXISTS(SELECT 1 FROM migration.active_source_rows row WHERE row.run_id=migration.runs.id) ORDER BY started_at DESC LIMIT 1)
SELECT
(SELECT count(*) FROM migration.active_source_rows WHERE run_id=(SELECT id FROM current_run) AND table_name='job_categories')::text||':'||(SELECT count(*) FROM professional.job_categories WHERE legacy_id IS NOT NULL)::text||'|'||
(SELECT count(*) FROM migration.active_source_rows WHERE run_id=(SELECT id FROM current_run) AND table_name='job_category_translations')::text||':'||(SELECT count(*) FROM professional.job_category_translations WHERE legacy_id IS NOT NULL)::text||'|'||
(SELECT count(*) FROM migration.active_source_rows WHERE run_id=(SELECT id FROM current_run) AND table_name='jobs')::text||':'||(SELECT count(*) FROM professional.jobs WHERE legacy_id IS NOT NULL)::text||'|'||
(SELECT count(*) FROM migration.active_source_rows WHERE run_id=(SELECT id FROM current_run) AND table_name='job_translations')::text||':'||(SELECT count(*) FROM professional.job_translations WHERE legacy_id IS NOT NULL)::text||'|'||
(SELECT count(*) FROM migration.active_source_rows WHERE run_id=(SELECT id FROM current_run) AND table_name='skillables' AND payload->>'skillable_type'='App\Models\Job')::text||':'||(SELECT count(*) FROM professional.job_skills value JOIN professional.jobs job ON job.id=value.job_id WHERE job.legacy_id IS NOT NULL)::text;
"@ -Scalar
  $reconciled=$true;foreach($pair in $reconciliation.Split('|')){$values=$pair.Split(':');if($values.Count -ne 2 -or [int]$values[0] -ne [int]$values[1]){$reconciled=$false}}
  $sourcePrivacy=Invoke-Database "SELECT COALESCE(account.email::text,'')||'|'||COALESCE(account.mobile,'') FROM professional.jobs job JOIN identity.accounts account ON account.id=job.creator_id WHERE job.legacy_id IS NOT NULL ORDER BY job.legacy_id LIMIT 1;" -Scalar;$privacy=$sourcePrivacy.Split('|')

  Clean-Fixtures
  Invoke-Database @"
INSERT INTO identity.accounts(id,display_name,username,email,mobile,status,contact_verified) VALUES('$qaAccountId'::uuid,'Jobs Private QA','jobs_private_qa','$qaEmail','$qaMobile','active',true);
INSERT INTO professional.jobs(id,creator_id,slug,work_arrangement,payment_type,payment_period,status,is_private) VALUES
('$privateJobId'::uuid,'$qaAccountId'::uuid,'$privateSlug','remote','negotiable','month','published',true),
('$draftJobId'::uuid,'$qaAccountId'::uuid,'$draftSlug','remote','negotiable','month','draft',false);
INSERT INTO professional.job_translations(job_id,locale,title,summary,description) VALUES
('$privateJobId'::uuid,'fr','Emploi privé QA','Secret','Ne jamais exposer'),
('$draftJobId'::uuid,'fr','Emploi brouillon QA','Brouillon','Ne jamais exposer');
"@|Out-Null

  $listResponse=Invoke-PublicRequest "$ApiBaseUrl/api/v3/jobs?search=Python&skill=python&category=Technologie&work_arrangement=remote&payment_type=range&sort=salary&locale=fr&per_page=12";$list=Read-Json $listResponse;$job=@($list.data)[0]
  $detailResponse=Invoke-PublicRequest "$ApiBaseUrl/api/v3/jobs/$($job.slug)?locale=fr";$detail=Read-Json $detailResponse
  $idResponse=Invoke-PublicRequest "$ApiBaseUrl/api/v3/jobs/$($job.public_id)?locale=fr";$idDetail=Read-Json $idResponse
  $privateList=Read-Json(Invoke-PublicRequest "$ApiBaseUrl/api/v3/jobs?search=Emploi%20priv%C3%A9%20QA&locale=fr")
  $draftList=Read-Json(Invoke-PublicRequest "$ApiBaseUrl/api/v3/jobs?search=Emploi%20brouillon%20QA&locale=fr")
  $privateDetail=Invoke-PublicRequest "$ApiBaseUrl/api/v3/jobs/$privateSlug`?locale=fr";$draftDetail=Invoke-PublicRequest "$ApiBaseUrl/api/v3/jobs/$draftSlug`?locale=fr"
  $listPage=Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/jobs?search=Python&skill=python&category=Technologie&work_arrangement=remote&payment_type=range&sort=salary"
  $detailPage=Invoke-WebRequest -UseBasicParsing -Uri "$WebBaseUrl/jobs/$($job.slug)"
  $publicContent=@($listResponse.Content,$detailResponse.Content,$idResponse.Content,$listPage.Content,$detailPage.Content)-join"`n"

  $result.reconciliation=$reconciliation;$result.idempotent_import_reconciled=$reconciled
  $result.list_status=[int]$listResponse.StatusCode;$result.combined_filters_return_expected=[int]$list.meta.pagination.total -eq 1 -and $job.slug -eq 'junior-python-learning-developer-demo'
  $result.detail_status=[int]$detailResponse.StatusCode;$result.uuid_resolves_same_job=[int]$idResponse.StatusCode -eq 200 -and $idDetail.data.slug -eq $job.slug
  $result.three_skills_imported=@($detail.data.skills).Count -eq 3;$result.salary_is_server_snapshot=[int64]$detail.data.salary.min_minor -eq 120000 -and [int64]$detail.data.salary.max_minor -eq 220000 -and $detail.data.salary.currency -eq 'USD'
  $result.expiry_is_explicit=[bool]$detail.data.expired -and -not [string]::IsNullOrWhiteSpace($detail.data.hiring_end_at)
  $result.private_and_draft_hidden=[int]$privateList.meta.pagination.total -eq 0 -and [int]$draftList.meta.pagination.total -eq 0 -and [int]$privateDetail.StatusCode -eq 404 -and [int]$draftDetail.StatusCode -eq 404
  $result.list_page_status=[int]$listPage.StatusCode;$result.detail_page_status=[int]$detailPage.StatusCode;$result.next_pages_render_expected=$listPage.Content.Contains('Développeur Python junior') -and $detailPage.Content.Contains('Compétences recherchées') -and $detailPage.Content.Contains('Candidatures clôturées')
  $result.source_email_not_exposed=[string]::IsNullOrWhiteSpace($privacy[0]) -or -not $publicContent.Contains($privacy[0],[StringComparison]::OrdinalIgnoreCase)
  $result.source_mobile_not_exposed=$privacy.Count -lt 2 -or [string]::IsNullOrWhiteSpace($privacy[1]) -or -not $publicContent.Contains($privacy[1],[StringComparison]::OrdinalIgnoreCase)
  $result.qa_identity_not_exposed=-not $publicContent.Contains($qaEmail,[StringComparison]::OrdinalIgnoreCase) -and -not $publicContent.Contains($qaMobile,[StringComparison]::OrdinalIgnoreCase)
}finally{Clean-Fixtures}

$result.cleanup=Invoke-Database "SELECT (SELECT count(*) FROM professional.jobs WHERE id IN ('$privateJobId'::uuid,'$draftJobId'::uuid) OR slug IN ('$privateSlug','$draftSlug'))::text||'|'||(SELECT count(*) FROM identity.accounts WHERE id='$qaAccountId'::uuid OR email='$qaEmail')::text;" -Scalar
$failed=@();foreach($name in @('idempotent_import_reconciled','combined_filters_return_expected','uuid_resolves_same_job','three_skills_imported','salary_is_server_snapshot','expiry_is_explicit','private_and_draft_hidden','next_pages_render_expected','source_email_not_exposed','source_mobile_not_exposed','qa_identity_not_exposed')){if(-not [bool]$result[$name]){$failed+=$name}}
if($result.list_status -ne 200 -or $result.detail_status -ne 200 -or $result.list_page_status -ne 200 -or $result.detail_page_status -ne 200 -or $result.cleanup -ne '0|0'){$failed+='status_or_cleanup_invariant'}
$result|ConvertTo-Json -Depth 6;if($failed.Count -gt 0){throw "Jobs directory proof failed: $($failed -join ', ')"}
