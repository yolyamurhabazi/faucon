param(
    [string]$Catalog = 'docs/migration-v3/data-catalog.mysql.json',
    [int]$ExpectedTables = 414
)

$ErrorActionPreference = 'Stop'
$workspaceRoot = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$catalogPath = if ([System.IO.Path]::IsPathRooted($Catalog)) {
    (Resolve-Path -LiteralPath $Catalog).Path
}
else {
    (Resolve-Path -LiteralPath (Join-Path $workspaceRoot $Catalog)).Path
}

$payload = Get-Content -LiteralPath $catalogPath -Raw | ConvertFrom-Json -Depth 100
$failures = [System.Collections.Generic.List[string]]::new()
$allowedDispositions = @('migrated', 'transform', 'archive', 'rebuild')
$allowedKeyStrategies = @('preserve_public_uuid_and_legacy_map', 'legacy_key_to_uuid_map', 'preserve_legacy_key', 'regenerate')
$tables = @($payload.tables)
$tableNames = @($tables | ForEach-Object { [string]$_.table })

if ([int]$payload.schema_version -ne 1) { $failures.Add('Unsupported catalogue schema version.') }
if ([string]$payload.source -cne 'laravel-mysql') { $failures.Add('Unexpected catalogue source.') }
if (-not [bool]$payload.exact_counts) { $failures.Add('The validation gate requires exact row counts.') }
if ([int]$payload.table_count -ne $ExpectedTables) { $failures.Add("Expected $ExpectedTables tables, catalogue declares $($payload.table_count).") }
if ($tables.Count -ne $ExpectedTables) { $failures.Add("Expected $ExpectedTables table entries, received $($tables.Count).") }
if (@($tableNames | Sort-Object -Unique).Count -ne $tableNames.Count) { $failures.Add('Duplicate table names found.') }

foreach ($table in $tables) {
    $name = [string]$table.table
    if ([string]::IsNullOrWhiteSpace($name)) { $failures.Add('A table has no name.'); continue }
    if ($table.disposition -notin $allowedDispositions) { $failures.Add("$name has unsupported disposition '$($table.disposition)'.") }
    if ($table.key_strategy -notin $allowedKeyStrategies) { $failures.Add("$name has unsupported key strategy '$($table.key_strategy)'.") }
    if ([string]::IsNullOrWhiteSpace([string]$table.target_schema)) { $failures.Add("$name has no target schema.") }
    if ([int]$table.row_count -lt 0) { $failures.Add("$name has a negative row count.") }

    $columnNames = @($table.columns | ForEach-Object { [string]$_.name })
    if (@($columnNames | Sort-Object -Unique).Count -ne $columnNames.Count) { $failures.Add("$name has duplicate column names.") }
    foreach ($foreignKey in @($table.foreign_keys)) {
        if ($foreignKey.column -notin $columnNames) { $failures.Add("$name foreign key '$($foreignKey.name)' uses a missing source column.") }
        if ($foreignKey.references_table -notin $tableNames) { $failures.Add("$name references missing table '$($foreignKey.references_table)'.") }
    }
    foreach ($dependency in @($table.depends_on)) {
        if ($dependency -notin $tableNames) { $failures.Add("$name declares missing dependency '$dependency'.") }
    }
    if ('authentication_secret' -in @($table.risks) -and $table.disposition -eq 'migrated') {
        $failures.Add("$name contains authentication secrets but is marked for direct migration.")
    }
}

foreach ($requiredConvention in @('timestamps', 'booleans', 'json', 'money', 'public_identifiers', 'legacy_identifiers', 'text', 'deltas')) {
    if ([string]::IsNullOrWhiteSpace([string]$payload.conventions.$requiredConvention)) {
        $failures.Add("Missing migration convention '$requiredConvention'.")
    }
}

if ($failures.Count -gt 0) {
    $failures | ForEach-Object { Write-Error $_ }
    throw "Data catalogue validation failed with $($failures.Count) error(s)."
}

[pscustomobject]@{
    Status = 'PASS'
    Catalog = $catalogPath
    Tables = $tables.Count
    Rows = ($tables | Measure-Object -Property row_count -Sum).Sum
    ForeignKeys = (@($tables | ForEach-Object { @($_.foreign_keys).Count }) | Measure-Object -Sum).Sum
    HighRiskTables = @($tables | Where-Object { @($_.risks).Count -gt 0 }).Count
    ReviewTables = @($tables | Where-Object disposition -eq 'review').Count
}
