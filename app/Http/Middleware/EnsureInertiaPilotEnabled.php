<?php

namespace App\Http\Middleware;

use Closure;
use Illuminate\Http\Request;
use Symfony\Component\HttpFoundation\Response;

class EnsureInertiaPilotEnabled
{
    public function handle(Request $request, Closure $next): Response
    {
        $features = getFeaturesSettings();

        if (empty($features['react_frontend_pilot']) || (empty($features['inertia_panel_pilot']) && empty($features['react_social_analytics']))) {
            return redirect('/network/analytics/me');
        }

        return $next($request);
    }
}
