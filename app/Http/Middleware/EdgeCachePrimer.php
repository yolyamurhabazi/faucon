<?php

namespace App\Http\Middleware;

use Closure;
use Illuminate\Http\Request;

/**
 * Kept as a compatibility alias for the protected legacy kernel.
 *
 * The previous implementation was a commercial anti-tamper guard disguised
 * as a cache primer. Educational requests now pass through unchanged.
 */
class EdgeCachePrimer
{
    public function handle(Request $request, Closure $next)
    {
        return $next($request);
    }
}
