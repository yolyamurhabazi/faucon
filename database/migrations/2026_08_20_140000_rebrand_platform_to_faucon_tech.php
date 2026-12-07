<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Support\Facades\Cache;
use Illuminate\Support\Facades\DB;

return new class extends Migration
{
    private const BRAND = 'FAUCON TECH';
    private const LEGACY_BRAND = 'Rocket LMS';

    public function up(): void
    {
        $this->updateGeneralSettings([
            'site_name' => self::BRAND,
            'fav_icon' => '/assets/brand/faucon-tech-favicon.png',
            'logo' => '/assets/brand/faucon-tech-logo.png',
            'dark_mode_logo' => '/assets/brand/faucon-tech-logo-white.png',
            'footer_logo' => '/assets/brand/faucon-tech-logo-white.png',
            'brand_mark' => '/assets/brand/faucon-tech-mark.png',
            'brand_mark_dark' => '/assets/brand/faucon-tech-mark-white.png',
        ]);

        $this->replaceBrand(self::LEGACY_BRAND, self::BRAND);

        DB::table('landings')
            ->where('url', 'rocket-lms-home')
            ->update(['url' => 'faucon-tech-home']);

        $this->forgetSettingsCache();
    }

    public function down(): void
    {
        $this->updateGeneralSettings([
            'site_name' => self::LEGACY_BRAND,
            'fav_icon' => '/store/1/favicon.png',
            'logo' => '/store/1/default_images/logo.svg',
            'dark_mode_logo' => '/store/1/default_images/logo-dark.svg',
            'footer_logo' => '/store/1/default_images/website-logo-white.png',
            'brand_mark' => null,
            'brand_mark_dark' => null,
        ], true);

        $this->replaceBrand(self::BRAND, self::LEGACY_BRAND);

        DB::table('landings')
            ->where('url', 'faucon-tech-home')
            ->update(['url' => 'rocket-lms-home']);

        $this->forgetSettingsCache();
    }

    private function updateGeneralSettings(array $brandSettings, bool $onlyWhenBranded = false): void
    {
        $translations = DB::table('setting_translations')
            ->join('settings', 'settings.id', '=', 'setting_translations.setting_id')
            ->where('settings.name', 'general')
            ->select('setting_translations.id', 'setting_translations.value')
            ->get();

        foreach ($translations as $translation) {
            $values = json_decode((string) $translation->value, true) ?: [];

            if ($onlyWhenBranded && ($values['site_name'] ?? null) !== self::BRAND) {
                continue;
            }

            DB::table('setting_translations')
                ->where('id', $translation->id)
                ->update([
                    'value' => json_encode(array_merge($values, $brandSettings), JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE),
                ]);
        }
    }

    private function replaceBrand(string $from, string $to): void
    {
        $columns = [
            ['landing_translations', 'title'],
            ['noticeboards', 'sender'],
            ['theme_colors_fonts', 'title'],
            ['theme_header_footer_translations', 'title'],
            ['theme_header_footer_translations', 'content'],
        ];

        foreach ($columns as [$table, $column]) {
            DB::table($table)
                ->where($column, 'like', "%{$from}%")
                ->update([$column => DB::raw("REPLACE({$column}, ".DB::getPdo()->quote($from).', '.DB::getPdo()->quote($to).')')]);
        }
    }

    private function forgetSettingsCache(): void
    {
        Cache::forget('settings.general');
        Cache::forget('settings.getDefaultLocales');
    }
};
