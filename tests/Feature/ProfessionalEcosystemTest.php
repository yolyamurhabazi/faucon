<?php

namespace Tests\Feature;

use App\Http\Middleware\SessionValidity;
use App\Models\FreelanceMission;
use App\Models\FreelanceContract;
use App\Models\FreelanceMilestone;
use App\Models\FreelanceProposal;
use App\Models\Follow;
use App\Models\Job;
use App\Models\ProfessionalBlock;
use App\Models\ProfessionalConversation;
use App\Models\ProfessionalProfile;
use App\Models\ProfessionalProject;
use App\Models\Startup;
use App\Models\Setting;
use App\Models\Translation\SettingTranslation;
use App\Models\Quiz;
use App\Models\QuizzesResult;
use App\Models\Skill;
use App\Models\SkillEvidence;
use App\Models\Webinar;
use App\Models\WebinarAssignment;
use App\Models\WebinarAssignmentHistory;
use App\Services\Professional\JobMatchingService;
use App\Services\Professional\MarketplaceContractService;
use App\Services\Professional\MarketplacePaymentOrchestrator;
use App\Services\Professional\MoneyService;
use App\Services\Professional\ProfessionalSettingsService;
use App\Services\Professional\ProfessionalDirectoryService;
use App\User;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Cache;
use Illuminate\Support\Str;
use Illuminate\Foundation\Testing\DatabaseTransactions;
use PHPUnit\Framework\Attributes\PreserveGlobalState;
use PHPUnit\Framework\Attributes\RunInSeparateProcess;
use RuntimeException;
use Tests\TestCase;

class ProfessionalEcosystemTest extends TestCase
{
    use DatabaseTransactions;

    public function test_public_portfolio_and_stable_qr_redirect_render(): void
    {
        $profile = ProfessionalProfile::query()->where('slug', 'learner-demo-portfolio')->firstOrFail();

        $this->get('/portfolio/' . $profile->slug)
            ->assertOk()
            ->assertSee('Junior Python Developer')
            ->assertSee('Learning Progress Tracker');

        $this->get('/qr/' . $profile->public_id)
            ->assertRedirect('/portfolio/' . $profile->slug . '?source=qr');

        $this->get('/qr/' . $profile->public_id . '/image.svg')
            ->assertOk()
            ->assertHeader('Content-Type', 'image/svg+xml');
    }

    public function test_learning_evidence_and_job_matching_are_explainable(): void
    {
        $learner = User::query()->where('email', 'user@gmail.com')->firstOrFail();
        $job = Job::query()->where('slug', 'junior-python-learning-developer-demo')->firstOrFail();
        $match = app(JobMatchingService::class)->score($learner, $job);

        $this->assertSame($match['score'], round(array_sum($match['components']), 2));
        $this->assertGreaterThan(0, $match['score']);
        $this->assertLessThanOrEqual(100, $match['score']);
        $this->assertArrayHasKey('missing_skills', $match);
        $this->assertTrue(SkillEvidence::query()->where('user_id', $learner->id)->where('evidence_type', 'course')->exists());
    }

    public function test_money_service_supports_zero_two_and_three_decimal_currencies(): void
    {
        $money = app(MoneyService::class);
        $this->assertSame(1250, $money->toMinor('1250', 'XOF'));
        $this->assertSame(125099, $money->toMinor('1250.99', 'USD'));
        $this->assertSame(1250999, $money->toMinor('1250.999', 'KWD'));
    }

    public function test_accepting_a_proposal_creates_only_one_contract(): void
    {
        $missionTemplate = FreelanceMission::query()->where('slug', 'python-dashboard-prototype-demo')->firstOrFail();
        $mission = FreelanceMission::query()->create([
            'client_id' => $missionTemplate->client_id,
            'slug' => 'contract-concurrency-test-' . uniqid(),
            'title' => 'Contract concurrency test',
            'description' => 'Test mission',
            'budget_min_minor' => 50000,
            'budget_max_minor' => 60000,
            'currency' => 'USD',
            'budget_type' => 'fixed',
            'visibility' => 'public',
            'status' => 'published',
        ]);
        $learner = User::query()->where('email', 'user@gmail.com')->firstOrFail();
        $proposal = FreelanceProposal::query()->updateOrCreate(
            ['mission_id' => $mission->id, 'freelancer_id' => $learner->id],
            ['amount_minor' => 55000, 'currency' => 'USD', 'delivery_days' => 14, 'cover_letter' => 'I can deliver this project.', 'status' => 'submitted']
        );
        $mission->update(['status' => 'published']);

        $service = app(MarketplaceContractService::class);
        $contract = $service->acceptProposal($proposal, $mission->client_id);
        $this->assertDatabaseHas('freelance_contracts', ['id' => $contract->id, 'status' => 'pending_acceptance']);
        $this->assertDatabaseHas('professional_conversations', ['context_type' => $contract->getMorphClass(), 'context_id' => $contract->id]);

        $this->expectException(RuntimeException::class);
        $service->acceptProposal($proposal->fresh(), $mission->client_id);
    }

    public function test_learner_can_render_all_professional_panel_modules(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $learner = User::query()->where('email', 'user@gmail.com')->firstOrFail();

        foreach ([
            '/panel/professional' => 'Professional Ecosystem',
            '/panel/professional/portfolio' => 'Portfolio',
            '/panel/professional/projects' => 'Projects',
            '/panel/professional/messages' => 'Messages',
            '/panel/freelance' => 'Freelance Marketplace',
            '/panel/startups' => 'Startups',
        ] as $url => $text) {
            $this->actingAs($learner)->followingRedirects()->get($url)->assertOk()->assertSee($text);
        }
    }

    public function test_public_api_v2_exposes_professional_catalogs(): void
    {
        foreach (['skills', 'profiles', 'jobs', 'projects', 'freelance/missions', 'freelance/services', 'startups'] as $endpoint) {
            $this->withHeader('x-api-key', getMobileAppGeneralSettings('api_key'))->getJson('/api/v2/' . $endpoint)
                ->assertOk()
                ->assertJsonPath('success', true)
                ->assertJsonPath('meta.api_version', 'v2');
        }
    }

    public function test_public_api_never_exposes_private_user_fields(): void
    {
        $response = $this->withHeader('x-api-key', getMobileAppGeneralSettings('api_key'))->getJson('/api/v2/profiles');
        $response->assertOk()->assertJsonPath('success', true);
        $payload = $response->getContent();
        $this->assertStringNotContainsString('user@gmail.com', $payload);
        $this->assertStringNotContainsString('"mobile"', $payload);
        $this->assertStringNotContainsString('"email"', $payload);
        $this->assertStringNotContainsString('identity_scan', $payload);
    }

    #[RunInSeparateProcess]
    #[PreserveGlobalState(false)]
    public function test_authenticated_api_v2_uses_existing_jwt_guard(): void
    {
        $learner = \App\Models\Api\User::query()->where('email', 'user@gmail.com')->firstOrFail();
        $token = auth('api')->tokenById($learner->id);
        $this->withHeaders(['x-api-key' => getMobileAppGeneralSettings('api_key'), 'Authorization' => 'Bearer ' . $token])
            ->getJson('/api/v2/me/skills')
            ->assertOk()->assertJsonPath('success', true)->assertJsonPath('meta.api_version', 'v2');

    }

    #[RunInSeparateProcess]
    #[PreserveGlobalState(false)]
    public function test_admin_can_render_professional_governance_dashboard(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $this->flushHeaders();
        $this->app['auth']->forgetGuards();
        $admin = User::query()->where('email', 'admin@gmail.com')->firstOrFail();
        $this->app['auth']->shouldUse('web');
        $path = parse_url(getAdminPanelUrl('/professional'), PHP_URL_PATH);
        $this->actingAs($admin, 'web')->get($path)->assertOk()->assertSee('Module feature flags')->assertSee('Moderation queue');
    }

    public function test_blocking_a_user_prevents_professional_messages(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $learner = User::query()->where('email', 'user@gmail.com')->firstOrFail();
        $teacher = User::query()->where('email', 'teacher@gmail.com')->firstOrFail();
        $conversation = ProfessionalConversation::query()->create(['type' => 'direct', 'created_by' => $learner->id]);
        $conversation->participants()->attach([$learner->id => ['role' => 'owner'], $teacher->id => ['role' => 'member']]);
        ProfessionalBlock::query()->create(['blocker_id' => $teacher->id, 'blocked_id' => $learner->id]);

        $this->actingAs($learner)->post('/panel/professional/messages/' . $conversation->public_id, ['body' => 'This must be blocked.'])
            ->assertForbidden();
        $this->assertDatabaseMissing('professional_messages', ['conversation_id' => $conversation->id, 'body' => 'This must be blocked.']);
    }

    public function test_marketplace_payment_intent_is_gated_without_approved_provider(): void
    {
        $mission = FreelanceMission::query()->where('slug', 'python-dashboard-prototype-demo')->firstOrFail();
        $learner = User::query()->where('email', 'user@gmail.com')->firstOrFail();
        $contract = FreelanceContract::query()->create([
            'client_id' => $mission->client_id, 'freelancer_id' => $learner->id, 'mission_id' => $mission->id,
            'version' => 1, 'terms' => 'Payment gating test', 'total_minor' => 1000, 'commission_minor' => 100,
            'currency' => 'USD', 'status' => 'active', 'client_accepted_at' => now(), 'freelancer_accepted_at' => now(),
        ]);
        $milestone = FreelanceMilestone::query()->create(['contract_id' => $contract->id, 'title' => 'Secure milestone', 'amount_minor' => 1000, 'status' => 'pending']);

        $this->expectException(RuntimeException::class);
        app(MarketplacePaymentOrchestrator::class)->registerIntent($contract, $milestone, 'mobile_money', 'ZA', 'test-disabled-payment');
    }

    public function test_quiz_and_assignment_results_create_assessed_skill_evidence(): void
    {
        $learner = User::query()->where('email', 'user@gmail.com')->firstOrFail();
        $teacher = User::query()->where('email', 'teacher@gmail.com')->firstOrFail();
        $course = Webinar::query()->where('slug', 'python-foundations-demo')->firstOrFail();
        $skill = Skill::query()->where('slug', 'python')->firstOrFail();

        $quiz = Quiz::query()->create(['webinar_id' => $course->id, 'creator_id' => $teacher->id, 'total_mark' => 100, 'pass_mark' => 60, 'certificate' => false, 'status' => 'active', 'created_at' => time()]);
        $quiz->professionalSkills()->attach($skill->id, ['importance' => 'required', 'target_level' => 2, 'weight' => 5]);
        $quizResult = QuizzesResult::query()->create(['quiz_id' => $quiz->id, 'user_id' => $learner->id, 'user_grade' => 88, 'status' => QuizzesResult::$passed, 'created_at' => time()]);
        $this->assertDatabaseHas('skill_evidences', ['user_id' => $learner->id, 'skill_id' => $skill->id, 'evidence_type' => 'quiz', 'source_id' => $quizResult->id]);

        $assignment = WebinarAssignment::query()->create(['webinar_id' => $course->id, 'creator_id' => $teacher->id, 'chapter_id' => $course->chapters()->value('id'), 'grade' => 100, 'pass_grade' => 60, 'status' => 'active', 'created_at' => time()]);
        $assignment->professionalSkills()->attach($skill->id, ['importance' => 'required', 'target_level' => 2, 'weight' => 5]);
        $history = WebinarAssignmentHistory::query()->create(['assignment_id' => $assignment->id, 'student_id' => $learner->id, 'instructor_id' => $teacher->id, 'grade' => 90, 'status' => WebinarAssignmentHistory::$passed, 'created_at' => time()]);
        $this->assertDatabaseHas('skill_evidences', ['user_id' => $learner->id, 'skill_id' => $skill->id, 'evidence_type' => 'assignment', 'source_id' => $history->id]);
    }

    public function test_matching_weights_are_configurable_and_remain_explainable(): void
    {
        app(ProfessionalSettingsService::class)->save(['matching_weights' => ['skills' => 50, 'evidence' => 20, 'experience' => 10, 'location_availability' => 10, 'preferences' => 10]]);
        $match = app(JobMatchingService::class)->score(User::query()->where('email', 'user@gmail.com')->firstOrFail(), Job::query()->firstOrFail());
        $this->assertSame(50, $match['weights']['skills']);
        $this->assertSame($match['score'], round(array_sum($match['components']), 2));
    }

    public function test_portfolio_pdf_is_a_real_pdf_document(): void
    {
        $response = $this->get('/portfolio/learner-demo-portfolio/pdf');
        $response->assertOk();
        $this->assertStringContainsString('application/pdf', (string) $response->headers->get('content-type'));
        $this->assertStringStartsWith('%PDF', $response->getContent());
    }

    public function test_public_ecosystem_directories_render_and_filter_shared_data(): void
    {
        $profile = ProfessionalProfile::query()->where('slug', 'learner-demo-portfolio')->firstOrFail();
        $project = ProfessionalProject::query()->where('status', 'published')->where('visibility', 'public')->firstOrFail();
        $startup = Startup::query()->where('status', 'published')->firstOrFail();

        $this->get('/ecosystem')->assertOk()->assertSee('Ecosystem')->assertSee('/startups', false)->assertSee('/projects', false)->assertSee('/freelancers', false)->assertSee('/portfolios', false);
        $this->get('/startups?search=' . urlencode($startup->name))->assertOk()->assertSee($startup->name)->assertSee('View details');
        $this->get('/projects?search=' . urlencode($project->title))->assertOk()->assertSee($project->title)->assertSee('/projects/' . $project->slug, false);
        $package = app(ProfessionalDirectoryService::class)->startingPackage($profile->load('user.freelanceServices.packages'));
        $this->assertSame(15000, $package?->price_minor);
        $this->get('/freelancers?search=' . urlencode($profile->user->full_name))->assertOk()->assertSee($profile->user->full_name)->assertSee('From')->assertSee('150.00 USD');
        $this->get('/portfolios?availability=' . $profile->availability)->assertOk()->assertSee($profile->user->full_name);

        $this->get('/startups/' . $startup->slug)->assertOk()->assertSee($startup->name)->assertDontSee('identity_scan');
        $this->get('/projects/' . $project->slug)->assertOk()->assertSee($project->title)->assertSee('Sign in to interact');
    }

    public function test_public_directories_hide_private_and_draft_content(): void
    {
        $profile = ProfessionalProfile::query()->where('slug', 'learner-demo-portfolio')->firstOrFail();
        $privateProfile = $profile->replicate(['public_id', 'slug']);
        $privateProfile->user_id = User::query()->where('email', 'teacher@gmail.com')->value('id');
        $privateProfile->public_id = (string) \Illuminate\Support\Str::uuid();
        $privateProfile->slug = 'private-directory-profile';
        $privateProfile->is_public = false;
        $privateProfile->save();

        $draftProject = ProfessionalProject::query()->create([
            'owner_id' => $privateProfile->user_id, 'slug' => 'draft-directory-project', 'title' => 'Draft Directory Project',
            'visibility' => 'private', 'status' => 'draft',
        ]);
        $draftStartup = Startup::query()->create([
            'owner_id' => $privateProfile->user_id, 'slug' => 'draft-directory-startup', 'name' => 'Draft Directory Startup',
            'stage' => 'idea', 'status' => 'draft',
        ]);

        $this->get('/portfolios?search=private-directory-profile')->assertOk()->assertDontSee('/portfolio/' . $privateProfile->slug, false);
        $this->get('/projects?search=' . urlencode($draftProject->title))->assertOk()->assertDontSee('/projects/' . $draftProject->slug, false);
        $this->get('/startups?search=' . urlencode($draftStartup->name))->assertOk()->assertDontSee('/startups/' . $draftStartup->slug, false);
        $this->get('/projects/' . $draftProject->slug)->assertNotFound();
        $this->get('/startups/' . $draftStartup->slug)->assertNotFound();
    }

    public function test_freelancer_without_a_service_remains_visible_on_request(): void
    {
        $teacher = User::query()->where('email', 'teacher@gmail.com')->firstOrFail();
        $profile = ProfessionalProfile::query()->create([
            'user_id' => $teacher->id,
            'slug' => 'available-consultant-without-service',
            'professional_title' => 'Available Consultant Without Service',
            'summary' => 'Available for a tailored professional mission.',
            'availability' => 'open_to_freelance',
            'preferred_work_arrangement' => 'remote',
            'preferred_currency' => 'USD',
            'is_public' => true,
        ]);

        $this->assertNull(app(ProfessionalDirectoryService::class)->startingPackage($profile->load('user.freelanceServices.packages')));
        $this->get('/freelancers?search=' . urlencode($profile->professional_title))
            ->assertOk()
            ->assertSee($teacher->full_name)
            ->assertSee('On request');
    }

    public function test_directory_api_filters_and_details_preserve_privacy(): void
    {
        $headers = ['x-api-key' => getMobileAppGeneralSettings('api_key')];
        $profile = ProfessionalProfile::query()->where('slug', 'learner-demo-portfolio')->firstOrFail();
        $project = ProfessionalProject::query()->where('status', 'published')->where('visibility', 'public')->firstOrFail();
        $startup = Startup::query()->where('status', 'published')->firstOrFail();

        $this->withHeaders($headers)->getJson('/api/v2/freelancers?search=' . urlencode($profile->user->full_name))->assertOk()->assertJsonPath('success', true);
        $projectResponse = $this->withHeaders($headers)->getJson('/api/v2/projects/' . $project->public_id)->assertOk()->assertJsonPath('data.public_id', $project->public_id);
        $startupResponse = $this->withHeaders($headers)->getJson('/api/v2/startups/' . $startup->public_id)->assertOk()->assertJsonPath('data.public_id', $startup->public_id);

        foreach ([$projectResponse->getContent(), $startupResponse->getContent()] as $payload) {
            $this->assertStringNotContainsString('user@gmail.com', $payload);
            $this->assertStringNotContainsString('identity_scan', $payload);
            $this->assertStringNotContainsString('"mobile"', $payload);
        }
    }

    public function test_guest_professional_actions_require_login(): void
    {
        $project = ProfessionalProject::query()->where('status', 'published')->where('visibility', 'public')->firstOrFail();
        $this->post('/projects/' . $project->public_id . '/react', ['type' => 'like'])->assertRedirect('/login');
        $this->post('/projects/' . $project->public_id . '/comments', ['body' => 'Guest comment'])->assertRedirect('/login');
        $this->assertDatabaseMissing('professional_comments', ['body' => 'Guest comment']);
    }

    public function test_public_profile_follow_is_iconized_ajax_and_idempotent(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $learner = User::query()->where('email', 'user@gmail.com')->firstOrFail();
        $teacher = User::query()->where('email', 'teacher@gmail.com')->firstOrFail();
        Follow::query()->where('follower', $learner->id)->where('user_id', $teacher->id)->delete();
        $key = (string) Str::uuid();
        $headers = ['Idempotency-Key' => $key, 'X-Requested-With' => 'XMLHttpRequest'];

        $this->actingAs($learner)->withHeaders($headers)->postJson('/users/'.$teacher->username.'/follow')
            ->assertOk()->assertJsonPath('success', true)->assertJsonPath('data.active', true);
        $this->actingAs($learner)->withHeaders($headers)->postJson('/users/'.$teacher->username.'/follow')
            ->assertOk()->assertJsonPath('data.active', true);

        $this->assertSame(1, Follow::query()->where('follower', $learner->id)->where('user_id', $teacher->id)->count());
        $this->flushHeaders();
        $this->get($teacher->getProfileUrl())->assertOk()->assertSee('id="followToggle"', false)->assertSee('ui-action__icon', false);
    }

    public function test_blocked_user_cannot_interact_with_a_public_project(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $learner = User::query()->where('email', 'user@gmail.com')->firstOrFail();
        $teacher = User::query()->where('email', 'teacher@gmail.com')->firstOrFail();
        $project = ProfessionalProject::query()->create([
            'owner_id' => $teacher->id,
            'slug' => 'blocked-owner-public-project',
            'title' => 'Blocked Owner Public Project',
            'visibility' => 'public',
            'status' => 'published',
        ]);
        ProfessionalBlock::query()->create(['blocker_id' => $teacher->id, 'blocked_id' => $learner->id]);

        $this->actingAs($learner)->post('/projects/' . $project->public_id . '/react', ['type' => 'like'])->assertForbidden();
        $this->actingAs($learner)->post('/projects/' . $project->public_id . '/comments', ['body' => 'Blocked comment'])->assertForbidden();
        $this->assertDatabaseMissing('professional_comments', ['body' => 'Blocked comment']);
    }

    public function test_ecosystem_menu_hides_disabled_feature_entries(): void
    {
        $setting = Setting::query()->where('name', Setting::$featuresName)->firstOrFail();
        $translation = SettingTranslation::query()->where('setting_id', $setting->id)->where('locale', Setting::$defaultSettingsLocale)->firstOrFail();
        $original = $translation->value;

        try {
            $features = json_decode($original, true);
            $features['startup_ecosystem'] = false;
            $translation->update(['value' => json_encode($features)]);
            Cache::forget('settings.' . Setting::$featuresName);
            Setting::$features = null;

            $this->get('/ecosystem')->assertOk()->assertDontSee('href="/startups"', false)->assertSee('href="/projects"', false);
            $this->get('/startups')->assertNotFound();
        } finally {
            $translation->update(['value' => $original]);
            Cache::forget('settings.' . Setting::$featuresName);
            Setting::$features = null;
        }
    }
}
