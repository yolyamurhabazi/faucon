<?php

declare(strict_types=1);

use Illuminate\Contracts\Console\Kernel;
use Illuminate\Support\Facades\DB;

if (PHP_SAPI !== 'cli') {
    fwrite(STDERR, "This probe can only run from the command line.\n");
    exit(2);
}

require dirname(__DIR__, 2) . '/vendor/autoload.php';
$app = require dirname(__DIR__, 2) . '/bootstrap/app.php';
$app->make(Kernel::class)->bootstrap();

$row = DB::table('settings')->orderBy('id')->first(['id', 'updated_at']);
if ($row === null) {
    throw new RuntimeException('No settings row is available for the CDC probe.');
}

$original = $row->updated_at === null ? null : (int) $row->updated_at;
$probe = $original === null ? time() : $original + 1;
if ($probe === $original) {
    $probe++;
}

$first = DB::table('settings')->where('id', $row->id)->update(['updated_at' => $probe]);
if ($first !== 1) {
    throw new RuntimeException('The CDC probe update did not affect exactly one row.');
}
usleep(250000);
$second = DB::table('settings')->where('id', $row->id)->update(['updated_at' => $original]);
if ($second !== 1) {
    throw new RuntimeException('The CDC probe restoration did not affect exactly one row.');
}

$restored = DB::table('settings')->where('id', $row->id)->value('updated_at');
$restored = $restored === null ? null : (int) $restored;
if ($restored !== $original) {
    throw new RuntimeException('The CDC probe failed to restore the source row.');
}

fwrite(STDOUT, json_encode([
    'status' => 'restored',
    'table' => 'settings',
    'source_key' => ['id' => (int) $row->id],
    'committed_changes' => 2,
], JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_THROW_ON_ERROR) . PHP_EOL);
