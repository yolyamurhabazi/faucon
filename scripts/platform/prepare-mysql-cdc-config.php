<?php

declare(strict_types=1);

use Illuminate\Contracts\Console\Kernel;
use Illuminate\Support\Facades\DB;

if (PHP_SAPI !== 'cli') {
    fwrite(STDERR, "This command can only run from the command line.\n");
    exit(2);
}

require dirname(__DIR__, 2) . '/vendor/autoload.php';
$app = require dirname(__DIR__, 2) . '/bootstrap/app.php';
$app->make(Kernel::class)->bootstrap();

$options = getopt('', ['output:', 'server-id::', 'source-host::', 'account-host::', 'rotate']);
$output = isset($options['output']) ? (string) $options['output'] : '';
if ($output === '') {
    fwrite(STDERR, "--output is required and must point outside the public Web directory.\n");
    exit(2);
}

$root = dirname(__DIR__, 2);
$public = realpath($root . '/public');
$parent = realpath(dirname($output));
if ($parent === false) {
    throw new RuntimeException('The parent output directory must already exist.');
}
$resolved = str_replace('\\', '/', $parent . DIRECTORY_SEPARATOR . basename($output));
if ($public !== false && str_starts_with(strtolower($resolved), strtolower(str_replace('\\', '/', $public)) . '/')) {
    throw new RuntimeException('CDC credentials may not be written under public/.');
}

$connection = config('database.connections.mysql');
$serverId = max(2, (int) ($options['server-id'] ?? 706021));
$sourceHost = trim((string) ($options['source-host'] ?? ($connection['host'] ?? '127.0.0.1')));
$accountHost = trim((string) ($options['account-host'] ?? 'localhost'));
if ($sourceHost === '' || $accountHost === '' || preg_match('/^[a-zA-Z0-9._:%-]+$/', $accountHost) !== 1) {
    throw new RuntimeException('Invalid CDC source or account host.');
}
$cdcUsername = 'lms_cdc';
$cdcPassword = rtrim(strtr(base64_encode(random_bytes(36)), '+/', '-_'), '=');
$quotedPassword = DB::connection()->getPdo()->quote($cdcPassword);
DB::unprepared("CREATE USER IF NOT EXISTS '{$cdcUsername}'@'{$accountHost}' IDENTIFIED BY {$quotedPassword}");
DB::unprepared("ALTER USER '{$cdcUsername}'@'{$accountHost}' IDENTIFIED BY {$quotedPassword}");
DB::unprepared("GRANT REPLICATION SLAVE, REPLICATION CLIENT ON *.* TO '{$cdcUsername}'@'{$accountHost}'");
if ($accountHost !== 'localhost') {
    DB::unprepared("DROP USER IF EXISTS '{$cdcUsername}'@'localhost'");
}

$configuration = [
    'schema_version' => 1,
    'host' => $sourceHost,
    'port' => (int) ($connection['port'] ?? 3306),
    'database' => (string) ($connection['database'] ?? ''),
    'username' => $cdcUsername,
    'password' => $cdcPassword,
    'server_id' => $serverId,
];
if ($configuration['database'] === '') {
    throw new RuntimeException('The Laravel MySQL connection is incomplete.');
}

$temporary = $resolved . '.tmp-' . bin2hex(random_bytes(6));
$encoded = json_encode($configuration, JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_THROW_ON_ERROR) . PHP_EOL;
if (file_put_contents($temporary, $encoded, LOCK_EX) === false) {
    throw new RuntimeException("Unable to create {$temporary}");
}
@chmod($temporary, 0600);
if (file_exists($resolved)) {
    if (!array_key_exists('rotate', $options)) {
        @unlink($temporary);
        throw new RuntimeException('CDC configuration already exists; pass --rotate to replace its secret.');
    }
    if (!unlink($resolved)) {
        @unlink($temporary);
        throw new RuntimeException("Unable to rotate {$resolved}");
    }
}
if (!rename($temporary, $resolved)) {
    @unlink($temporary);
    throw new RuntimeException("Unable to publish {$resolved}");
}

fwrite(STDOUT, json_encode([
    'status' => 'ready',
    'output' => realpath($resolved) ?: $resolved,
    'server_id' => $serverId,
], JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_THROW_ON_ERROR) . PHP_EOL);
