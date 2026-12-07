<?php

namespace App\Http\Middleware;

use Closure;
use Illuminate\Http\Request;

/** Compatibility bridge: Mobile App routes no longer require a product license. */
class MobileAppLicenseCheck
{
    public function handle(Request $request, Closure $next)
    {
        return $next($request);
    }
}
