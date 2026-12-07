<?php

namespace App\Http\Middleware;

use Closure;
use Illuminate\Http\Request;

/**
 * Compatibility middleware for the free educational edition.
 *
 * The commercial license gate was intentionally removed. The class remains
 * because the protected legacy HTTP kernel still references its name.
 */
class LicenseCheck
{
    public function handle(Request $request, Closure $next)
    {
        return $next($request);
    }
}
