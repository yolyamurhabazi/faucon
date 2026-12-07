<?php

namespace App\Http\Controllers\Admin;

use App\Http\Controllers\Controller;
use App\Models\FreelanceContract;
use App\Models\FreelanceMission;
use App\Models\ProfessionalPost;
use App\Models\ProfessionalPostMedia;
use App\Models\ProfessionalProfile;
use App\Models\ProfessionalProject;
use App\Models\ProfessionalReport;
use App\Models\Skill;
use App\Models\SkillCategory;
use App\Models\Startup;
use App\Models\ImpactGoal;
use App\Models\ProfessionalOutcome;
use App\Events\ProfessionalOutcomeVerified;
use App\Models\Translation\SkillTranslation;
use App\Services\Professional\ProfessionalAuditService;
use App\Services\Professional\ProfessionalSettingsService;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Str;

class ProfessionalEcosystemController extends Controller
{
    public function index(ProfessionalSettingsService $settings)
    {
        $this->authorize('admin_professional_ecosystem');
        return view('admin.professional.index', [
            'pageTitle' => trans('professional.professional_ecosystem'),
            'skills' => Skill::query()->with(['translations', 'category.translations'])->withCount('users')->paginate(30),
            'categories' => SkillCategory::query()->with('translations')->get(),
            'reports' => ProfessionalReport::query()->whereIn('status', ['open', 'reviewing', 'appealed'])->with(['reporter', 'reportable'])->orderByDesc('risk_score')->latest()->limit(20)->get(),
            'outcomes' => ProfessionalOutcome::query()->whereIn('verification_status', ['declared', 'pending'])->with(['user', 'goal'])->oldest()->limit(20)->get(),
            'settings' => $settings->all(),
            'features' => collect(\App\Models\Setting::getFeaturesSettings())->only([
                'professional_portfolio', 'professional_skills', 'professional_jobs_matching', 'professional_network',
                'impact_goals', 'evidence_passport', 'impact_outcomes',
                'social_feed_v2', 'social_video', 'social_realtime', 'ajax_foundation', 'ui_action_icons_v2',
                'public_discovery_shell',
                'professional_projects', 'professional_messaging', 'freelance_marketplace', 'freelance_payments',
                'startup_ecosystem', 'startup_incubation',
                'research_repository',
                'react_frontend_pilot', 'inertia_panel_pilot', 'redis_runtime', 'search_engine_v2',
                ...\App\Support\ReactModules::FLAGS,
            ]),
            'stats' => [
                'profiles' => ProfessionalProfile::query()->count(), 'projects' => ProfessionalProject::query()->count(),
                'posts' => ProfessionalPost::query()->count(), 'missions' => FreelanceMission::query()->count(),
                'contracts' => FreelanceContract::query()->count(), 'startups' => Startup::query()->count(),
                'goals' => ImpactGoal::query()->count(), 'verified_outcomes' => ProfessionalOutcome::query()->where('verification_status', 'verified')->count(),
            ],
            'socialStats' => [
                'daily_reach' => DB::table('professional_post_impressions')->where('created_at', '>=', now()->subDay())->distinct('visitor_hash')->count('visitor_hash'),
                'monthly_reach' => DB::table('professional_post_impressions')->where('created_at', '>=', now()->subDays(30))->distinct('visitor_hash')->count('visitor_hash'),
                'active_creators' => ProfessionalPost::query()->where('published_at', '>=', now()->subDays(30))->distinct('author_id')->count('author_id'),
                'video_views' => DB::table('professional_video_views')->where('created_at', '>=', now()->subDays(30))->where('watched_seconds', '>=', 2)->count(),
                'watch_hours' => round(DB::table('professional_video_views')->where('created_at', '>=', now()->subDays(30))->sum('watched_seconds') / 3600, 1),
                'media_processing' => ProfessionalPostMedia::query()->whereIn('status', ['scanning', 'processing'])->count(),
                'media_failed' => ProfessionalPostMedia::query()->where('status', 'failed')->count(),
                'storage_gb' => round(ProfessionalPostMedia::query()->sum('size_bytes') / 1073741824, 2),
                'health' => DB::table('professional_social_health_daily')->where('date', '>=', now()->subDays(7)->toDateString())->selectRaw('SUM(ajax_errors) as ajax_errors, SUM(websocket_connections) as websocket_connections, SUM(websocket_errors) as websocket_errors, SUM(polling_fallbacks) as polling_fallbacks')->first(),
            ],
        ]);
    }

    public function storeSkill(Request $request)
    {
        $this->authorize('admin_professional_skills');
        $data = $request->validate(['title_en' => 'required|string|max:120', 'title_fr' => 'nullable|string|max:120', 'category_id' => 'nullable|exists:skill_categories,id', 'synonyms' => 'nullable|string|max:1000']);
        $skill = Skill::query()->create(['slug' => Skill::query()->where('slug', Str::slug($data['title_en']))->exists() ? Str::slug($data['title_en']) . '-' . Str::lower(Str::random(4)) : Str::slug($data['title_en']), 'category_id' => $data['category_id'] ?? null, 'synonyms' => array_values(array_filter(array_map('trim', explode(',', $data['synonyms'] ?? '')))), 'active' => true]);
        SkillTranslation::query()->create(['skill_id' => $skill->id, 'locale' => 'en', 'title' => $data['title_en']]);
        SkillTranslation::query()->create(['skill_id' => $skill->id, 'locale' => 'fr', 'title' => $data['title_fr'] ?: $data['title_en']]);
        return back();
    }

    public function updateSettings(Request $request, ProfessionalSettingsService $settings, ProfessionalAuditService $audit)
    {
        $this->authorize('admin_professional_settings');
        $data = $request->validate([
            'matching_skills' => 'required|integer|min:0|max:100', 'matching_evidence' => 'required|integer|min:0|max:100',
            'matching_experience' => 'required|integer|min:0|max:100', 'matching_location' => 'required|integer|min:0|max:100',
            'matching_preferences' => 'required|integer|min:0|max:100', 'marketplace_commission_percent' => 'required|numeric|min:0|max:100',
            'impact_skills' => 'required|integer|min:0|max:100', 'impact_steps' => 'required|integer|min:0|max:100',
            'impact_evidence' => 'required|integer|min:0|max:100',
            'pre_review_risk_score' => 'required|integer|min:0|max:100',
            'social_max_video_size_mb' => 'required|integer|min:10|max:10240', 'social_max_video_duration_minutes' => 'required|integer|min:1|max:480',
            'social_max_image_size_mb' => 'required|integer|min:1|max:100', 'social_max_media_per_post' => 'required|integer|min:1|max:20',
            'social_polling_seconds' => 'required|integer|min:5|max:120', 'social_autoplay_visibility_percent' => 'required|integer|min:25|max:100',
            'social_raw_event_retention_days' => 'required|integer|min:7|max:365', 'social_aggregate_retention_months' => 'required|integer|min:1|max:120',
        ]);
        abort_unless(array_sum([$data['matching_skills'], $data['matching_evidence'], $data['matching_experience'], $data['matching_location'], $data['matching_preferences']]) === 100, 422, 'Matching weights must total 100.');
        abort_unless(array_sum([$data['impact_skills'], $data['impact_steps'], $data['impact_evidence']]) === 100, 422, 'Impact progress weights must total 100.');
        $before = $settings->all();
        $after = $settings->save([
            'matching_weights' => ['skills' => $data['matching_skills'], 'evidence' => $data['matching_evidence'], 'experience' => $data['matching_experience'], 'location_availability' => $data['matching_location'], 'preferences' => $data['matching_preferences']],
            'impact' => ['progress_weights' => ['skills' => $data['impact_skills'], 'steps' => $data['impact_steps'], 'evidence' => $data['impact_evidence']]],
            'marketplace_commission_percent' => (float) $data['marketplace_commission_percent'],
            'moderation' => ['pre_review_risk_score' => $data['pre_review_risk_score']],
            'social' => [
                'max_video_size_mb' => $data['social_max_video_size_mb'], 'max_video_duration_minutes' => $data['social_max_video_duration_minutes'],
                'max_image_size_mb' => $data['social_max_image_size_mb'], 'max_media_per_post' => $data['social_max_media_per_post'],
                'polling_seconds' => $data['social_polling_seconds'], 'autoplay_visibility_percent' => $data['social_autoplay_visibility_percent'],
                'raw_event_retention_days' => $data['social_raw_event_retention_days'], 'aggregate_retention_months' => $data['social_aggregate_retention_months'],
            ],
        ]);
        $audit->record('professional.settings.updated', null, $before, $after);
        return back();
    }

    public function moderateReport(Request $request, string $publicId, ProfessionalAuditService $audit)
    {
        $this->authorize('admin_professional_moderation');
        $report = ProfessionalReport::query()->where('public_id', $publicId)->whereIn('status', ['open', 'reviewing', 'appealed'])->firstOrFail();
        $data = $request->validate(['action' => 'required|in:approve,hide,limit,warn,suspend,restore,dismiss', 'reason' => 'required|string|max:5000']);
        DB::transaction(function () use ($report, $data, $audit) {
            DB::table('professional_moderation_actions')->insert([
                'report_id' => $report->id, 'moderator_id' => auth()->id(), 'target_type' => $report->reportable_type,
                'target_id' => $report->reportable_id, 'action' => $data['action'], 'reason' => $data['reason'], 'created_at' => now(),
            ]);
            if ($data['action'] === 'hide' && $report->reportable && array_key_exists('status', $report->reportable->getAttributes())) {
                $report->reportable->update(['status' => 'hidden']);
            }
            $report->update(['moderator_id' => auth()->id(), 'resolution' => $data['reason'], 'status' => $data['action'] === 'dismiss' ? 'dismissed' : 'resolved']);
            $audit->record('professional.report.moderated', $report, [], ['action' => $data['action'], 'reason' => $data['reason']]);
        });
        return back();
    }

    public function toggleFeature(Request $request, ProfessionalAuditService $audit)
    {
        $this->authorize('admin_professional_settings');
        $allowedFeatures = implode(',', array_merge([
            'professional_portfolio', 'professional_skills', 'professional_jobs_matching', 'professional_network',
            'impact_goals', 'evidence_passport', 'impact_outcomes', 'social_feed_v2', 'social_video',
            'social_realtime', 'ajax_foundation', 'ui_action_icons_v2', 'public_discovery_shell',
            'professional_projects', 'professional_messaging', 'freelance_marketplace', 'freelance_payments',
            'startup_ecosystem', 'startup_incubation', 'research_repository', 'react_frontend_pilot',
            'inertia_panel_pilot', 'redis_runtime', 'search_engine_v2',
        ], \App\Support\ReactModules::FLAGS));
        $data = $request->validate(['feature' => 'required|in:'.$allowedFeatures, 'enabled' => 'required|boolean']);
        if ($data['feature'] === 'freelance_payments' && $data['enabled']) {
            abort_unless(DB::table('payment_provider_coverages')->where('active', true)->where('marketplace_capable', true)->exists(), 422, 'Configure an approved marketplace-capable provider before enabling payments.');
        }
        $setting = \App\Models\Setting::query()->where('name', \App\Models\Setting::$featuresName)->firstOrFail();
        $values = \App\Models\Setting::getFeaturesSettings();
        $before = (bool) ($values[$data['feature']] ?? false);
        $values[$data['feature']] = (bool) $data['enabled'];
        \App\Models\Translation\SettingTranslation::query()->updateOrCreate(['setting_id' => $setting->id, 'locale' => \App\Models\Setting::$defaultSettingsLocale], ['value' => json_encode($values)]);
        cache()->forget('settings.' . \App\Models\Setting::$featuresName);
        $audit->record('professional.feature.toggled', null, [$data['feature'] => $before], [$data['feature'] => (bool) $data['enabled']]);
        return back();
    }

    public function verifyOutcome(Request $request, string $publicId, ProfessionalAuditService $audit)
    {
        $this->authorize('admin_professional_impact');
        $data = $request->validate(['action' => 'required|in:verify,reject', 'reason' => 'required|string|max:2000']);
        $outcome = ProfessionalOutcome::query()->where('public_id', $publicId)->whereIn('verification_status', ['declared', 'pending'])->firstOrFail();
        $before = $outcome->toArray();
        $verified = $data['action'] === 'verify';
        $outcome->update([
            'verification_status' => $verified ? 'verified' : 'rejected',
            'verifier_id' => auth()->id(),
            'verified_at' => $verified ? now() : null,
            'metadata' => array_merge($outcome->metadata ?? [], ['verification_reason' => $data['reason']]),
        ]);
        if ($verified) {
            ProfessionalOutcomeVerified::dispatch($outcome);
        }
        $audit->record('impact.outcome.' . ($verified ? 'verified' : 'rejected'), $outcome, $before, $outcome->fresh()->toArray());
        return back();
    }
}
