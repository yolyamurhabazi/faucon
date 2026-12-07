<?php

namespace App\Support;

final class ReactModules
{
    public const FLAGS = [
        'react_social_analytics',
        'react_home_feed',
        'react_messaging',
        'react_projects_panel',
        'react_freelance_panel',
        'react_professional_dashboard',
    ];

    public static function enabled(string $module): bool
    {
        $features = getFeaturesSettings();

        return !empty($features['react_frontend_pilot']) && !empty($features[$module]);
    }

    public static function states(): array
    {
        $features = getFeaturesSettings();

        return collect(self::FLAGS)
            ->mapWithKeys(fn (string $flag) => [$flag => !empty($features[$flag])])
            ->all();
    }
}
