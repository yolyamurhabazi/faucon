<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Support\Facades\DB;

return new class extends Migration
{
    private const FLAGS = [
        'react_frontend_pilot',
        'inertia_panel_pilot',
        'redis_runtime',
        'search_engine_v2',
    ];

    public function up(): void
    {
        $settingId = DB::table('settings')->where('name', 'features')->value('id');

        if (!$settingId) {
            return;
        }

        DB::table('setting_translations')
            ->where('setting_id', $settingId)
            ->orderBy('id')
            ->each(function (object $translation): void {
                $features = json_decode($translation->value, true);
                $features = is_array($features) ? $features : [];

                foreach (self::FLAGS as $flag) {
                    $features[$flag] ??= false;
                }

                DB::table('setting_translations')
                    ->where('id', $translation->id)
                    ->update(['value' => json_encode($features, JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES)]);
            });
    }

    public function down(): void
    {
        $settingId = DB::table('settings')->where('name', 'features')->value('id');

        if (!$settingId) {
            return;
        }

        DB::table('setting_translations')
            ->where('setting_id', $settingId)
            ->orderBy('id')
            ->each(function (object $translation): void {
                $features = json_decode($translation->value, true);
                $features = is_array($features) ? $features : [];

                foreach (self::FLAGS as $flag) {
                    unset($features[$flag]);
                }

                DB::table('setting_translations')
                    ->where('id', $translation->id)
                    ->update(['value' => json_encode($features, JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES)]);
            });
    }
};
