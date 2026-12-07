<?php

declare(strict_types=1);

use Illuminate\Contracts\Console\Kernel;
use Illuminate\Support\Facades\DB;

require dirname(__DIR__, 2) . '/vendor/autoload.php';
$app = require dirname(__DIR__, 2) . '/bootstrap/app.php';
$app->make(Kernel::class)->bootstrap();

$users = DB::select(<<<'SQL'
SELECT User AS user_name, Host AS host_name, plugin, account_locked,
       password_expired
FROM mysql.user
WHERE User = 'lms_cdc'
ORDER BY Host
SQL);

$grants = [];
foreach ($users as $user) {
    $host = str_replace("'", "''", (string) $user->host_name);
    foreach (DB::select("SHOW GRANTS FOR 'lms_cdc'@'{$host}'") as $grant) {
        $text = (string) array_values((array) $grant)[0];
        $grants[] = [
            'host' => (string) $user->host_name,
            'replication_slave' => str_contains($text, 'REPLICATION SLAVE') || str_contains($text, 'ALL PRIVILEGES'),
            'replication_client' => str_contains($text, 'REPLICATION CLIENT') || str_contains($text, 'ALL PRIVILEGES'),
        ];
    }
}

fwrite(STDOUT, json_encode([
    'users' => $users,
    'grants' => $grants,
], JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_THROW_ON_ERROR) . PHP_EOL);
