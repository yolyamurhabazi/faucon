#requires -Version 7.0
<#
    Preuve du premier composant Rust du dépôt (ADR-002).

    Elle exerce toute la frontière : Go décide du travail, le worker Rust
    calcule les dérivés d'image, PostgreSQL porte l'état, et aucune table
    métier n'est touchée par Rust.

    Le worker est compilé et exécuté dans WSL, là où PostgreSQL est déjà isolé.
#>
param(
    [string]$ReportPath = 'docs/migration-v3/reports/media-pipeline-v3.json',
    [string]$Distribution = 'Ubuntu',
    [string]$Database = 'lms_v3'
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$reportFile = Join-Path $root $ReportPath
$widths = @(160, 320, 640)
$traversalJobId = ''

function Convert-ToWslPath {
    param([string]$WindowsPath)
    (& wsl.exe -d $Distribution -- wslpath -a ($WindowsPath -replace '\\', '/')).Trim()
}

function Invoke-Database {
    param([string]$Sql, [switch]$Scalar)
    $arguments = @(
        '-d', $Distribution, '--', 'env', 'PGPASSWORD=lms_local_only_change_me',
        'psql', '-h', '127.0.0.1', '-p', '54320', '-U', 'lms', '-d', $Database,
        '-v', 'ON_ERROR_STOP=1', '-q'
    )
    if ($Scalar) { $arguments += @('-A', '-t') }
    $arguments += @('-c', $Sql)
    $output = & wsl.exe @arguments
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL command failed.' }
    if ($Scalar) { return ($output | Out-String).Trim() }
    $output
}

function Invoke-Cargo {
    param([string[]]$CargoArguments)
    $manifest = Convert-ToWslPath (Join-Path $root 'apps/media')
    $arguments = @('-d', $Distribution, '--', 'sh', '-lc',
        "cd '$manifest' && CARGO_TERM_COLOR=never `$HOME/.cargo/bin/cargo $($CargoArguments -join ' ') 2>&1")
    $output = (& wsl.exe @arguments | Out-String)
    [pscustomobject]@{ ExitCode = $LASTEXITCODE; Output = $output }
}

function Invoke-Worker {
    param([int]$MaxJobs = 0, [string]$WorkerId = 'qa-worker', [long]$MaxPixels = 40000000, [switch]$Background)
    $manifest = Convert-ToWslPath (Join-Path $root 'apps/media')
    $sourceRoot = Convert-ToWslPath (Join-Path $root 'public')
    $derivativeRoot = Convert-ToWslPath (Join-Path $root 'storage/app/media-derivatives')
    # Une seule chaîne, construite par -f : un tableau joint par ' && ' coupait
    # entre chaque variable d'environnement, et le worker n'en recevait aucune.
    $command = "cd '{0}' && env LMS_POSTGRES_URL='postgres://lms:lms_local_only_change_me@127.0.0.1:54320/{1}' LMS_MEDIA_SOURCE_ROOT='{2}' LMS_MEDIA_DERIVATIVE_ROOT='{3}' LMS_MEDIA_WORKER_ID='{4}' LMS_MEDIA_MAX_JOBS={5} LMS_MEDIA_MAX_PIXELS={6} LMS_MEDIA_EXIT_WHEN_IDLE=1 ./target/release/media-worker 2>&1" -f $manifest, $Database, $sourceRoot, $derivativeRoot, $WorkerId, $MaxJobs, $MaxPixels
    if ($Background) {
        # Start-Process reciterait les guillemets de la commande. On la dépose
        # dans un script et on ne passe plus que son chemin.
        $scriptFile = Join-Path ([IO.Path]::GetTempPath()) ("lms-media-$WorkerId.sh")
        Set-Content -Path $scriptFile -Value $command -Encoding utf8 -NoNewline
        $scriptInWsl = Convert-ToWslPath $scriptFile
        return Start-Process -FilePath 'wsl.exe' -ArgumentList @('-d', $Distribution, '--', 'bash', $scriptInWsl) -WindowStyle Hidden -PassThru
    }
    $output = (& wsl.exe @('-d', $Distribution, '--', 'sh', '-lc', $command) | Out-String)
    [pscustomobject]@{ ExitCode = $LASTEXITCODE; Output = $output }
}

function Invoke-GoCommand {
    param([string[]]$GoArguments)
    Push-Location (Join-Path $root 'apps/backend')
    try {
        $env:LMS_POSTGRES_URL = "postgres://lms:lms_local_only_change_me@127.0.0.1:15432/$Database`?sslmode=disable"
        $output = (& go @GoArguments 2>&1 | Out-String)
        [pscustomobject]@{ ExitCode = $LASTEXITCODE; Output = $output }
    }
    finally { Pop-Location }
}

function Reset-Jobs {
    Invoke-Database @"
UPDATE media.derivative_jobs SET status='pending',attempts=0,claimed_at=NULL,claimed_by=NULL,
    finished_at=NULL,last_error=NULL,updated_at=CURRENT_TIMESTAMP
WHERE source_kind='product_media';
"@ | Out-Null
}

function Get-DerivativeFingerprint {
    Invoke-Database @"
SELECT COALESCE(string_agg(line,';' ORDER BY line),'') FROM (
  SELECT source_id::text||':'||requested_width::text||':'||width::text||'x'||height::text||':'||sha256 AS line
  FROM media.derivatives WHERE source_kind='product_media'
) rows;
"@ -Scalar
}

try {
    $catalog = Get-Content -Raw (Join-Path $root 'docs/migration-v3/data-catalog.mysql.json') | ConvertFrom-Json
    $source = $catalog.tables | Where-Object table -eq 'product_media'
    $migrationVersion = [int](Invoke-Database 'SELECT max(version_id) FROM goose_db_version WHERE is_applied;' -Scalar)
    $mediaTables = [int](Invoke-Database "SELECT count(*) FROM information_schema.tables WHERE table_schema='media';" -Scalar)
    $businessBefore = Invoke-Database "SELECT (SELECT count(*) FROM commerce.product_media)::text||'|'||(SELECT count(*) FROM commerce.products)::text||'|'||(SELECT count(*) FROM commerce.product_categories)::text;" -Scalar

    # 1. La chaîne Rust compile en release et ses tests passent.
    $cargoTest = Invoke-Cargo @('test', '--locked', '--quiet')
    $cargoBuild = Invoke-Cargo @('build', '--locked', '--release')
    $cargoClippyLess = Invoke-Cargo @('fmt', '--check')
    $rustTestCount = 0
    $testMatch = [regex]::Match($cargoTest.Output, 'test result: ok\. (\d+) passed')
    if ($testMatch.Success) { $rustTestCount = [int]$testMatch.Groups[1].Value }

    # 2. Go décide du travail, deux fois de suite.
    Invoke-Database "DELETE FROM media.derivatives; DELETE FROM media.derivative_jobs;" | Out-Null
    $firstEnqueue = Invoke-GoCommand @('run', './cmd/media-enqueue', '-widths', ($widths -join ','))
    $queuedFirst = [int]([regex]::Match($firstEnqueue.Output, '"queued":(\d+)')).Groups[1].Value
    $secondEnqueue = Invoke-GoCommand @('run', './cmd/media-enqueue', '-widths', ($widths -join ','))
    $queuedSecond = [int]([regex]::Match($secondEnqueue.Output, '"queued":(\d+)')).Groups[1].Value
    $expectedJobs = [int](Invoke-Database "SELECT count(*) FROM commerce.product_media WHERE media_type IN ('thumbnail','image') AND lower(path) ~ '\.(jpe?g|png|webp)`$';" -Scalar)

    # 3. Le worker Rust vide la file.
    $firstRun = Invoke-Worker -WorkerId 'qa-media-1'
    $afterFirst = Invoke-Database "SELECT (SELECT count(*) FROM media.derivative_jobs WHERE status='done')::text||'|'||(SELECT count(*) FROM media.derivatives)::text||'|'||(SELECT COALESCE(sum(attempts),0) FROM media.derivative_jobs)::text;" -Scalar
    $afterFirstParts = $afterFirst -split '\|'
    $fingerprintFirst = Get-DerivativeFingerprint

    # 4. Les fichiers existent et leurs empreintes correspondent.
    $derivativeRootWindows = Join-Path $root 'storage/app/media-derivatives'
    $rows = Invoke-Database "SELECT relative_path||'|'||sha256||'|'||byte_size::text FROM media.derivatives ORDER BY relative_path;" -Scalar
    $fileChecks = 0
    $fileMismatches = 0
    foreach ($row in ($rows -split "`n" | Where-Object { $_.Trim() })) {
        $parts = $row.Trim() -split '\|'
        $file = Join-Path $derivativeRootWindows ($parts[0] -replace '/', '\')
        if (-not (Test-Path $file)) { $fileMismatches++; continue }
        $actual = (Get-FileHash $file -Algorithm SHA256).Hash.ToLowerInvariant()
        $size = (Get-Item $file).Length
        if ($actual -ne $parts[1] -or $size -ne [long]$parts[2]) { $fileMismatches++ } else { $fileChecks++ }
    }

    # 5. Jamais d'agrandissement.
    $upscales = [int](Invoke-Database "SELECT count(*) FROM media.derivatives WHERE width>requested_width;" -Scalar)
    $clamped = [int](Invoke-Database "SELECT count(*) FROM media.derivatives WHERE width<requested_width;" -Scalar)

    # 6. Déterminisme : on rejoue et les empreintes doivent être identiques.
    Reset-Jobs
    $secondRun = Invoke-Worker -WorkerId 'qa-media-2'
    $fingerprintSecond = Get-DerivativeFingerprint

    # 7. Réclamation exclusive : deux workers en parallèle.
    Reset-Jobs
    $workers = @(
        (Invoke-Worker -WorkerId 'qa-media-par-1' -Background),
        (Invoke-Worker -WorkerId 'qa-media-par-2' -Background)
    )
    foreach ($worker in $workers) { $worker.WaitForExit(180000) | Out-Null }
    $concurrent = Invoke-Database "SELECT (SELECT count(*) FROM media.derivative_jobs WHERE status='done')::text||'|'||(SELECT COALESCE(sum(attempts),0) FROM media.derivative_jobs)::text||'|'||(SELECT count(*) FROM media.derivatives)::text;" -Scalar
    $concurrentParts = $concurrent -split '\|'
    $fingerprintConcurrent = Get-DerivativeFingerprint

    # 8. Une source hors racine est refusée, sans fichier écrit et sans boucle infinie.
    $traversalJobId = (Invoke-Database @"
INSERT INTO media.derivative_jobs(source_kind,source_id,source_path,requested_widths)
VALUES('product_media',gen_random_uuid(),'../../../../etc/passwd',ARRAY[160])
RETURNING id::text;
"@ -Scalar)
    $traversalRun = Invoke-Worker -WorkerId 'qa-media-traversal'
    $traversalState = Invoke-Database "SELECT status||'|'||attempts::text||'|'||(retry_after IS NOT NULL)::text||'|'||COALESCE(last_error,'') FROM media.derivative_jobs WHERE id='$traversalJobId'::uuid;" -Scalar
    $traversalParts = $traversalState -split '\|', 4
    $traversalDerivatives = [int](Invoke-Database "SELECT count(*) FROM media.derivatives WHERE job_id='$traversalJobId'::uuid;" -Scalar)

    # 9. Aucune table métier touchée par Rust.
    $businessAfter = Invoke-Database "SELECT (SELECT count(*) FROM commerce.product_media)::text||'|'||(SELECT count(*) FROM commerce.products)::text||'|'||(SELECT count(*) FROM commerce.product_categories)::text;" -Scalar
    $rustWritesOutsideMedia = [int](Invoke-Database @"
SELECT count(*) FROM media.derivatives WHERE produced_by NOT LIKE 'qa-media%';
"@ -Scalar)

    $assertions = [ordered]@{
        source_catalog_is_exact = $catalog.exact_counts -and [string]$source.row_count_kind -eq 'exact' -and [long]$source.row_count -eq 4
        migration_109_applied = $migrationVersion -ge 109
        media_schema_is_the_only_rust_surface = $mediaTables -eq 2
        rust_release_build_succeeds = $cargoBuild.ExitCode -eq 0
        rust_formatting_is_clean = $cargoClippyLess.ExitCode -eq 0
        rust_unit_tests_pass = $cargoTest.ExitCode -eq 0 -and $rustTestCount -ge 10
        go_enqueues_every_image = $firstEnqueue.ExitCode -eq 0 -and $queuedFirst -eq $expectedJobs -and $expectedJobs -gt 0
        enqueue_is_idempotent = $secondEnqueue.ExitCode -eq 0 -and $queuedSecond -eq 0
        worker_drains_the_queue = $firstRun.ExitCode -eq 0 -and [int]$afterFirstParts[0] -eq $expectedJobs
        every_requested_width_is_recorded = [int]$afterFirstParts[1] -eq ($expectedJobs * $widths.Count)
        each_job_is_claimed_once = [int]$afterFirstParts[2] -eq $expectedJobs
        files_exist_and_digests_match = $fileMismatches -eq 0 -and $fileChecks -eq ($expectedJobs * $widths.Count)
        worker_never_upscales = $upscales -eq 0
        worker_is_deterministic = $secondRun.ExitCode -eq 0 -and [string]$fingerprintSecond -eq [string]$fingerprintFirst
        claim_is_exclusive_under_concurrency = [int]$concurrentParts[0] -eq $expectedJobs -and [int]$concurrentParts[1] -eq $expectedJobs -and [int]$concurrentParts[2] -eq ($expectedJobs * $widths.Count) -and [string]$fingerprintConcurrent -eq [string]$fingerprintFirst
        traversal_source_is_refused = [string]$traversalParts[0] -eq 'pending' -and [int]$traversalParts[1] -eq 1 -and [string]$traversalParts[2] -eq 'true' -and [string]$traversalParts[3] -match 'source refus' -and $traversalDerivatives -eq 0
        rust_writes_no_business_table = [string]$businessAfter -eq [string]$businessBefore
        every_derivative_declares_its_worker = $rustWritesOutsideMedia -eq 0
    }

    $passed = -not ($assertions.Values -contains $false)
    $report = [ordered]@{
        schema_version = 1
        generated_at = (Get-Date).ToUniversalTime().ToString('o')
        passed = $passed
        evidence = @{
            migration_version = $migrationVersion
            source_rows = [long]$source.row_count
            requested_widths = $widths
            expected_jobs = $expectedJobs
            derivatives = [int]$afterFirstParts[1]
            files_verified = $fileChecks
            clamped_variants = $clamped
            rust_unit_tests = $rustTestCount
            rust_version = ((Invoke-Cargo @('--version')).Output).Trim()
        }
        assertions = $assertions
    }
    New-Item -ItemType Directory -Force -Path (Split-Path $reportFile -Parent) | Out-Null
    $report | ConvertTo-Json -Depth 10 | Set-Content $reportFile -Encoding utf8
    $hash = (Get-FileHash $reportFile -Algorithm SHA256).Hash.ToLowerInvariant()
    [ordered]@{ report = $reportFile; sha256 = $hash; passed = $passed; assertions = $assertions } | ConvertTo-Json -Depth 10
    if (-not $passed) { exit 1 }
}
finally {
    if ($traversalJobId) {
        Invoke-Database "DELETE FROM media.derivative_jobs WHERE id='$traversalJobId'::uuid;" | Out-Null
    }
}
