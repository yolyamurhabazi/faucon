<?php

namespace Database\Seeders;

use App\Models\Setting;
use App\Models\Translation\SettingTranslation;
use Illuminate\Database\Seeder;

class InitialSettingsSeeder extends Seeder
{
    public function run(): void
    {
        $settings = [
            'general' => [
                'page' => 'general',
                'value' => [
                    'site_name' => 'FAUCON TECH',
                    'site_email' => 'admin@example.com',
                    'fav_icon' => '/assets/brand/faucon-tech-favicon.png',
                    'logo' => '/assets/brand/faucon-tech-logo.png',
                    'dark_mode_logo' => '/assets/brand/faucon-tech-logo-white.png',
                    'footer_logo' => '/assets/brand/faucon-tech-logo-white.png',
                    'brand_mark' => '/assets/brand/faucon-tech-mark.png',
                    'brand_mark_dark' => '/assets/brand/faucon-tech-mark-white.png',
                    'site_language' => 'EN',
                    'user_languages' => ['EN'],
                    'rtl_languages' => [],
                    'register_method' => 'email',
                    'default_time_zone' => 'Africa/Johannesburg',
                    'date_format' => 'textual',
                    'time_format' => '24_hours',
                ],
            ],
            'currency_settings' => [
                'page' => 'financial',
                'value' => [
                    'currency' => 'USD',
                    'currency_position' => 'left',
                ],
            ],
            'features' => [
                'page' => 'general',
                'value' => [
                    'frontend_coupons_status' => true,
                    'upcoming_courses_status' => true,
                    'sequence_content_status' => true,
                    'webinar_assignment_status' => true,
                    'webinar_private_content_status' => true,
                    'course_notes_status' => true,
                ],
            ],
            'forum_general_settings' => [
                'page' => 'other',
                'value' => ['forums_status' => true],
            ],
            'attendances_settings' => [
                'page' => 'other',
                'value' => ['status' => true],
            ],
            'meeting_packages_settings' => [
                'page' => 'other',
                'value' => ['status' => true],
            ],
        ];

        foreach ($settings as $name => $data) {
            $setting = Setting::updateOrCreate(
                ['name' => $name],
                ['page' => $data['page'], 'updated_at' => time()]
            );

            SettingTranslation::updateOrCreate(
                ['setting_id' => $setting->id, 'locale' => Setting::$defaultSettingsLocale],
                ['value' => json_encode($data['value'])]
            );

            cache()->forget('settings.' . $name);
        }

        cache()->forget('settings.getDefaultLocales');
    }
}
