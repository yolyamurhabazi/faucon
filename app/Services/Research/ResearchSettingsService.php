<?php

namespace App\Services\Research;

use App\Models\Setting;
use App\Models\Translation\SettingTranslation;
use Illuminate\Support\Facades\Cache;

class ResearchSettingsService
{
    public const NAME = 'research_repository_settings';

    public function defaults(): array
    {
        return [
            'disk' => 'research_private',
            'max_file_size_mb' => 100,
            'max_files_per_version' => 20,
            'max_records_per_user' => 500,
            'max_embargo_months' => 60,
            'primary_mimes' => ['application/pdf'],
            'supplementary_extensions' => ['pdf', 'csv', 'xlsx', 'docx', 'zip'],
            'require_antivirus' => false,
            'submission_requires_verified_user' => true,
            'comments_require_moderation' => false,
            'metrics_retention_days' => 730,
            'allowed_licenses' => ['CC-BY-4.0', 'CC-BY-SA-4.0', 'CC-BY-NC-4.0', 'CC-BY-NC-SA-4.0', 'CC0-1.0', 'ALL-RIGHTS-RESERVED'],
            'oai_repository_name' => config('app.name') . ' Research Repository',
            'oai_admin_email' => config('mail.from.address'),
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

    public function get(string $key, $default = null) { return data_get($this->all(), $key, $default); }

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
