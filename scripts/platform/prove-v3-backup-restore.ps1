param(
    [string]$BackupRoot = 'C:\laragon\backups\lms-v3',
    [string]$SourceDatabase = 'lms_v3',
    [string]$ReportPath = 'docs/migration-v3/reports/v3-backup-restore.json'
)

$ErrorActionPreference = 'Stop'
$workspace = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$backupRootFull = [System.IO.Path]::GetFullPath($BackupRoot)
$workspacePrefix = $workspace.TrimEnd('\') + '\'
$restoreDatabase = 'lms_v3_restore_check_' + (Get-Date).ToUniversalTime().ToString('yyyyMMddHHmmss')
$sourceUrl = "postgres://lms:lms_local_only_change_me@127.0.0.1:54320/$SourceDatabase`?sslmode=disable"
$restoreUrl = "postgres://lms:lms_local_only_change_me@127.0.0.1:54320/$restoreDatabase`?sslmode=disable"
$restoreCreated = $false

if ($SourceDatabase -ne 'lms_v3') {
    throw 'This local disaster-recovery proof is hard-limited to the lms_v3 source database.'
}
if ($restoreDatabase -notmatch '^lms_v3_restore_check_[0-9]{14}$') {
    throw 'The generated restore database name failed its safety guard.'
}
if (($backupRootFull.TrimEnd('\') + '\').StartsWith($workspacePrefix, [StringComparison]::OrdinalIgnoreCase)) {
    throw 'Backups must remain outside the Web workspace.'
}

New-Item -ItemType Directory -Path $backupRootFull -Force | Out-Null
$stamp = (Get-Date).ToUniversalTime().ToString('yyyyMMddTHHmmssZ')
$exerciseRoot = Join-Path $backupRootFull "backup-$stamp"
$restoreFilesRoot = Join-Path $exerciseRoot 'restore-check'
$metadataRoot = Join-Path $exerciseRoot 'metadata'
$dumpPath = Join-Path $exerciseRoot 'lms-v3.pgdump'
$storagePath = Join-Path $exerciseRoot 'private-storage.tar.gz'
$countQueryPath = Join-Path $metadataRoot 'exact-table-counts.sql'
New-Item -ItemType Directory -Path $exerciseRoot,$restoreFilesRoot,$metadataRoot | Out-Null

function Convert-ToWslPath([string]$Path) {
    $full = [System.IO.Path]::GetFullPath($Path)
    if ($full.Length -lt 3 -or $full[1] -ne ':') { throw "Unsupported Windows path: $full" }
    return '/mnt/' + $full.Substring(0, 1).ToLowerInvariant() + '/' + $full.Substring(3).Replace('\', '/')
}

function Assert-LastCommand([string]$Message) {
    if ($LASTEXITCODE -ne 0) { throw $Message }
}

function Get-StorageInventory([string]$Root) {
    $items = @()
    foreach ($relativeRoot in @('storage\app\v3-private', 'storage\app\research')) {
        $absoluteRoot = Join-Path $Root $relativeRoot
        if (-not (Test-Path -LiteralPath $absoluteRoot -PathType Container)) {
            throw "Required private storage directory is missing: $absoluteRoot"
        }
        foreach ($file in Get-ChildItem -LiteralPath $absoluteRoot -Recurse -File | Sort-Object FullName) {
            $relative = [System.IO.Path]::GetRelativePath($Root, $file.FullName).Replace('\', '/')
            $items += [ordered]@{
                path = $relative
                bytes = [int64]$file.Length
                sha256 = (Get-FileHash -LiteralPath $file.FullName -Algorithm SHA256).Hash.ToLowerInvariant()
            }
        }
    }
    return @($items)
}

function Get-ExactTableCounts([string]$DatabaseUrl, [string]$QueryFile) {
    $linuxQueryFile = Convert-ToWslPath $QueryFile
    $lines = & wsl -d Ubuntu -- /usr/bin/psql $DatabaseUrl -XqAt -f $linuxQueryFile
    Assert-LastCommand 'Exact PostgreSQL table counts could not be collected.'
    $counts = [ordered]@{}
    foreach ($line in @($lines)) {
        $value = [string]$line
        if ($value -notmatch '^([a-z_][a-z0-9_]*\.[a-z_][a-z0-9_]*)\|([0-9]+)$') {
            if (-not [string]::IsNullOrWhiteSpace($value)) { throw "Unexpected count output: $value" }
            continue
        }
        $counts[$Matches[1]] = [int64]$Matches[2]
    }
    return $counts
}

function Convert-InventoryToCanonicalJson($Inventory) {
    return (@($Inventory) | ConvertTo-Json -Depth 5 -Compress)
}

@'
CREATE TEMP TABLE exact_table_counts(table_name text PRIMARY KEY, row_count bigint NOT NULL);
DO $counting$
DECLARE
    relation record;
    exact_count bigint;
BEGIN
    FOR relation IN
        SELECT schemaname, tablename
        FROM pg_tables
        WHERE schemaname NOT IN ('pg_catalog', 'information_schema')
          AND schemaname NOT LIKE 'pg_temp_%'
          AND schemaname NOT LIKE 'pg_toast_temp_%'
        ORDER BY schemaname, tablename
    LOOP
        EXECUTE format('SELECT count(*)::bigint FROM %I.%I', relation.schemaname, relation.tablename)
            INTO exact_count;
        INSERT INTO exact_table_counts(table_name, row_count)
        VALUES (relation.schemaname || '.' || relation.tablename, exact_count);
    END LOOP;
END
$counting$;
COPY (SELECT table_name || '|' || row_count FROM exact_table_counts ORDER BY table_name) TO STDOUT;
'@ | Set-Content -LiteralPath $countQueryPath -Encoding utf8NoBOM

$linuxWorkspace = Convert-ToWslPath $workspace
$linuxDump = Convert-ToWslPath $dumpPath
$linuxStorage = Convert-ToWslPath $storagePath
$linuxRestoreFiles = Convert-ToWslPath $restoreFilesRoot
$databaseStopwatch = [Diagnostics.Stopwatch]::StartNew()

try {
    $serverIdentity = (& wsl -d Ubuntu -u root -- sudo -u postgres /usr/bin/psql -At -d postgres -c "SHOW port; SELECT count(*) FROM pg_database WHERE datname='$SourceDatabase';" | Out-String).Trim()
    Assert-LastCommand 'The guarded PostgreSQL instance could not be identified.'
    if ($serverIdentity -notmatch '^54320\s+1$') {
        throw 'The source is not the guarded local PostgreSQL instance on port 54320.'
    }

    $sourceStorageInventory = Get-StorageInventory $workspace
    $sourceCounts = Get-ExactTableCounts $sourceUrl $countQueryPath

    & wsl -d Ubuntu -- /usr/bin/pg_dump --format=custom --compress=9 --no-owner --no-privileges --file=$linuxDump $sourceUrl
    Assert-LastCommand 'The PostgreSQL custom-format backup failed.'
    if (-not (Test-Path -LiteralPath $dumpPath) -or (Get-Item -LiteralPath $dumpPath).Length -eq 0) {
        throw 'The PostgreSQL backup is empty.'
    }

    & wsl -d Ubuntu -- /usr/bin/tar --create --gzip --file=$linuxStorage --directory=$linuxWorkspace storage/app/v3-private storage/app/research
    Assert-LastCommand 'The private storage archive failed.'

    & wsl -d Ubuntu -u root -- sudo -u postgres /usr/bin/createdb --owner=lms $restoreDatabase
    Assert-LastCommand 'The isolated restore-check database could not be created.'
    $restoreCreated = $true

    & wsl -d Ubuntu -- /usr/bin/pg_restore --exit-on-error --no-owner --no-privileges --dbname=$restoreUrl $linuxDump
    Assert-LastCommand 'The PostgreSQL backup could not be restored.'

    & wsl -d Ubuntu -- /usr/bin/tar --extract --gzip --file=$linuxStorage --directory=$linuxRestoreFiles
    Assert-LastCommand 'The private storage archive could not be restored.'

    $restoredCounts = Get-ExactTableCounts $restoreUrl $countQueryPath
    $restoredStorageInventory = Get-StorageInventory $restoreFilesRoot
    $sourceCountsJson = $sourceCounts | ConvertTo-Json -Compress
    $restoredCountsJson = $restoredCounts | ConvertTo-Json -Compress
    $sourceStorageJson = Convert-InventoryToCanonicalJson $sourceStorageInventory
    $restoredStorageJson = Convert-InventoryToCanonicalJson $restoredStorageInventory
    $sourceCountsJson | Set-Content -LiteralPath (Join-Path $metadataRoot 'source-table-counts.json') -Encoding utf8NoBOM
    $restoredCountsJson | Set-Content -LiteralPath (Join-Path $metadataRoot 'restored-table-counts.json') -Encoding utf8NoBOM
    $sourceStorageJson | Set-Content -LiteralPath (Join-Path $metadataRoot 'source-private-files.json') -Encoding utf8NoBOM
    $restoredStorageJson | Set-Content -LiteralPath (Join-Path $metadataRoot 'restored-private-files.json') -Encoding utf8NoBOM
    if ($sourceCountsJson -cne $restoredCountsJson) { throw 'The restored PostgreSQL table counts differ from the source.' }
    if ($sourceStorageJson -cne $restoredStorageJson) { throw 'The restored private files differ from the source.' }

    $migrationVersion = (& wsl -d Ubuntu -- /usr/bin/psql $restoreUrl -XqAt -c 'SELECT max(version_id) FROM goose_db_version WHERE is_applied' | Out-String).Trim()
    Assert-LastCommand 'The restored migration version could not be read.'
    $integrity = (& wsl -d Ubuntu -- /usr/bin/psql $restoreUrl -XqAt -c "SELECT (SELECT count(*) FROM pg_constraint WHERE contype='f' AND NOT convalidated)::text||'|'||(SELECT count(*) FROM (SELECT transaction_id FROM commerce.ledger_entries GROUP BY transaction_id HAVING sum(CASE WHEN side='debit' THEN amount_minor ELSE 0 END)<>sum(CASE WHEN side='credit' THEN amount_minor ELSE 0 END)) imbalance)::text||'|'||(SELECT count(*) FROM commerce.tax_documents WHERE length(content_sha256)<>64)::text;" | Out-String).Trim()
    Assert-LastCommand 'The restored integrity checks could not be executed.'
    if ($migrationVersion -ne '78' -or $integrity -ne '0|0|0') {
        throw "Restored integrity failed: migration=$migrationVersion integrity=$integrity"
    }

    $databaseStopwatch.Stop()
    [int64]$privateFileBytes = 0
    foreach ($privateFile in @($sourceStorageInventory)) {
        $privateFileBytes += [int64]$privateFile['bytes']
    }
    $report = [ordered]@{
        schema_version = 1
        generated_at = [DateTime]::UtcNow.ToString('o')
        status = 'PASS'
        scope = 'local-disaster-recovery-proof'
        source_database = $SourceDatabase
        restore_database = $restoreDatabase
        migration_version = [int]$migrationVersion
        elapsed_seconds = [Math]::Round($databaseStopwatch.Elapsed.TotalSeconds, 3)
        backup = [ordered]@{
            root = $exerciseRoot
            encrypted = $false
            production_eligible = $false
            database_bytes = [int64](Get-Item -LiteralPath $dumpPath).Length
            database_sha256 = (Get-FileHash -LiteralPath $dumpPath -Algorithm SHA256).Hash.ToLowerInvariant()
            storage_bytes = [int64](Get-Item -LiteralPath $storagePath).Length
            storage_sha256 = (Get-FileHash -LiteralPath $storagePath -Algorithm SHA256).Hash.ToLowerInvariant()
        }
        verification = [ordered]@{
            exact_table_counts_match = $true
            table_count = $sourceCounts.Count
            private_file_inventory_match = $true
            private_file_count = @($sourceStorageInventory).Count
            private_file_bytes = $privateFileBytes
            unvalidated_foreign_keys = 0
            unbalanced_ledger_transactions = 0
            invalid_tax_document_hashes = 0
        }
    }
    $destination = Join-Path $workspace $ReportPath
    $report | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $destination -Encoding utf8NoBOM
    [ordered]@{
        report = $destination
        sha256 = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
        backup_root = $exerciseRoot
        tables = $sourceCounts.Count
        private_files = @($sourceStorageInventory).Count
        elapsed_seconds = $report.elapsed_seconds
    } | ConvertTo-Json
}
finally {
    if ($restoreCreated -and $restoreDatabase -match '^lms_v3_restore_check_[0-9]{14}$') {
        & wsl -d Ubuntu -u root -- sudo -u postgres /usr/bin/dropdb --if-exists --force $restoreDatabase
        if ($LASTEXITCODE -ne 0) {
            Write-Warning "The isolated restore-check database $restoreDatabase could not be removed."
        }
    }
}
