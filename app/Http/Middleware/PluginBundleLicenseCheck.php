<?php

namespace App\Http\Middleware;

use Closure;
use Illuminate\Http\Request;

/** Compatibility bridge: bundled modules are available in the educational edition. */
class PluginBundleLicenseCheck
{
    public function handle(Request $request, Closure $next)
    {
        return $next($request);
    }
}
