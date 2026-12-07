<?php

declare(strict_types=1);

use Illuminate\Contracts\Console\Kernel;
use Illuminate\Support\Facades\DB;

if (PHP_SAPI !== 'cli') {
    fwrite(STDERR, "This diagnostic can only run from the command line.\n");
    exit(2);
}

require dirname(__DIR__, 2) . '/vendor/autoload.php';
$app = require dirname(__DIR__, 2) . '/bootstrap/app.php';
$app->make(Kernel::class)->bootstrap();

$variables = ['log_bin', 'binlog_format', 'binlog_row_image', 'server_id', 'datadir', 'ssl_ca', 'ssl_cert', 'version'];
$result = [];
foreach ($variables as $variable) {
    // The variable names come exclusively from the fixed allowlist above;
    // MySQL does not accept a prepared placeholder in this SHOW statement.
    $rows = DB::select("SHOW VARIABLES LIKE '{$variable}'");
    $result[$variable] = $rows === [] ? null : $rows[0]->Value;
}

$ready = ($result['log_bin'] ?? null) === 'ON'
    && ($result['binlog_format'] ?? null) === 'ROW'
    && ($result['binlog_row_image'] ?? null) === 'FULL'
    && (int) ($result['server_id'] ?? 0) > 0;

$status = DB::select('SHOW BINARY LOG STATUS');
$positionAvailable = $status !== []
    && isset($status[0]->File, $status[0]->Position);
$grants = array_map(
    static fn (object $row): string => (string) array_values((array) $row)[0],
    DB::select('SHOW GRANTS FOR CURRENT_USER')
);
$replicationAccess = collect($grants)->contains(
    static fn (string $grant): bool => str_contains($grant, 'ALL PRIVILEGES')
        || str_contains($grant, 'REPLICATION SLAVE')
        || str_contains($grant, 'REPLICATION CLIENT')
);
$ready = $ready && $positionAvailable && $replicationAccess;

fwrite(STDOUT, json_encode([
    'ready_for_row_delta_capture' => $ready,
    'variables' => $result,
    'position_available' => $positionAvailable,
    'replication_access' => $replicationAccess,
], JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES) . PHP_EOL);

exit($ready ? 0 : 1);
