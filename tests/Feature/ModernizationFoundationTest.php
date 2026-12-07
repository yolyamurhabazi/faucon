<?php

namespace Tests\Feature;

use App\Models\PaymentChannel;
use App\Models\ResearchRecord;
use App\Services\Meetings\BigBlueButtonService;
use App\Services\Research\DatabaseResearchSearchEngine;
use App\Services\Research\HybridResearchSearchEngine;
use App\Services\Research\ResearchSearchIndexService;
use Illuminate\Foundation\Testing\DatabaseTransactions;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Http;
use Intervention\Image\Laravel\Facades\Image;
use Mockery;
use Tests\TestCase;

class ModernizationFoundationTest extends TestCase
{
    use DatabaseTransactions;

    public function test_modernization_flags_are_declared_and_runtime_activation_is_explicit(): void
    {
        $features = getFeaturesSettings();

        foreach (array_merge(['react_frontend_pilot', 'inertia_panel_pilot', 'redis_runtime', 'search_engine_v2'], \App\Support\ReactModules::FLAGS) as $flag) {
            $this->assertArrayHasKey($flag, $features);
            $this->assertIsBool($features[$flag]);
        }

        $this->assertTrue(\App\Support\ReactModules::enabled('react_home_feed'));
        $this->assertFalse((bool) $features['redis_runtime']);
        $this->assertFalse((bool) $features['search_engine_v2']);
    }

    public function test_payment_credentials_require_at_least_one_non_empty_secret(): void
    {
        $this->assertFalse(PaymentChannel::credentialsAreConfigured(null));
        $this->assertFalse(PaymentChannel::credentialsAreConfigured('{}'));
        $this->assertFalse(PaymentChannel::credentialsAreConfigured(['test_mode' => true, 'key' => '']));
        $this->assertTrue(PaymentChannel::credentialsAreConfigured(['test_mode' => true, 'key' => 'configured']));
    }

    public function test_unconfigured_active_gateways_are_not_usable(): void
    {
        $channel = PaymentChannel::query()->create([
            'title' => 'Unconfigured gateway test',
            'class_name' => 'UnconfiguredTestGateway',
            'status' => 'active',
            'credentials' => json_encode([]),
            'created_at' => time(),
        ]);

        $this->assertFalse(PaymentChannel::usable()->whereKey($channel->id)->exists());
        $this->assertFalse($channel->fresh()->isConfigured());
    }

    public function test_redis_health_check_is_non_disruptive_while_disabled(): void
    {
        config()->set('modernization.redis.runtime_enabled', false);

        $this->artisan('modernization:redis-check')
            ->expectsOutputToContain('Redis runtime is disabled')
            ->assertSuccessful();
    }

    public function test_search_health_check_is_non_disruptive_while_disabled(): void
    {
        $this->artisan('modernization:search-check')
            ->expectsOutputToContain('Meilisearch is disabled')
            ->assertSuccessful();
    }

    public function test_meilisearch_document_contains_only_public_research_metadata(): void
    {
        $record = ResearchRecord::query()->publicCatalog()->firstOrFail();
        $document = app(ResearchSearchIndexService::class)->document($record);
        $payload = json_encode($document, JSON_THROW_ON_ERROR);

        $this->assertSame($record->public_id, $document['public_id']);
        $this->assertArrayNotHasKey('owner', $document);
        $this->assertStringNotContainsString((string) optional($record->owner)->email, $payload);
        $this->assertStringNotContainsString('password', strtolower($payload));
    }

    public function test_hybrid_research_search_falls_back_to_mysql_when_meilisearch_fails(): void
    {
        $record = ResearchRecord::query()->publicCatalog()->with('translations')->firstOrFail();
        $term = str($record->title)->words(3, '')->toString();
        $index = Mockery::mock(ResearchSearchIndexService::class);
        $index->shouldReceive('available')->once()->andReturnTrue();
        $index->shouldReceive('searchIds')->once()->with($term)->andThrow(new \RuntimeException('Search service unavailable'));
        $engine = new HybridResearchSearchEngine(app(DatabaseResearchSearchEngine::class), $index);

        $results = $engine->query(Request::create('/research', 'GET', ['search' => $term]))->get();

        $this->assertTrue($results->contains('id', $record->id));
    }

    public function test_bigbluebutton_adapter_signs_requests_without_exposing_the_secret(): void
    {
        config()->set('bigbluebutton.BBB_SERVER_BASE_URL', 'https://bbb.example.test/bigbluebutton');
        config()->set('bigbluebutton.BBB_SECURITY_SALT', 'private-bbb-secret');
        Http::fake(['bbb.example.test/*' => Http::response('<response><returncode>SUCCESS</returncode></response>', 200)]);
        $session = (object) ['id' => 42, 'title' => 'Secure meeting', 'api_secret' => 'attendee', 'moderator_secret' => 'moderator', 'duration' => 30];
        $user = (object) ['full_name' => 'Test Learner'];

        $service = app(BigBlueButtonService::class);
        $service->createMeeting($session);
        $joinUrl = $service->joinUrl($session, $user, false);

        $this->assertStringContainsString('/api/join?', $joinUrl);
        $this->assertStringContainsString('checksum=', $joinUrl);
        $this->assertStringNotContainsString('private-bbb-secret', $joinUrl);
        Http::assertSent(fn ($request) => str_contains($request->url(), '/api/create?')
            && str_contains($request->url(), 'checksum=')
            && !str_contains($request->url(), 'private-bbb-secret'));
    }

    public function test_intervention_image_v4_can_decode_and_return_a_png_response(): void
    {
        $path = tempnam(sys_get_temp_dir(), 'lms-image-v4-');
        file_put_contents($path, base64_decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII='));

        try {
            $response = response()->image(Image::decodePath($path), 'png');
            $this->assertSame('image/png', $response->headers->get('Content-Type'));
            $this->assertNotSame('', $response->getContent());
        } finally {
            @unlink($path);
        }
    }

    public function test_react_is_scoped_to_activated_routes_and_not_simple_public_blade_pages(): void
    {
        $this->get('/research')
            ->assertOk()
            ->assertDontSee('data-page=', false)
            ->assertDontSee('/build/assets/', false);

        $this->get('/')
            ->assertOk()
            ->assertSee('react-home-feed-root', false)
            ->assertSee('/build/assets/', false);
    }
}
