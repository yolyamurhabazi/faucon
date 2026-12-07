<?php

namespace App\Http\Middleware;

use Closure;
use Illuminate\Http\Request;
use Inertia\Inertia;
use Symfony\Component\HttpFoundation\Response;

class EncryptInertiaHistoryWhenSecure
{
    public function handle(Request $request, Closure $next): Response
    {
        Inertia::encryptHistory($request->isSecure() || app()->environment('production'));

        return $next($request);
    }
}
