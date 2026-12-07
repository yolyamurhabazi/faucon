<?php

namespace Tests\Feature;

use App\Http\Middleware\SessionValidity;
use App\Models\ImpactGoal;
use App\Models\ImpactPath;
use App\Models\SkillEvidence;
use App\Services\Impact\ImpactPathService;
use App\User;
use Illuminate\Foundation\Testing\DatabaseTransactions;
use PHPUnit\Framework\Attributes\PreserveGlobalState;
use PHPUnit\Framework\Attributes\RunInSeparateProcess;
use Tests\TestCase;

class LearnToImpactTest extends TestCase
{
    use DatabaseTransactions;

    public function test_goal_generates_an_explainable_versioned_path(): void
    {
        $goal = ImpactGoal::query()->with(['skills.translations', 'user.professionalSkills.translations'])->firstOrFail();
        $service = app(ImpactPathService::class);
        $before = $goal->paths()->count();
        $path = $service->generate($goal);
        $progress = $service->progress($goal->fresh());

        $this->assertSame($before + 1, $goal->paths()->count());
        $this->assertSame('active', $path->status);
        $this->assertNotEmpty($path->explanation['skill_gaps']);
        $this->assertTrue($path->explanation['generated_without_ai']);
        $this->assertSame(1, $goal->paths()->where('status', 'active')->count());
        $this->assertSame(100, array_sum($progress['weights']));
        $this->assertSame((int) round(array_sum($progress['components'])), $progress['score']);
    }

    public function test_learner_can_render_goal_path_and_evidence_passport(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $learner = User::query()->where('email', 'user@gmail.com')->firstOrFail();
        $goal = $learner->impactGoals()->firstOrFail();

        $this->actingAs($learner)->get('/panel/professional/impact')->assertOk()->assertSee('My professional goals');
        $this->actingAs($learner)->get('/panel/professional/impact/' . $goal->public_id)->assertOk()->assertSee($goal->title)->assertSee('Recommended itinerary');
        $this->actingAs($learner)->get('/panel/professional/passport')->assertOk()->assertSee('Evidence passport')->assertSee('Open Badges 3.0');
        $this->actingAs($learner)->get('/panel/professional/passport/export')->assertOk()->assertJsonPath('standards.compliance_claimed', false);
    }

    public function test_only_verified_visible_evidence_has_a_public_verification_page(): void
    {
        $learner = User::query()->where('email', 'user@gmail.com')->firstOrFail();
        $verified = SkillEvidence::query()->where('user_id', $learner->id)->whereNotNull('verified_at')->firstOrFail();

        $web = $this->get('/credentials/' . $verified->public_id)->assertOk()->assertSee($verified->skill->title);
        $api = $this->withHeader('x-api-key', getMobileAppGeneralSettings('api_key'))->getJson('/api/v2/credentials/' . $verified->public_id)
            ->assertOk()->assertJsonPath('success', true)->assertJsonPath('data.verified', true);

        foreach ([$web->getContent(), $api->getContent()] as $payload) {
            $this->assertStringNotContainsString('user@gmail.com', $payload);
            $this->assertStringNotContainsString('"mobile"', $payload);
        }

        $declared = SkillEvidence::query()->where('user_id', $learner->id)->whereNull('verified_at')->first();
        if ($declared) {
            $this->get('/credentials/' . $declared->public_id)->assertNotFound();
        }
    }

    public function test_completing_a_path_step_updates_the_explainable_progress(): void
    {
        $goal = ImpactGoal::query()->firstOrFail();
        $service = app(ImpactPathService::class);
        $path = $goal->paths()->where('status', 'active')->with('steps')->firstOrFail();
        $before = $service->progress($goal)['score'];
        $step = $path->steps->first();

        $service->updateStep($step, 'completed');

        $this->assertSame('completed', $step->fresh()->status);
        $this->assertGreaterThanOrEqual($before, $service->progress($goal->fresh())['score']);
    }

    #[RunInSeparateProcess]
    #[PreserveGlobalState(false)]
    public function test_authenticated_api_exposes_goals_and_private_passport(): void
    {
        $learner = \App\Models\Api\User::query()->where('email', 'user@gmail.com')->firstOrFail();
        $token = auth('api')->tokenById($learner->id);
        $headers = ['x-api-key' => getMobileAppGeneralSettings('api_key'), 'Authorization' => 'Bearer ' . $token];

        $this->withHeaders($headers)->getJson('/api/v2/impact/goals')->assertOk()->assertJsonPath('success', true);
        $this->withHeaders($headers)->getJson('/api/v2/credentials')->assertOk()->assertJsonPath('data.standards.current_format', 'lms-evidence-passport-v1');
    }

    #[RunInSeparateProcess]
    #[PreserveGlobalState(false)]
    public function test_authenticated_api_can_create_a_goal_and_generated_path(): void
    {
        $learner = \App\Models\Api\User::query()->where('email', 'user@gmail.com')->firstOrFail();
        $token = auth('api')->tokenById($learner->id);
        $skills = \App\Models\Skill::query()->limit(2)->pluck('id')->all();
        $response = $this->withHeaders(['x-api-key' => getMobileAppGeneralSettings('api_key'), 'Authorization' => 'Bearer ' . $token])
            ->postJson('/api/v2/impact/goals', [
                'goal_type' => 'career_change', 'title' => 'Move into data analysis', 'target_role' => 'Data Analyst',
                'target_country' => 'ZA', 'work_arrangement' => 'remote', 'preferred_language' => 'en',
                'strategy' => 'fastest', 'weekly_hours' => 6, 'currency' => 'USD', 'skill_ids' => $skills,
                'insights_enabled' => true,
            ]);

        $response->assertCreated()->assertJsonPath('success', true)->assertJsonPath('data.goal.title', 'Move into data analysis');
        $this->assertNotEmpty($response->json('data.path.steps'));
    }

    #[RunInSeparateProcess]
    #[PreserveGlobalState(false)]
    public function test_admin_can_verify_a_declared_professional_outcome(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $admin = User::query()->where('email', 'admin@gmail.com')->firstOrFail();
        $outcome = \App\Models\ProfessionalOutcome::query()->create([
            'user_id' => User::query()->where('email', 'user@gmail.com')->value('id'),
            'goal_id' => ImpactGoal::query()->value('id'), 'outcome_type' => 'interview',
            'title' => 'Technical interview completed', 'occurred_at' => now()->toDateString(),
        ]);

        $path = parse_url(getAdminPanelUrl('/professional/outcomes/' . $outcome->public_id . '/verify'), PHP_URL_PATH);
        $this->actingAs($admin, 'web')->post($path, ['action' => 'verify', 'reason' => 'Interview invitation reviewed.'])->assertRedirect();
        $this->assertDatabaseHas('professional_outcomes', ['id' => $outcome->id, 'verification_status' => 'verified', 'verifier_id' => $admin->id]);
    }
}
