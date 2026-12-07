<?php

namespace App\Http\Middleware;

use App\Support\ReactModules;
use Illuminate\Http\Request;
use Inertia\Middleware;

class HandleInertiaRequests extends Middleware
{
    protected $rootView = 'design_1.panel.inertia';

    public function share(Request $request): array
    {
        $user = $request->user();
        $rtlLanguages = getGeneralSettings('rtl_languages') ?: [];

        return [
            ...parent::share($request),
            'auth' => $user ? [
                'username' => $user->username,
                'name' => $user->full_name,
                'avatar' => $user->getAvatar(48),
            ] : null,
            'locale' => app()->getLocale(),
            'direction' => in_array(mb_strtoupper(app()->getLocale()), $rtlLanguages, true) ? 'rtl' : 'ltr',
            'theme' => getUserThemeColorMode(),
            'features' => ReactModules::states(),
            'realtime' => [
                'enabled' => !empty(getFeaturesSettings('social_realtime')),
                'pollingSeconds' => (int) data_get(app(\App\Services\Professional\ProfessionalSettingsService::class)->all(), 'social.polling_seconds', 15),
            ],
            'flash' => [
                'success' => fn () => $request->session()->get('success'),
                'toast' => fn () => $request->session()->get('toast'),
            ],
        ];
    }
}
