<?php

namespace App\Services\Professional;

use App\Models\Setting;
use App\Models\Translation\SettingTranslation;
use Illuminate\Support\Facades\Cache;

class ProfessionalSettingsService
{
    public const NAME = 'professional_ecosystem_settings';

    public function defaults(): array
    {
        return [
            'matching_weights' => ['skills' => 45, 'evidence' => 20, 'experience' => 15, 'location_availability' => 10, 'preferences' => 10],
            'marketplace_commission_percent' => 10,
            'free_limits' => ['services' => 3, 'missions' => 5, 'job_posts' => 3],
            'moderation' => ['pre_review_risk_score' => 70, 'rate_limit_per_hour' => 30],
            'impact' => [
                'progress_weights' => ['skills' => 60, 'steps' => 25, 'evidence' => 15],
                'default_weekly_hours' => 5,
                'max_active_goals' => 5,
                'credential_format' => 'lms-evidence-passport-v1',
            ],
            'social' => [
                'max_video_size_mb' => 2048, 'max_video_duration_minutes' => 60,
                'max_image_size_mb' => 10, 'max_media_per_post' => 10,
                'polling_seconds' => 15, 'autoplay_visibility_percent' => 65,
                'raw_event_retention_days' => 90, 'aggregate_retention_months' => 24,
            ],
        ];
    }

    public function all(): array
    {
        return Cache::remember('settings.' . self::NAME . '.values', 3600, function () {
            $setting = Setting::query()->where('name', self::NAME)->first();
            $stored = $setting?->translate(Setting::$defaultSettingsLocale)?->value;
            return array_replace_recursive($this->defaults(), $stored ? (json_decode($stored, true) ?: []) : []);
        });
    }

    public function get(string $key, $default = null)
    {
        return data_get($this->all(), $key, $default);
    }

    public function save(array $values): array
    {
        $values = array_replace_recursive($this->all(), $values);
        $setting = Setting::query()->updateOrCreate(['name' => self::NAME], ['page' => 'general', 'updated_at' => time()]);
        SettingTranslation::query()->updateOrCreate(
            ['setting_id' => $setting->id, 'locale' => Setting::$defaultSettingsLocale],
            ['value' => json_encode($values)]
        );
        Cache::forget('settings.' . self::NAME . '.values');
        return $values;
    }
}
