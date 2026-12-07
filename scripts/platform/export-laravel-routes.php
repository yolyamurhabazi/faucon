<?php

declare(strict_types=1);

$workspace = dirname(__DIR__, 2);
putenv('LMS_ROUTE_INVENTORY=1');
$_ENV['LMS_ROUTE_INVENTORY'] = '1';
$_SERVER['LMS_ROUTE_INVENTORY'] = '1';

require $workspace . '/vendor/autoload.php';
$application = require $workspace . '/bootstrap/app.php';
$kernel = $application->make(Illuminate\Contracts\Console\Kernel::class);
$kernel->bootstrap();

$routes = [];
foreach ($application['router']->getRoutes() as $route) {
    $routes[] = [
        'method' => implode('|', $route->methods()),
        'uri' => $route->uri(),
        'action' => $route->getActionName(),
    ];
}

echo json_encode($routes, JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES);
