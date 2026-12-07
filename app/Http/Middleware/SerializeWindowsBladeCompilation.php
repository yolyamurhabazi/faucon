<?php

namespace App\Http\Middleware;

use Closure;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\File;

class SerializeWindowsBladeCompilation
{
    public function handle(Request $request, Closure $next)
    {
        if (DIRECTORY_SEPARATOR !== '\\') {
            return $next($request);
        }

        $compiledPath = config('view.compiled');
        if (!is_string($compiledPath) || $compiledPath === '') {
            return $next($request);
        }

        File::ensureDirectoryExists($compiledPath);

        $routeKey = hash('xxh128', strtoupper($request->method()) . ':' . $request->path());
        $marker = $compiledPath . DIRECTORY_SEPARATOR . ".windows-route-{$routeKey}.ready";

        if (is_file($marker)) {
            return $next($request);
        }

        $lock = fopen(storage_path('framework/.windows-blade-compilation.lock'), 'c+');
        if ($lock === false) {
            return $next($request);
        }

        try {
            if (!flock($lock, LOCK_EX)) {
                return $next($request);
            }

            clearstatcache(true, $marker);
            if (is_file($marker)) {
                return $next($request);
            }

            foreach (File::glob($compiledPath . DIRECTORY_SEPARATOR . '*.tmp') ?: [] as $temporaryView) {
                @unlink($temporaryView);
            }

            // Keep the cross-process lock until Blade has fully rendered the
            // response. Laravel's inline components instantiate Filesystem
            // directly, bypassing the container-level Windows fallback.
            $response = $next($request);
            File::put($marker, (string) now()->timestamp);

            return $response;
        } finally {
            @flock($lock, LOCK_UN);
            fclose($lock);
        }
    }
}
