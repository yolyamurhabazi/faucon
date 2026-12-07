<?php

declare(strict_types=1);

use Illuminate\Contracts\Console\Kernel;
use Illuminate\Support\Facades\DB;

if (PHP_SAPI !== 'cli') {
    fwrite(STDERR, "This exporter can only run from the command line.\n");
    exit(2);
}

require dirname(__DIR__, 2) . '/vendor/autoload.php';
$app = require dirname(__DIR__, 2) . '/bootstrap/app.php';
$app->make(Kernel::class)->bootstrap();

$options = getopt('', ['output:', 'catalog::', 'batch-size::', 'domain::']);
$output = isset($options['output']) ? rtrim((string) $options['output'], '/\\') : '';
if ($output === '') {
    fwrite(STDERR, "--output is required and must point outside the public Web directory.\n");
    exit(2);
}

$root = dirname(__DIR__, 2);
$catalogPath = (string) ($options['catalog'] ?? $root . '/docs/migration-v3/data-catalog.mysql.json');
$batchSize = max(100, min(10000, (int) ($options['batch-size'] ?? 1000)));
$domainFilter = trim((string) ($options['domain'] ?? ''));
$catalog = json_decode((string) file_get_contents($catalogPath), true, 512, JSON_THROW_ON_ERROR);
$tables = array_values(array_filter(
    $catalog['tables'],
    static fn (array $table): bool => $table['disposition'] !== 'rebuild'
        && ($domainFilter === '' || $table['domain'] === $domainFilter)
));

$publicPath = realpath($root . '/public');
$resolvedParent = realpath(dirname($output));
if ($resolvedParent === false) {
    throw new RuntimeException('The parent output directory must already exist.');
}
$normalizedOutput = str_replace('\\', '/', $resolvedParent . DIRECTORY_SEPARATOR . basename($output));
if ($publicPath !== false && str_starts_with(strtolower($normalizedOutput), strtolower(str_replace('\\', '/', $publicPath)) . '/')) {
    throw new RuntimeException('Migration exports may not be written under public/.');
}
if (file_exists($output)) {
    throw new RuntimeException("Output directory already exists: {$output}");
}

$temporary = $output . '.tmp-' . bin2hex(random_bytes(6));
if (!mkdir($temporary, 0700, true) && !is_dir($temporary)) {
    throw new RuntimeException("Unable to create {$temporary}");
}

$manifest = [
    'schema_version' => 2,
    'source' => 'laravel-mysql',
    'database' => DB::connection()->getDatabaseName(),
    'generated_at' => gmdate(DATE_ATOM),
    'catalog_sha256' => hash_file('sha256', $catalogPath),
    'batch_size' => $batchSize,
    'domain_filter' => $domainFilter ?: null,
    'source_position' => null,
    'tables' => [],
];

$lockConnectionName = 'migration_snapshot_lock';
$lockConnection = null;
$lockHeld = false;
try {
    config(["database.connections.{$lockConnectionName}" => DB::connection()->getConfig()]);
    $lockConnection = DB::connection($lockConnectionName);
    $lockConnection->unprepared('FLUSH TABLES WITH READ LOCK');
    $lockHeld = true;

    DB::statement("SET time_zone = '+00:00'");
    DB::statement('SET SESSION TRANSACTION ISOLATION LEVEL REPEATABLE READ');
    DB::beginTransaction();
    $status = $lockConnection->selectOne('SHOW BINARY LOG STATUS');
    if ($status === null || !isset($status->File, $status->Position)) {
        throw new RuntimeException('MySQL binary log position is unavailable.');
    }
    $manifest['source_position'] = [
        'type' => 'mysql-binlog',
        'file' => (string) $status->File,
        'position' => (int) $status->Position,
        'executed_gtid_set' => isset($status->Executed_Gtid_Set)
            ? (string) $status->Executed_Gtid_Set
            : null,
    ];
    $lockConnection->unprepared('UNLOCK TABLES');
    $lockHeld = false;
    DB::purge($lockConnectionName);
    $lockConnection = null;

    foreach ($tables as $definition) {
        $table = $definition['table'];
        $expectedRows = (int) $definition['row_count'];
        $orderColumns = stableOrderColumns($definition);
        $tableDirectory = $temporary . DIRECTORY_SEPARATOR . $definition['domain'] . DIRECTORY_SEPARATOR . $table;
        if (!mkdir($tableDirectory, 0700, true) && !is_dir($tableDirectory)) {
            throw new RuntimeException("Unable to create {$tableDirectory}");
        }

        $batches = [];
        $exportedRows = 0;
        for ($offset = 0, $batch = 1; $offset < $expectedRows; $offset += $batchSize, $batch++) {
            $query = DB::table($table);
            foreach ($orderColumns as $column) {
                $query->orderBy($column);
            }
            $rows = $query->offset($offset)->limit($batchSize)->get();
            if ($rows->isEmpty()) {
                break;
            }

            $filename = sprintf('%06d.ndjson', $batch);
            $path = $tableDirectory . DIRECTORY_SEPARATOR . $filename;
            $handle = fopen($path, 'xb');
            if ($handle === false) {
                throw new RuntimeException("Unable to create {$path}");
            }
            try {
                foreach ($rows as $row) {
                    $encoded = json_encode(normalizeRow((array) $row), JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE | JSON_THROW_ON_ERROR);
                    if (fwrite($handle, $encoded . PHP_EOL) === false) {
                        throw new RuntimeException("Unable to write {$path}");
                    }
                    $exportedRows++;
                }
            } finally {
                fclose($handle);
            }
            @chmod($path, 0600);
            $batches[] = [
                'file' => str_replace('\\', '/', $definition['domain'] . '/' . $table . '/' . $filename),
                'rows' => $rows->count(),
                'sha256' => hash_file('sha256', $path),
            ];
        }

        if ($exportedRows !== $expectedRows) {
            throw new RuntimeException("Row reconciliation failed for {$table}: expected {$expectedRows}, exported {$exportedRows}");
        }
        $manifest['tables'][] = [
            'table' => $table,
            'domain' => $definition['domain'],
            'disposition' => $definition['disposition'],
            'target_schema' => $definition['target_schema'],
            'key_strategy' => $definition['key_strategy'],
            'rows' => $exportedRows,
            'order_by' => $orderColumns,
            'batches' => $batches,
        ];
    }

    DB::commit();
    $manifest['table_count'] = count($manifest['tables']);
    $manifest['row_count'] = array_sum(array_column($manifest['tables'], 'rows'));
    $manifestPath = $temporary . DIRECTORY_SEPARATOR . 'manifest.json';
    file_put_contents($manifestPath, json_encode($manifest, JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE | JSON_THROW_ON_ERROR) . PHP_EOL, LOCK_EX);
    @chmod($manifestPath, 0600);

    if (!rename($temporary, $output)) {
        throw new RuntimeException("Unable to publish {$output}");
    }
} catch (Throwable $exception) {
    if ($lockHeld && $lockConnection !== null) {
        try {
            $lockConnection->unprepared('UNLOCK TABLES');
        } catch (Throwable) {
            // Preserve the original export exception.
        }
        DB::purge($lockConnectionName);
    }
    if (DB::transactionLevel() > 0) {
        DB::rollBack();
    }
    removeTree($temporary);
    throw $exception;
}

fwrite(STDOUT, json_encode([
    'output' => realpath($output) ?: $output,
    'tables' => $manifest['table_count'],
    'rows' => $manifest['row_count'],
    'manifest_sha256' => hash_file('sha256', $output . DIRECTORY_SEPARATOR . 'manifest.json'),
], JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_THROW_ON_ERROR) . PHP_EOL);

function stableOrderColumns(array $definition): array
{
    foreach ($definition['indexes'] as $index) {
        if ($index['name'] === 'PRIMARY' && count($index['columns']) > 0) {
            return $index['columns'];
        }
    }
    foreach ($definition['indexes'] as $index) {
        if ($index['unique'] && count($index['columns']) > 0) {
            return $index['columns'];
        }
    }
    return [];
}

function normalizeRow(array $row): array
{
    foreach ($row as $column => $value) {
        if (is_string($value) && preg_match('//u', $value) !== 1) {
            $row[$column] = ['$binary_base64' => base64_encode($value)];
        }
    }
    return $row;
}

function removeTree(string $directory): void
{
    if (!is_dir($directory)) {
        return;
    }
    $iterator = new RecursiveIteratorIterator(
        new RecursiveDirectoryIterator($directory, FilesystemIterator::SKIP_DOTS),
        RecursiveIteratorIterator::CHILD_FIRST
    );
    foreach ($iterator as $item) {
        $item->isDir() ? rmdir($item->getPathname()) : unlink($item->getPathname());
    }
    rmdir($directory);
}
