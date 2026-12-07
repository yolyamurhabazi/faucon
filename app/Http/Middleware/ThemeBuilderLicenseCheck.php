<?php

namespace App\Http\Middleware;

use Closure;
use Illuminate\Http\Request;

/** Compatibility bridge: Theme Builder is available in the educational edition. */
class ThemeBuilderLicenseCheck
{
    public function handle(Request $request, Closure $next)
    {
        return $next($request);
    }
}
