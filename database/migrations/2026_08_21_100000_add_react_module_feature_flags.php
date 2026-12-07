<?php

use App\Support\ReactModules;
use Illuminate\Database\Migrations\Migration;
use Illuminate\Support\Facades\DB;

return new class extends Migration
{
    public function up(): void
    {
        $this->updateFeatures(fn (array $features) => collect(ReactModules::FLAGS)
            ->reduce(function (array $features, string $flag): array {
                $features[$flag] ??= false;
                return $features;
            }, $features));
    }

    public function down(): void
    {
        $this->updateFeatures(function (array $features): array {
            foreach (ReactModules::FLAGS as $flag) {
                unset($features[$flag]);
            }

            return $features;
        });
    }

    private function updateFeatures(callable $callback): void
    {
        $settingId = DB::table('settings')->where('name', 'features')->value('id');

        if (!$settingId) {
            return;
        }

        DB::table('setting_translations')->where('setting_id', $settingId)->orderBy('id')
            ->each(function (object $translation) use ($callback): void {
                $features = json_decode($translation->value, true);
                $features = $callback(is_array($features) ? $features : []);
                DB::table('setting_translations')->where('id', $translation->id)->update([
                    'value' => json_encode($features, JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES),
                ]);
            });
    }
};
