param(
    [Parameter(Mandatory = $true)]
    [string]$ExportDirectory,
    [string]$Catalog = 'docs/migration-v3/data-catalog.mysql.json'
)

$ErrorActionPreference = 'Stop'
$workspaceRoot = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$exportRoot = (Resolve-Path -LiteralPath $ExportDirectory).Path
$catalogPath = if ([System.IO.Path]::IsPathRooted($Catalog)) {
    (Resolve-Path -LiteralPath $Catalog).Path
} else {
    (Resolve-Path -LiteralPath (Join-Path $workspaceRoot $Catalog)).Path
}
$manifestPath = Join-Path $exportRoot 'manifest.json'
$manifest = Get-Content -LiteralPath $manifestPath -Raw | ConvertFrom-Json -Depth 100
$catalogue = Get-Content -LiteralPath $catalogPath -Raw | ConvertFrom-Json -Depth 100
$failures = [System.Collections.Generic.List[string]]::new()
$expectedTables = @($catalogue.tables | Where-Object disposition -ne 'rebuild')

$schemaVersion = [int]$manifest.schema_version
$source = [string]$manifest.source
if ($schemaVersion -eq 2 -and $source -eq 'laravel-mysql') {
    if (-not $manifest.source_position -or [string]::IsNullOrWhiteSpace([string]$manifest.source_position.file) -or [int64]$manifest.source_position.position -lt 4) {
        $failures.Add('Raw schema-v2 snapshot has no valid MySQL binlog position.')
    }
} elseif ($schemaVersion -eq 3 -and $source -eq 'laravel-mysql-sanitized') {
    if ($manifest.source_position) {
        $failures.Add('Sanitized snapshot must not contain a live MySQL binlog position.')
    }
    if (-not $manifest.anonymization -or [string]::IsNullOrWhiteSpace([string]$manifest.anonymization.policy_version) -or [int64]$manifest.anonymization.sanitized_fields -lt 1) {
        $failures.Add('Sanitized snapshot has no valid anonymization attestation.')
    }
} else {
    $failures.Add("Unsupported manifest source/schema pair '$source/$schemaVersion'.")
}

if ([string]$manifest.catalog_sha256 -cne (Get-FileHash -LiteralPath $catalogPath -Algorithm SHA256).Hash.ToLowerInvariant()) {
    $failures.Add('Catalogue checksum mismatch.')
}
if ([int]$manifest.table_count -ne $expectedTables.Count) {
    $failures.Add("Expected $($expectedTables.Count) tables, manifest has $($manifest.table_count).")
}

$verifiedRows = 0
$verifiedBatches = 0
foreach ($table in @($manifest.tables)) {
    $expected = @($expectedTables | Where-Object table -eq $table.table) | Select-Object -First 1
    if (-not $expected) {
        $failures.Add("Unexpected table '$($table.table)' in export.")
        continue
    }
    if ([int]$table.rows -ne [int]$expected.row_count) {
        $failures.Add("$($table.table) expected $($expected.row_count) rows, manifest has $($table.rows).")
    }
    $tableRows = 0
    foreach ($batch in @($table.batches)) {
        $relative = ([string]$batch.file).Replace('/', [System.IO.Path]::DirectorySeparatorChar)
        $batchPath = (Resolve-Path -LiteralPath (Join-Path $exportRoot $relative)).Path
        if (-not $batchPath.StartsWith($exportRoot + [System.IO.Path]::DirectorySeparatorChar, [StringComparison]::OrdinalIgnoreCase)) {
            $failures.Add("Unsafe batch path '$relative'.")
            continue
        }
        $hash = (Get-FileHash -LiteralPath $batchPath -Algorithm SHA256).Hash.ToLowerInvariant()
        if ($hash -cne [string]$batch.sha256) {
            $failures.Add("Checksum mismatch for '$relative'.")
        }
        $lineCount = [int](Get-Content -LiteralPath $batchPath | Measure-Object -Line).Lines
        if ($lineCount -ne [int]$batch.rows) {
            $failures.Add("$relative expected $($batch.rows) lines, received $lineCount.")
        }
        $tableRows += $lineCount
        $verifiedBatches++
    }
    if ($tableRows -ne [int]$table.rows) {
        $failures.Add("$($table.table) batch rows total $tableRows instead of $($table.rows).")
    }
    $verifiedRows += $tableRows
}

if ($verifiedRows -ne [int]$manifest.row_count) {
    $failures.Add("Manifest total is $($manifest.row_count), verified total is $verifiedRows.")
}
if ($failures.Count -gt 0) {
    $failures | ForEach-Object { Write-Error $_ }
    throw "Batch export verification failed with $($failures.Count) error(s)."
}

[pscustomobject]@{
    Status = 'PASS'
    Export = $exportRoot
    Tables = @($manifest.tables).Count
    Batches = $verifiedBatches
    Rows = $verifiedRows
    ManifestSha256 = (Get-FileHash -LiteralPath $manifestPath -Algorithm SHA256).Hash.ToLowerInvariant()
}
