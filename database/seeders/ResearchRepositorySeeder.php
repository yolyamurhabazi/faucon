<?php

namespace Database\Seeders;

use App\Models\Permission;
use App\Models\ResearchContributor;
use App\Models\ResearchRecord;
use App\Models\ResearchSubject;
use App\Models\ResearchVersion;
use App\Models\Role;
use App\Models\Section;
use App\Models\Setting;
use App\Models\Translation\ResearchRecordTranslation;
use App\Models\Translation\ResearchSubjectTranslation;
use App\Models\Translation\SettingTranslation;
use App\Services\Research\ResearchSettingsService;
use App\User;
use Illuminate\Database\Seeder;
use Illuminate\Support\Facades\Cache;
use Illuminate\Support\Str;

class ResearchRepositorySeeder extends Seeder
{
    public function run(): void
    {
        $this->feature(); $this->permissions(); app(ResearchSettingsService::class)->save(app(ResearchSettingsService::class)->all());
        $subjects = $this->subjects(); $this->demo($subjects);
    }

    private function feature(): void
    {
        $setting = Setting::query()->where('name', Setting::$featuresName)->first();
        $values = Setting::getFeaturesSettings(); $values['research_repository'] = $values['research_repository'] ?? true;
        $setting = $setting ?: Setting::query()->create(['name' => Setting::$featuresName, 'page' => 'general', 'updated_at' => time()]);
        SettingTranslation::query()->updateOrCreate(['setting_id' => $setting->id, 'locale' => Setting::$defaultSettingsLocale], ['value' => json_encode($values)]);
        Cache::forget('settings.' . Setting::$featuresName);
    }

    private function permissions(): void
    {
        $sections = [
            100410 => ['panel_research', null, 'Research'], 100411 => ['panel_research_create', 100410, 'Create research deposits'],
            100412 => ['panel_research_manage', 100410, 'Manage own research'],
            3280 => ['admin_research', null, 'Research Repository'], 3281 => ['admin_research_moderation', 3280, 'Research moderation'],
            3282 => ['admin_research_taxonomy', 3280, 'Research taxonomy'], 3283 => ['admin_research_settings', 3280, 'Research settings'],
        ];
        foreach ($sections as $id => [$name, $parent, $caption]) {
            $data = ['name' => $name, 'section_group_id' => $parent, 'caption' => $caption];
            if (str_starts_with($name, 'panel_')) $data['type'] = 'panel';
            Section::query()->updateOrCreate(['id' => $id], $data);
        }
        foreach (Role::query()->whereIn('name', [Role::$user, Role::$teacher, Role::$organization])->get() as $role) {
            foreach ([100410, 100411, 100412] as $id) Permission::query()->updateOrCreate(['role_id' => $role->id, 'section_id' => $id], ['allow' => true]);
        }
        if ($admin = Role::query()->where('name', Role::$admin)->first()) foreach (array_keys($sections) as $id) Permission::query()->updateOrCreate(['role_id' => $admin->id, 'section_id' => $id], ['allow' => true]);
        Cache::forget('sections');
    }

    private function subjects(): array
    {
        $catalog = [
            'computer-science' => ['Computer Science', 'Informatique', 'Computing, software, data and information systems.', 'Informatique, logiciels, données et systèmes d’information.'],
            'education' => ['Education', 'Éducation', 'Learning sciences, teaching and education systems.', 'Sciences de l’apprentissage, pédagogie et systèmes éducatifs.'],
            'business-management' => ['Business and Management', 'Gestion et entrepreneuriat', 'Organizations, entrepreneurship, management and markets.', 'Organisations, entrepreneuriat, gestion et marchés.'],
            'health-sciences' => ['Health Sciences', 'Sciences de la santé', 'Health, clinical practice and public health.', 'Santé, pratique clinique et santé publique.'],
            'social-sciences' => ['Social Sciences', 'Sciences sociales', 'Societies, institutions and human behavior.', 'Sociétés, institutions et comportements humains.'],
        ];
        $result = [];
        foreach ($catalog as $slug => [$en, $fr, $enDescription, $frDescription]) {
            $subject = ResearchSubject::query()->firstOrCreate(['slug' => $slug], ['public_id' => (string) Str::uuid(), 'active' => true]);
            foreach (['en' => [$en, $enDescription], 'fr' => [$fr, $frDescription]] as $locale => [$title, $description]) ResearchSubjectTranslation::query()->updateOrCreate(['research_subject_id' => $subject->id, 'locale' => $locale], ['title' => $title, 'description' => $description]);
            $result[$slug] = $subject;
        }
        return $result;
    }

    private function demo(array $subjects): void
    {
        if (ResearchRecord::query()->where('slug', 'learning-analytics-for-personalized-lms-demo')->exists()) return;
        $owner = User::query()->where('email', 'user@gmail.com')->first(); if (!$owner) return;
        $record = ResearchRecord::query()->create(['owner_id' => $owner->id, 'slug' => 'learning-analytics-for-personalized-lms-demo', 'type' => 'journal_article', 'language' => 'en', 'status' => 'published', 'publication_claim' => 'community_deposit', 'access_level' => 'public', 'rights_confirmed' => true, 'license_code' => 'CC-BY-4.0', 'license_url' => 'https://creativecommons.org/licenses/by/4.0/', 'publication_date' => now()->subMonth()->toDateString(), 'published_at' => now()->subMonth(), 'journal_title' => 'LMS Research Demonstrations']);
        ResearchRecordTranslation::query()->create(['research_record_id' => $record->id, 'locale' => 'en', 'title' => 'Learning analytics for a personalized LMS experience', 'abstract' => 'A demonstration record showing how transparent learning analytics can connect courses, skills and professional opportunities.', 'methodology' => 'A design-oriented case study using anonymized learning events.', 'results' => 'The model provides explainable links between learning evidence and recommendations.']);
        ResearchRecordTranslation::query()->create(['research_record_id' => $record->id, 'locale' => 'fr', 'title' => 'Analytique de l’apprentissage pour une expérience LMS personnalisée', 'abstract' => 'Une fiche de démonstration montrant comment une analytique transparente relie cours, compétences et opportunités professionnelles.']);
        $record->subjects()->attach([$subjects['computer-science']->id => ['is_primary' => true], $subjects['education']->id => ['is_primary' => false]]);
        $record->keywords()->createMany([['keyword' => 'learning analytics', 'normalized_keyword' => 'learning analytics', 'locale' => 'en'], ['keyword' => 'LMS', 'normalized_keyword' => 'lms', 'locale' => 'en']]);
        ResearchContributor::query()->create(['research_record_id' => $record->id, 'user_id' => $owner->id, 'position' => 1, 'role' => 'author', 'display_name' => $owner->full_name, 'is_corresponding' => true]);
        ResearchVersion::query()->create(['research_record_id' => $record->id, 'version_number' => 1, 'created_by' => $owner->id, 'status' => 'current', 'change_summary' => 'Initial demonstration version', 'metadata_snapshot' => ['seeded' => true], 'published_at' => $record->published_at]);
    }
}
