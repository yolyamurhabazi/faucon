<?php

namespace Database\Seeders;

use App\Models\Permission;
use App\Models\Role;
use App\Models\Section;
use App\Models\Setting;
use App\Models\Skill;
use App\Models\SkillCategory;
use App\Models\Translation\SettingTranslation;
use App\Models\Translation\SkillCategoryTranslation;
use App\Models\Translation\SkillTranslation;
use App\Services\Professional\ProfessionalSettingsService;
use Illuminate\Database\Seeder;
use Illuminate\Support\Facades\Cache;
use Illuminate\Support\Str;

class ProfessionalEcosystemSeeder extends Seeder
{
    public function run(): void
    {
        $this->seedFeatures();
        $this->seedSectionsAndPermissions();
        $this->seedSkills();
        app(ProfessionalSettingsService::class)->save(app(ProfessionalSettingsService::class)->all());
    }

    private function seedFeatures(): void
    {
        $setting = Setting::query()->where('name', Setting::$featuresName)->first();
        $values = $setting ? Setting::getFeaturesSettings() : [];
        $values = array_merge($values, [
            'professional_portfolio' => true,
            'professional_skills' => true,
            'professional_jobs_matching' => true,
            'impact_goals' => true,
            'evidence_passport' => true,
            'impact_outcomes' => true,
            'professional_network' => true,
            'social_feed_v2' => true,
            'social_video' => true,
            'social_realtime' => true,
            'ajax_foundation' => true,
            'ui_action_icons_v2' => true,
            'public_discovery_shell' => true,
            'professional_projects' => true,
            'professional_messaging' => true,
            'freelance_marketplace' => true,
            'freelance_payments' => false,
            'startup_ecosystem' => true,
            'startup_incubation' => true,
        ]);

        foreach (array_merge(['react_frontend_pilot', 'inertia_panel_pilot', 'redis_runtime', 'search_engine_v2'], \App\Support\ReactModules::FLAGS) as $feature) {
            $values[$feature] ??= false;
        }

        $setting = Setting::query()->updateOrCreate(['name' => Setting::$featuresName], ['page' => 'general', 'updated_at' => time()]);
        SettingTranslation::query()->updateOrCreate(
            ['setting_id' => $setting->id, 'locale' => Setting::$defaultSettingsLocale],
            ['value' => json_encode($values)]
        );
        Cache::forget('settings.' . Setting::$featuresName);

        $mobileSetting = Setting::query()->updateOrCreate(
            ['name' => Setting::$mobileAppGeneralSettingsName],
            ['page' => 'mobile_app', 'updated_at' => time()]
        );
        $mobileValues = Setting::getMobileAppGeneralSettings();
        $mobileValues['api_key'] ??= 'lms-professional-v2-local';
        SettingTranslation::query()->updateOrCreate(
            ['setting_id' => $mobileSetting->id, 'locale' => Setting::$defaultSettingsLocale],
            ['value' => json_encode($mobileValues)]
        );
        Cache::forget('settings.' . Setting::$mobileAppGeneralSettingsName);

        $jobsSetting = Setting::query()->updateOrCreate(
            ['name' => Setting::$jobsGeneralSettingsName],
            ['page' => 'general', 'updated_at' => time()]
        );
        $jobsValues = Setting::getJobsGeneralSettings();
        $jobsValues = array_merge([
            'status' => true,
            'enable_search_input' => true,
            'enable_negotiable_salary_option' => true,
            'show_employer_contact' => false,
            'show_student_contact' => false,
            'display_applied_users' => false,
            'login_required_to_view_salaries' => true,
            'jobs_expiration' => 60,
        ], $jobsValues);
        SettingTranslation::query()->updateOrCreate(
            ['setting_id' => $jobsSetting->id, 'locale' => Setting::$defaultSettingsLocale],
            ['value' => json_encode($jobsValues)]
        );
        Cache::forget('settings.' . Setting::$jobsGeneralSettingsName);

        $generalSetting = Setting::query()->where('name', Setting::$generalName)->first();
        if ($generalSetting) {
            $generalValues = Setting::getGeneralSettings();
            $generalValues['user_languages'] = array_values(array_unique(array_merge(
                (array) ($generalValues['user_languages'] ?? []),
                ['EN', 'FR']
            )));
            SettingTranslation::query()->updateOrCreate(
                ['setting_id' => $generalSetting->id, 'locale' => Setting::$defaultSettingsLocale],
                ['value' => json_encode($generalValues)]
            );
            Cache::forget('settings.' . Setting::$generalName);
        }
    }

    private function seedSectionsAndPermissions(): void
    {
        $sections = [
            100380 => ['panel_professional', null, 'Professional Ecosystem'],
            100381 => ['panel_professional_portfolio', 100380, 'Portfolio'],
            100382 => ['panel_professional_skills', 100380, 'Skills'],
            100383 => ['panel_professional_projects', 100380, 'Projects'],
            100384 => ['panel_professional_network', 100380, 'Professional Network'],
            100386 => ['panel_professional_social_analytics', 100380, 'Social Analytics'],
            100385 => ['panel_professional_messages', 100380, 'Messages'],
            100387 => ['panel_professional_impact', 100380, 'Impact Goals'],
            100388 => ['panel_professional_passport', 100380, 'Evidence Passport'],
            100390 => ['panel_freelance', null, 'Freelance Marketplace'],
            100391 => ['panel_freelance_missions', 100390, 'Missions'],
            100392 => ['panel_freelance_services', 100390, 'Services'],
            100393 => ['panel_freelance_proposals', 100390, 'Proposals'],
            100394 => ['panel_freelance_contracts', 100390, 'Contracts'],
            100400 => ['panel_startups', null, 'Startups'],
            100401 => ['panel_startups_manage', 100400, 'Manage Startups'],
            100402 => ['panel_startups_incubation', 100400, 'Incubation'],
            3270 => ['admin_professional_ecosystem', null, 'Professional Ecosystem'],
            3271 => ['admin_professional_skills', 3270, 'Skills'],
            3272 => ['admin_professional_moderation', 3270, 'Moderation'],
            3273 => ['admin_professional_marketplace', 3270, 'Marketplace'],
            3274 => ['admin_professional_startups', 3270, 'Startups'],
            3275 => ['admin_professional_settings', 3270, 'Settings'],
            3276 => ['admin_professional_social_analytics', 3270, 'Social Analytics'],
            3277 => ['admin_professional_impact', 3270, 'Impact and Outcomes'],
        ];

        foreach ($sections as $id => [$name, $parent, $caption]) {
            $data = ['name' => $name, 'section_group_id' => $parent, 'caption' => $caption];
            if (str_starts_with($name, 'panel_')) {
                $data['type'] = 'panel';
            }
            Section::query()->updateOrCreate(['id' => $id], $data);
        }

        $panelIds = collect($sections)->filter(fn ($value) => str_starts_with($value[0], 'panel_'))->keys();
        $roles = Role::query()->whereIn('name', [Role::$user, Role::$teacher, Role::$organization])->get();
        foreach ($roles as $role) {
            foreach ($panelIds as $sectionId) {
                Permission::query()->updateOrCreate(['role_id' => $role->id, 'section_id' => $sectionId], ['allow' => true]);
            }
        }

        $admin = Role::query()->where('name', Role::$admin)->first();
        if ($admin) {
            foreach (array_keys($sections) as $sectionId) {
                Permission::query()->updateOrCreate(['role_id' => $admin->id, 'section_id' => $sectionId], ['allow' => true]);
            }
        }
        Cache::forget('sections');
    }

    private function seedSkills(): void
    {
        $catalog = [
            'technology' => ['Technology', 'Technologie', ['python' => ['Python', 'Python'], 'web-development' => ['Web Development', 'Développement web'], 'data-analysis' => ['Data Analysis', 'Analyse de données']]],
            'business' => ['Business', 'Entreprise', ['leadership' => ['Leadership', 'Leadership'], 'project-management' => ['Project Management', 'Gestion de projet'], 'entrepreneurship' => ['Entrepreneurship', 'Entrepreneuriat']]],
            'creative' => ['Creative', 'Créatif', ['ui-ux-design' => ['UI/UX Design', 'Design UI/UX'], 'content-creation' => ['Content Creation', 'Création de contenu']]],
        ];

        foreach ($catalog as $categorySlug => [$enCategory, $frCategory, $skills]) {
            $category = SkillCategory::query()->updateOrCreate(['slug' => $categorySlug], ['active' => true]);
            foreach (['en' => $enCategory, 'fr' => $frCategory] as $locale => $title) {
                SkillCategoryTranslation::query()->updateOrCreate(['skill_category_id' => $category->id, 'locale' => $locale], ['title' => $title]);
            }
            foreach ($skills as $slug => [$en, $fr]) {
                $skill = Skill::query()->firstOrCreate(['slug' => $slug], ['public_id' => (string) Str::uuid(), 'category_id' => $category->id, 'active' => true]);
                foreach (['en' => $en, 'fr' => $fr] as $locale => $title) {
                    SkillTranslation::query()->updateOrCreate(['skill_id' => $skill->id, 'locale' => $locale], ['title' => $title]);
                }
            }
        }
    }
}
