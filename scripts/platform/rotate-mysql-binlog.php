<?php

declare(strict_types=1);

use Illuminate\Contracts\Console\Kernel;
use Illuminate\Support\Facades\DB;

if (PHP_SAPI !== 'cli') {
    fwrite(STDERR, "This operation can only run from the command line.\n");
    exit(2);
}

require dirname(__DIR__, 2) . '/vendor/autoload.php';
$app = require dirname(__DIR__, 2) . '/bootstrap/app.php';
$app->make(Kernel::class)->bootstrap();

$before = DB::selectOne('SHOW BINARY LOG STATUS');
if ($before === null || !isset($before->File, $before->Position)) {
    throw new RuntimeException('The current MySQL binary log position is unavailable.');
}

DB::unprepared('FLUSH BINARY LOGS');

$after = DB::selectOne('SHOW BINARY LOG STATUS');
if ($after === null || !isset($after->File, $after->Position)) {
    throw new RuntimeException('The rotated MySQL binary log position is unavailable.');
}
if ((string) $before->File === (string) $after->File) {
    throw new RuntimeException('MySQL did not create a new binary log file.');
}

fwrite(STDOUT, json_encode([
    'status' => 'rotated',
    'before' => [
        'file' => (string) $before->File,
        'position' => (int) $before->Position,
    ],
    'after' => [
        'file' => (string) $after->File,
        'position' => (int) $after->Position,
    ],
], JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_THROW_ON_ERROR) . PHP_EOL);

