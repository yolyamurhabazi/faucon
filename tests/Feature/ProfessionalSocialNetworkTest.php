<?php

namespace Tests\Feature;

use App\Http\Middleware\SessionValidity;
use App\Models\ProfessionalBlock;
use App\Models\ProfessionalComment;
use App\Models\ProfessionalHashtag;
use App\Models\ProfessionalPost;
use App\Models\ProfessionalProfile;
use App\Models\ProfessionalProject;
use App\Models\ProfessionalSocialEvent;
use App\Models\ProfessionalStory;
use App\Models\Setting;
use App\Models\Startup;
use App\Models\Translation\SettingTranslation;
use App\Services\Professional\SocialMediaService;
use App\Services\Professional\SocialDiscoveryService;
use App\Services\Professional\SocialMultipartUploadService;
use App\User;
use Illuminate\Foundation\Testing\DatabaseTransactions;
use Illuminate\Http\UploadedFile;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Cache;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Facades\Storage;
use Illuminate\Support\Str;
use Inertia\Testing\AssertableInertia as AssertableInertia;
use Tests\TestCase;

class ProfessionalSocialNetworkTest extends TestCase
{
    use DatabaseTransactions;

    protected function setUp(): void
    {
        parent::setUp();

        // The module is intentionally disabled in the product. Its retained
        // implementation remains covered so it can be reactivated safely.
        $setting = Setting::query()->where('name', Setting::$featuresName)->firstOrFail();
        $features = Setting::getFeaturesSettings();
        foreach (['professional_network', 'social_feed_v2', 'social_video', 'social_realtime'] as $feature) {
            $features[$feature] = true;
        }
        foreach (['react_frontend_pilot', 'inertia_panel_pilot', 'react_social_analytics', 'react_home_feed', 'react_messaging', 'react_projects_panel', 'react_freelance_panel', 'react_professional_dashboard'] as $feature) {
            $features[$feature] = false;
        }
        SettingTranslation::query()
            ->where('setting_id', $setting->id)
            ->where('locale', Setting::$defaultSettingsLocale)
            ->update(['value' => json_encode($features)]);
        Cache::forget('settings.' . Setting::$featuresName);
        Setting::$features = null;
    }

    protected function tearDown(): void
    {
        Cache::forget('settings.' . Setting::$featuresName);
        Setting::$features = null;
        parent::tearDown();
    }

    public function test_public_feed_hides_non_public_posts_and_legacy_panel_url_redirects(): void
    {
        $author = $this->learner();
        $public = $this->makePost($author, ['body' => 'Public social acceptance marker']);
        $this->makePost($author, ['body' => 'Private social acceptance marker', 'visibility' => 'private']);

        $this->get('/network')->assertRedirect('/');
        $this->get('/?tab=latest')->assertOk()->assertSee($public->body)->assertDontSee('Private social acceptance marker');
        $this->withoutMiddleware(SessionValidity::class)->actingAs($author)->get('/panel/professional/feed')->assertRedirect('/');
    }

    public function test_contextual_header_search_filters_publications_by_text_author_hashtag_and_skill(): void
    {
        $author = $this->learner();
        $matching = $this->makePost($author, ['body' => 'Unique contextual falcon marker #InstantFilter']);
        $other = $this->makePost($author, ['body' => 'Completely unrelated publication']);

        $page = $this->get('/?tab=latest&search=contextual%20falcon');
        $page->assertOk()->assertSee($matching->body)->assertDontSee($other->body);

        $data = $this->getJson('/network/feed/data?tab=latest&search=InstantFilter');
        $data->assertOk();
        $this->assertStringContainsString($matching->public_id, $data->getContent());
        $this->assertStringNotContainsString($other->public_id, $data->getContent());
    }

    public function test_ajax_post_creation_is_idempotent_and_returns_rendered_card(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $user = $this->learner();
        $key = (string) Str::uuid();
        $before = ProfessionalPost::query()->count();
        $skill = \App\Models\Skill::query()->firstOrFail();
        $payload = ['body' => 'Idempotent AJAX publication #Laravel', 'visibility' => 'public', 'comments_enabled' => 1, 'skill_ids' => [$skill->public_id]];

        $first = $this->actingAs($user)->withHeaders(['Idempotency-Key' => $key, 'X-Requested-With' => 'XMLHttpRequest'])->postJson('/network/posts', $payload);
        $first->assertCreated()->assertJsonPath('success', true)->assertJsonStructure(['data' => ['post' => ['public_id']], 'html' => ['post']]);
        $this->actingAs($user)->withHeaders(['Idempotency-Key' => $key, 'X-Requested-With' => 'XMLHttpRequest'])->postJson('/network/posts', $payload)->assertCreated();

        $this->assertSame($before + 1, ProfessionalPost::query()->count());
        $this->assertDatabaseHas('professional_hashtags', ['slug' => 'laravel']);
        $postId = ProfessionalPost::query()->where('body', $payload['body'])->value('id');
        $this->assertDatabaseHas('professional_post_skills', ['post_id' => $postId, 'skill_id' => $skill->id]);
    }

    public function test_replayed_instant_actions_do_not_toggle_or_duplicate_state(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $author = User::query()->where('email', 'admin@gmail.com')->firstOrFail();
        $viewer = $this->learner();
        $post = $this->makePost($author);
        $reactionKey = (string) Str::uuid();

        $headers = ['Idempotency-Key' => $reactionKey, 'X-Requested-With' => 'XMLHttpRequest'];
        $this->actingAs($viewer)->withHeaders($headers)->postJson("/network/posts/{$post->public_id}/reactions", ['type' => 'like'])
            ->assertOk()->assertJsonPath('data.active', true)->assertJsonPath('meta.counts.reactions', 1);
        $this->actingAs($viewer)->withHeaders($headers)->postJson("/network/posts/{$post->public_id}/reactions", ['type' => 'like'])
            ->assertOk()->assertJsonPath('data.active', true)->assertJsonPath('meta.counts.reactions', 1);

        $commentKey = (string) Str::uuid();
        $commentHeaders = ['Idempotency-Key' => $commentKey, 'X-Requested-With' => 'XMLHttpRequest'];
        $this->actingAs($viewer)->withHeaders($commentHeaders)->postJson("/network/posts/{$post->public_id}/comments", ['body' => 'One request, one comment'])->assertCreated();
        $this->actingAs($viewer)->withHeaders($commentHeaders)->postJson("/network/posts/{$post->public_id}/comments", ['body' => 'One request, one comment'])->assertCreated();

        $this->assertSame(1, $post->reactions()->count());
        $this->assertSame(1, $post->comments()->where('body', 'One request, one comment')->count());
    }

    public function test_feed_renders_accessible_icons_and_expandable_text_hooks(): void
    {
        $post = $this->makePost($this->learner(), ['body' => str_repeat('Accessible professional description ', 30)]);

        $this->get('/?tab=latest')
            ->assertOk()
            ->assertSee($post->body)
            ->assertSee('ui-action__icon', false)
            ->assertSee('aria-label=', false)
            ->assertSee('social-post-header-actions', false)
            ->assertSee('data-expandable-text', false)
            ->assertSee('data-expandable-toggle', false);

        $reactSource = file_get_contents(resource_path('js/react-home/app.tsx'));
        $reactStyles = file_get_contents(resource_path('js/react-home/interactions.css'));
        $this->assertStringContainsString('className="react-post__menu"', $reactSource);
        $this->assertStringContainsString('.react-post>header>.react-post__menu{flex:0 0 44px', $reactStyles);
    }

    public function test_every_context_menu_mutation_is_functional_and_persisted(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $author = User::query()->where('email', 'admin@gmail.com')->firstOrFail();
        $viewer = $this->learner();
        $profile = ProfessionalProfile::query()->create([
            'user_id' => $author->id,
            'slug' => 'context-menu-author-'.$author->id,
            'professional_title' => 'Context menu author',
            'is_public' => true,
        ]);
        $post = $this->makePost($author, ['body' => 'Context menu integration marker']);

        $this->actingAs($viewer)->withHeaders(['Idempotency-Key' => (string) Str::uuid()])
            ->postJson("/panel/professional/follow/profile/{$profile->public_id}")
            ->assertOk()->assertJsonPath('data.active', true);
        $this->assertDatabaseHas('professional_follows', [
            'user_id' => $viewer->id,
            'followable_type' => $profile->getMorphClass(),
            'followable_id' => $profile->id,
        ]);

        $this->actingAs($viewer)->withHeaders(['Idempotency-Key' => (string) Str::uuid()])
            ->postJson("/network/posts/{$post->public_id}/bookmark")
            ->assertOk()->assertJsonPath('data.active', true);
        $this->actingAs($viewer)->withHeaders(['Idempotency-Key' => (string) Str::uuid()])
            ->postJson("/network/posts/{$post->public_id}/preference", ['preference' => 'interested'])
            ->assertOk()->assertJsonPath('data.preference', 'interested');
        $this->actingAs($viewer)->withHeaders(['Idempotency-Key' => (string) Str::uuid()])
            ->postJson("/network/posts/{$post->public_id}/report", ['reason' => 'spam', 'details' => 'Menu report validation'])
            ->assertOk()->assertJsonPath('success', true);

        $this->assertDatabaseHas('professional_bookmarks', ['user_id' => $viewer->id, 'bookmarkable_id' => $post->id]);
        $this->assertDatabaseHas('professional_feed_preferences', ['user_id' => $viewer->id, 'post_id' => $post->id, 'preference' => 'interested']);
        $this->assertDatabaseHas('professional_reports', ['reporter_id' => $viewer->id, 'reportable_id' => $post->id, 'reason' => 'spam']);

        $this->actingAs($author)->withHeaders(['Idempotency-Key' => (string) Str::uuid()])
            ->putJson("/network/posts/{$post->public_id}", [
                'body' => 'Context menu edited marker',
                'visibility' => 'public',
                'language' => 'fr',
                'comments_enabled' => true,
            ])->assertOk();
        $this->assertDatabaseHas('professional_posts', ['id' => $post->id, 'body' => 'Context menu edited marker']);

        $deletable = $this->makePost($author, ['body' => 'Context menu delete marker']);
        $this->actingAs($author)->withHeaders(['Idempotency-Key' => (string) Str::uuid()])
            ->deleteJson("/network/posts/{$deletable->public_id}")
            ->assertOk()->assertJsonPath('data.removed', true);
        $this->assertSoftDeleted('professional_posts', ['id' => $deletable->id]);

        $this->actingAs($viewer)->postJson("/panel/professional/block/username/{$author->username}")
            ->assertOk()->assertJsonPath('data.blocked', true);
        $this->assertDatabaseHas('professional_blocks', ['blocker_id' => $viewer->id, 'blocked_id' => $author->id]);
    }

    public function test_social_sharing_destinations_are_whitelisted_and_recorded_once_per_kind(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $author = User::query()->where('email', 'admin@gmail.com')->firstOrFail();
        $viewer = $this->learner();
        $post = $this->makePost($author, ['body' => 'Secure social sharing marker']);

        foreach (['whatsapp', 'facebook', 'linkedin', 'x', 'email', 'native'] as $destination) {
            $this->actingAs($viewer)
                ->withHeaders(['Idempotency-Key' => (string) Str::uuid()])
                ->postJson("/network/posts/{$post->public_id}/share", ['type' => 'share', 'destination' => $destination])
                ->assertOk()
                ->assertJsonPath('data.count', 1);
        }

        $this->assertDatabaseHas('professional_post_shares', [
            'post_id' => $post->id,
            'user_id' => $viewer->id,
            'type' => 'share',
            'destination' => 'native',
        ]);
        $this->assertSame(1, DB::table('professional_post_shares')->where('post_id', $post->id)->where('user_id', $viewer->id)->where('type', 'share')->count());

        $this->actingAs($viewer)
            ->postJson("/network/posts/{$post->public_id}/share", ['type' => 'share', 'destination' => 'javascript:alert(1)'])
            ->assertUnprocessable()
            ->assertJsonValidationErrors('destination');
    }

    public function test_similar_publications_respect_visibility_and_user_blocks(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $viewer = $this->learner();
        $author = User::query()->where('email', 'admin@gmail.com')->firstOrFail();
        $blockedAuthor = User::query()->where('email', 'teacher@gmail.com')->firstOrFail();
        $skill = \App\Models\Skill::query()->firstOrFail();
        $source = $this->makePost($author, ['body' => 'Similarity source marker']);
        $related = $this->makePost($author, ['body' => 'Visible similar publication marker']);
        $private = $this->makePost($author, ['body' => 'Private similar publication marker', 'visibility' => 'private']);
        $blocked = $this->makePost($blockedAuthor, ['body' => 'Blocked similar publication marker']);
        foreach ([$source, $related, $private, $blocked] as $post) {
            $post->skills()->sync([$skill->id]);
        }
        ProfessionalBlock::query()->create(['blocker_id' => $viewer->id, 'blocked_id' => $blockedAuthor->id]);

        $response = $this->actingAs($viewer)
            ->getJson("/network/posts/{$source->public_id}/similar/data")
            ->assertOk()
            ->assertJsonPath('success', true);

        $payload = $response->getContent();
        $this->assertStringContainsString('Visible similar publication marker', $payload);
        $this->assertStringNotContainsString('Similarity source marker', $payload);
        $this->assertStringNotContainsString('Private similar publication marker', $payload);
        $this->assertStringNotContainsString('Blocked similar publication marker', $payload);
    }

    public function test_react_social_controls_include_safe_network_sharing_and_system_typography(): void
    {
        $source = file_get_contents(resource_path('js/react-home/app.tsx'));
        $styles = file_get_contents(resource_path('js/react-home/interactions.css'));

        $this->assertStringContainsString('https://wa.me/?text=', $source);
        $this->assertStringContainsString('https://www.facebook.com/sharer/sharer.php', $source);
        $this->assertStringContainsString('https://www.linkedin.com/sharing/share-offsite/', $source);
        $this->assertStringContainsString('rel="noopener noreferrer"', $source);
        $this->assertStringContainsString('/similar/data', $source);
        $this->assertStringContainsString('<form data-no-shell onSubmit={submitComment}>', $source);
        $this->assertStringContainsString('className="react-composer bg-white rounded-16" data-no-shell', $source);
        $this->assertStringContainsString('locallyCreated.current.add(post.public_id)', $source);
        $this->assertStringContainsString('locallyCreated.current.has(item.public_id)', $source);
        $this->assertStringContainsString('.react-home-feed button,.react-home-feed input,.react-home-feed textarea,.react-home-feed select{font-family:inherit}', $styles);
        $this->assertStringContainsString('.react-comments input::placeholder', $styles);
    }

    public function test_feed_tabs_are_rendered_before_stories_and_comments_are_collapsed_with_media_safe_tools(): void
    {
        $user = $this->learner();
        $this->makePost($user, ['body' => 'Comment panel layout marker']);

        $html = $this->withoutMiddleware(SessionValidity::class)->actingAs($user)->get('/')->assertOk()->getContent();

        $this->assertLessThan(strpos($html, 'social-stories-shell'), strpos($html, 'social-feed-tabs'));
        $this->assertStringContainsString('data-comments-toggle', $html);
        $this->assertMatchesRegularExpression('/class="js-social-comments-panel social-comments-panel"[^>]*hidden/', $html);
        $this->assertStringContainsString('js-social-emoji-toggle', $html);
        $this->assertStringContainsString('js-social-gif-toggle', $html);
        $this->assertStringContainsString('name="gif_url"', $html);

        preg_match_all('/<form\b[^>]*data-comment-form[^>]*>.*?<\/form>/s', $html, $commentForms);
        $this->assertNotEmpty($commentForms[0]);
        foreach ($commentForms[0] as $commentForm) {
            $this->assertStringNotContainsString('type="file"', $commentForm);
            $this->assertStringNotContainsString('name="media', $commentForm);
        }
    }

    public function test_comment_accepts_emoji_or_trusted_gif_and_rejects_unapproved_gif_hosts(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $user = $this->learner();
        $post = $this->makePost($user);
        $headers = ['Idempotency-Key' => (string) Str::uuid(), 'X-Requested-With' => 'XMLHttpRequest'];

        $this->actingAs($user)->withHeaders($headers)->postJson("/network/posts/{$post->public_id}/comments", [
            'body' => 'Bravo 👏',
        ])->assertCreated()->assertJsonPath('success', true);

        $gifUrl = 'https://media.tenor.com/demo-professional.gif';
        $gifResponse = $this->actingAs($user)->withHeaders(['Idempotency-Key' => (string) Str::uuid()])->postJson("/network/posts/{$post->public_id}/comments", [
            'gif_url' => $gifUrl,
        ])->assertCreated();
        $this->assertStringContainsString($gifUrl, $gifResponse->json('html.comment'));
        $this->assertDatabaseHas('professional_comments', ['commentable_id' => $post->id, 'body' => '', 'gif_url' => $gifUrl]);

        $this->actingAs($user)->withHeaders(['Idempotency-Key' => (string) Str::uuid()])->postJson("/network/posts/{$post->public_id}/comments", [
            'gif_url' => 'https://tracking.invalid/not-allowed.gif',
        ])->assertUnprocessable()->assertJsonValidationErrors('gif_url');
    }

    public function test_gif_picker_uses_the_moderated_tenor_proxy(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        config()->set('services.social.tenor_key', 'test-tenor-key');
        Http::fake([
            'tenor.googleapis.com/*' => Http::response(['results' => [[
                'id' => 'gif-1',
                'content_description' => 'Professional applause',
                'media_formats' => [
                    'gif' => ['url' => 'https://media.tenor.com/full.gif'],
                    'tinygif' => ['url' => 'https://media.tenor.com/preview.gif'],
                ],
            ]]], 200),
        ]);

        $this->actingAs($this->learner())->getJson('/network/gifs?q=applause')
            ->assertOk()
            ->assertJsonPath('success', true)
            ->assertJsonPath('data.configured', true)
            ->assertJsonPath('data.items.0.url', 'https://media.tenor.com/full.gif')
            ->assertJsonPath('data.items.0.preview_url', 'https://media.tenor.com/preview.gif');

        Http::assertSent(fn ($request) => str_contains($request->url(), '/v2/search') && $request['q'] === 'applause');
    }

    public function test_feed_interleaves_visibility_safe_discovery_blocks_after_three_or_four_posts(): void
    {
        ProfessionalPost::query()->delete();
        $author = $this->learner();
        foreach (range(1, 10) as $index) $this->makePost($author, ['body' => "Interleaving post {$index}", 'published_at' => now()->subMinutes($index)]);

        Startup::query()->create([
            'owner_id' => $author->id, 'name' => 'Visible discovery startup', 'slug' => 'visible-discovery-startup-'.Str::random(6),
            'tagline' => 'A public startup', 'sector' => 'EdTech', 'stage' => 'mvp', 'country' => 'ZA', 'status' => 'published',
        ]);
        ProfessionalProject::query()->create([
            'owner_id' => $author->id, 'title' => 'Visible discovery project', 'slug' => 'visible-discovery-project-'.Str::random(6),
            'summary' => 'A public project', 'visibility' => 'public', 'status' => 'published',
        ]);
        ProfessionalProject::query()->create([
            'owner_id' => $author->id, 'title' => 'Private discovery marker', 'slug' => 'private-discovery-project-'.Str::random(6),
            'summary' => 'Must remain private', 'visibility' => 'private', 'status' => 'published',
        ]);

        $html = $this->get('/?tab=latest')->assertOk()->assertDontSee('Private discovery marker')->getContent();
        preg_match_all('/data-discovery-block="[^"]+"/', $html, $blocks, PREG_OFFSET_CAPTURE);
        $this->assertGreaterThanOrEqual(2, count($blocks[0]));

        $beforeFirst = substr($html, 0, $blocks[0][0][1]);
        $betweenBlocks = substr($html, $blocks[0][0][1], $blocks[0][1][1] - $blocks[0][0][1]);
        $this->assertContains(substr_count($beforeFirst, 'data-post-id='), [3, 4]);
        $this->assertContains(substr_count($betweenBlocks, 'data-post-id='), [3, 4]);
    }

    public function test_story_can_be_published_viewed_once_per_visitor_and_rendered_in_the_strip(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        Storage::fake('social');
        config()->set('filesystems.social_upload_disk', 'social');
        $author = $this->learner();
        // Older clients used this non-UUID shape. It must remain accepted while
        // the frontend replaces the persisted browser identifier with a UUID.
        $visitor = '1724249253000-acde1234';

        $response = $this->actingAs($author)->withHeaders([
            'Idempotency-Key' => (string) Str::uuid(), 'X-Requested-With' => 'XMLHttpRequest',
        ])->post('/network/stories', [
            'media' => UploadedFile::fake()->image('learning-story.jpg', 720, 1280),
            'caption' => 'A verified learning milestone', 'visibility' => 'public',
        ])->assertCreated()->assertJsonPath('success', true)->assertJsonStructure(['data' => ['story' => ['public_id']], 'html' => ['story']]);

        $publicId = $response->json('data.story.public_id');
        $this->get('/')->assertOk()->assertSee($publicId)->assertSee('data-story-open', false);
        $this->getJson("/network/stories/{$publicId}")->assertOk()->assertJsonPath('data.story.caption', 'A verified learning milestone');
        $this->postJson("/network/stories/{$publicId}/view", ['visitor_id' => $visitor])->assertOk()->assertJsonPath('data.counted', true);
        $this->postJson("/network/stories/{$publicId}/view", ['visitor_id' => $visitor])->assertOk()->assertJsonPath('data.counted', false)->assertJsonPath('data.views_count', 1);
        $this->get("/network/stories/{$publicId}/media")->assertOk();
    }

    public function test_expired_and_blocked_stories_are_not_visible(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $author = User::query()->where('email', 'admin@gmail.com')->firstOrFail();
        $viewer = $this->learner();
        $story = ProfessionalStory::query()->create([
            'author_id' => $author->id, 'caption' => 'Blocked story marker', 'media_type' => 'image', 'disk' => 'social',
            'path' => 'stories/blocked.jpg', 'mime_type' => 'image/jpeg', 'size_bytes' => 10, 'visibility' => 'public',
            'status' => 'published', 'expires_at' => now()->addHour(),
        ]);
        ProfessionalStory::query()->create([
            'author_id' => $viewer->id, 'caption' => 'Expired story marker', 'media_type' => 'image', 'disk' => 'social',
            'path' => 'stories/expired.jpg', 'mime_type' => 'image/jpeg', 'size_bytes' => 10, 'visibility' => 'public',
            'status' => 'published', 'expires_at' => now()->subMinute(),
        ]);
        ProfessionalBlock::query()->create(['blocker_id' => $viewer->id, 'blocked_id' => $author->id]);

        $this->actingAs($viewer)->get('/')->assertOk()->assertDontSee('Blocked story marker')->assertDontSee('Expired story marker');
        $this->actingAs($viewer)->getJson('/network/stories/'.$story->public_id)->assertNotFound();
    }

    public function test_discovery_service_never_returns_private_projects(): void
    {
        $author = $this->learner();
        ProfessionalProject::query()->delete();
        ProfessionalProject::query()->create([
            'owner_id' => $author->id, 'title' => 'Discovery public marker', 'slug' => 'discovery-public-'.Str::random(6),
            'summary' => 'Visible', 'visibility' => 'public', 'status' => 'published',
        ]);
        ProfessionalProject::query()->create([
            'owner_id' => $author->id, 'title' => 'Discovery second public marker', 'slug' => 'discovery-public-two-'.Str::random(6),
            'summary' => 'Also visible', 'visibility' => 'public', 'status' => 'published',
        ]);
        ProfessionalProject::query()->create([
            'owner_id' => $author->id, 'title' => 'Discovery private marker', 'slug' => 'discovery-private-'.Str::random(6),
            'summary' => 'Hidden', 'visibility' => 'private', 'status' => 'published',
        ]);

        $projects = app(SocialDiscoveryService::class)->modules($author, 'visibility-audit', 5)->firstWhere('type', 'projects');
        $this->assertNotNull($projects);
        $this->assertGreaterThanOrEqual(2, count($projects['items']));
        $titles = collect($projects['items'])->pluck('title');
        $this->assertTrue($titles->contains('Discovery public marker'));
        $this->assertFalse($titles->contains('Discovery private marker'));
    }

    public function test_reactions_comments_bookmarks_and_reposts_update_without_reload(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $author = User::query()->where('email', 'admin@gmail.com')->firstOrFail();
        $viewer = $this->learner();
        $post = $this->makePost($author);

        $this->actingAs($viewer)->postJson("/network/posts/{$post->public_id}/reactions", ['type' => 'celebrate'])->assertOk()->assertJsonPath('meta.counts.reactions', 1);
        $this->actingAs($viewer)->postJson("/network/posts/{$post->public_id}/reactions", ['type' => 'celebrate'])->assertOk()->assertJsonPath('meta.counts.reactions', 0);
        $commentId = $this->actingAs($viewer)->postJson("/network/posts/{$post->public_id}/comments", ['body' => 'Constructive feedback'])->assertCreated()->json('html.comment');
        $this->assertNotEmpty($commentId);
        $comment = ProfessionalComment::query()->where('commentable_id', $post->id)->latest('id')->firstOrFail();
        $reply = $this->actingAs($author)->postJson("/network/posts/{$post->public_id}/comments", ['body' => 'Thank you', 'parent_id' => $comment->id])->assertCreated();
        $replyId = ProfessionalComment::query()->where('parent_id', $comment->id)->value('id');
        $this->actingAs($viewer)->postJson("/network/posts/{$post->public_id}/comments", ['body' => 'Third level', 'parent_id' => $replyId])->assertStatus(422);
        $this->actingAs($viewer)->postJson("/network/posts/{$post->public_id}/bookmark")->assertOk()->assertJsonPath('data.active', true);
        $this->actingAs($viewer)->postJson("/network/posts/{$post->public_id}/share", ['type' => 'repost'])->assertOk()->assertJsonPath('data.count', 1)->assertJsonPath('data.repost_public_id', fn ($value) => is_string($value));
    }

    public function test_comment_dtos_support_public_id_replies_and_reactions(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $author = User::query()->where('email', 'admin@gmail.com')->firstOrFail();
        $viewer = $this->learner();
        $post = $this->makePost($author);

        $root = $this->actingAs($viewer)->withHeaders(['Idempotency-Key' => (string) Str::uuid()])
            ->postJson("/network/posts/{$post->public_id}/comments", ['body' => 'Public comment DTO'])
            ->assertCreated()
            ->assertJsonPath('success', true)
            ->assertJsonStructure(['data' => ['comment' => ['public_id', 'body', 'author', 'replies']], 'meta' => ['counts' => ['comments']]]);

        $commentPublicId = $root->json('data.comment.public_id');
        $this->actingAs($author)->withHeaders(['Idempotency-Key' => (string) Str::uuid()])
            ->postJson("/network/posts/{$post->public_id}/comments", [
                'body' => 'Reply through public identifier',
                'parent_public_id' => $commentPublicId,
            ])->assertCreated()->assertJsonPath('data.comment.body', 'Reply through public identifier');

        $this->actingAs($viewer)->withHeaders(['Idempotency-Key' => (string) Str::uuid()])
            ->postJson("/network/comments/{$commentPublicId}/reactions", ['type' => 'support'])
            ->assertOk()
            ->assertJsonPath('data.active', true)
            ->assertJsonPath('data.count', 1);

        $parentId = ProfessionalComment::query()->where('public_id', $commentPublicId)->value('id');
        $this->assertDatabaseHas('professional_comments', ['parent_id' => $parentId, 'body' => 'Reply through public identifier']);
    }

    public function test_feed_preferences_are_persisted_and_hidden_posts_leave_the_feed(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $author = User::query()->where('email', 'admin@gmail.com')->firstOrFail();
        $viewer = $this->learner();
        $post = $this->makePost($author, ['body' => 'Personalized feed preference marker']);

        $this->actingAs($viewer)->withHeaders(['Idempotency-Key' => (string) Str::uuid()])
            ->postJson("/network/posts/{$post->public_id}/preference", ['preference' => 'interested'])
            ->assertOk()
            ->assertJsonPath('data.preference', 'interested');
        $this->actingAs($viewer)->getJson('/network/feed/data?tab=latest')
            ->assertOk()
            ->assertJsonFragment(['public_id' => $post->public_id, 'preference' => 'interested']);

        $this->actingAs($viewer)->withHeaders(['Idempotency-Key' => (string) Str::uuid()])
            ->postJson("/network/posts/{$post->public_id}/preference", ['preference' => 'hidden'])
            ->assertOk()
            ->assertJsonPath('data.preference', 'hidden');

        $this->assertDatabaseHas('professional_feed_preferences', [
            'user_id' => $viewer->id,
            'post_id' => $post->id,
            'preference' => 'hidden',
        ]);
        $this->actingAs($viewer)->getJson('/network/feed/data?tab=latest')
            ->assertOk()
            ->assertJsonMissing(['public_id' => $post->public_id]);
    }

    public function test_hashtags_link_to_global_search_and_find_visible_social_posts(): void
    {
        $author = $this->learner();
        $post = $this->makePost($author, ['body' => 'Global hashtag search marker']);
        $hashtag = ProfessionalHashtag::query()->create(['slug' => 'impact-unique', 'label' => 'ImpactUnique']);
        $post->hashtags()->attach($hashtag->id);

        $response = $this->get('/search?search=%23ImpactUnique')->assertOk();
        $response->assertSee('Global hashtag search marker')
            ->assertSee('id="sectionSocialPosts"', false)
            ->assertSee('/search?search=%23ImpactUnique', false);
    }

    public function test_blocking_prevents_feed_visibility_and_interactions(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $author = User::query()->where('email', 'admin@gmail.com')->firstOrFail();
        $viewer = $this->learner();
        $post = $this->makePost($author, ['body' => 'Blocked content marker']);
        ProfessionalBlock::query()->create(['blocker_id' => $viewer->id, 'blocked_id' => $author->id]);

        $this->actingAs($viewer)->get('/')->assertOk()->assertDontSee('Blocked content marker');
        $this->actingAs($viewer)->postJson("/network/posts/{$post->public_id}/reactions", ['type' => 'like'])->assertForbidden();
    }

    public function test_impressions_and_video_sessions_are_deduplicated(): void
    {
        $post = $this->makePost($this->learner());
        $mediaId = DB::table('professional_post_media')->insertGetId([
            'public_id' => (string) Str::uuid(), 'post_id' => $post->id, 'type' => 'video', 'url' => '', 'disk' => 'social', 'path' => 'test.mp4',
            'mime_type' => 'video/mp4', 'size_bytes' => 10, 'status' => 'ready', 'order' => 0, 'created_at' => now(), 'updated_at' => now(),
        ]);
        $mediaPublicId = DB::table('professional_post_media')->where('id', $mediaId)->value('public_id');
        $visitor = (string) Str::uuid();
        $this->postJson("/network/posts/{$post->public_id}/impression", ['visible_ms' => 1500, 'source' => 'feed', 'visitor_id' => $visitor])->assertOk()->assertJsonPath('data.counted', true);
        $this->postJson("/network/posts/{$post->public_id}/impression", ['visible_ms' => 1800, 'source' => 'feed', 'visitor_id' => $visitor])->assertOk()->assertJsonPath('data.counted', false);
        $session = (string) Str::uuid();
        $payload = ['session_id' => $session, 'watched_seconds' => 8, 'duration_seconds' => 10, 'completion_percent' => 80, 'milestones' => [25,50,75], 'source' => 'video', 'visitor_id' => $visitor];
        $this->postJson("/network/posts/{$post->public_id}/media/{$mediaPublicId}/progress", $payload)->assertOk();
        $payload['watched_seconds'] = 10; $payload['completion_percent'] = 100; $payload['milestones'][] = 100;
        $this->postJson("/network/posts/{$post->public_id}/media/{$mediaPublicId}/progress", $payload)->assertOk();

        $this->assertSame(1, DB::table('professional_post_impressions')->where('post_id', $post->id)->count());
        $this->assertSame(1, DB::table('professional_video_views')->where('session_id', $session)->count());
        $this->assertSame(100, (int) DB::table('professional_video_views')->where('session_id', $session)->value('completion_percent'));
    }

    public function test_event_polling_resolves_services_and_legacy_impression_ids_are_safe(): void
    {
        $post = $this->makePost($this->learner());

        $this->getJson('/network/events?after=0')
            ->assertOk()
            ->assertJsonPath('success', true)
            ->assertJsonStructure(['data', 'meta' => ['last_event_id']]);

        $this->postJson("/network/posts/{$post->public_id}/impression", [
            'visible_ms' => 1000,
            'source' => 'feed',
            'visitor_id' => '1724249253000-acde1234',
        ])->assertOk()->assertJsonPath('success', true);

        $this->postJson("/network/posts/{$post->public_id}/impression", [
            'visible_ms' => 1000,
            'source' => 'feed',
            'visitor_id' => '<unsafe visitor token>',
        ])->assertUnprocessable()->assertJsonValidationErrors('visitor_id');
    }

    public function test_feed_seeds_polling_with_the_latest_known_event_cursor(): void
    {
        $event = ProfessionalSocialEvent::query()->create([
            'event_type' => 'PostCountersUpdated',
            'actor_id' => $this->learner()->id,
            'visibility' => 'public',
            'payload' => ['marker' => 'cursor-baseline'],
        ]);

        $this->getJson('/network/feed/data?tab=latest')
            ->assertOk()
            ->assertJsonPath('data.lastEventId', $event->id);

        $source = file_get_contents(resource_path('js/react-home/app.tsx'));
        $this->assertStringContainsString('useRef(initial.lastEventId||0)', $source);
    }

    public function test_local_multipart_upload_resumes_and_attaches_to_a_post(): void
    {
        Storage::fake('social');
        config()->set('filesystems.social_upload_disk', 'social');
        config()->set('filesystems.disks.social.driver', 'local');
        $user = $this->learner();
        $content = "%PDF-1.4\n1 0 obj\n<<>>\nendobj\n%%EOF";
        $uploads = app(SocialMultipartUploadService::class);
        $session = $uploads->create($user, ['filename' => 'evidence.pdf', 'mime_type' => 'application/pdf', 'size_bytes' => strlen($content)]);
        $model = \App\Models\ProfessionalMediaUpload::query()->where('public_id', $session['public_id'])->firstOrFail();
        $uploads->part($user, $model, 1, UploadedFile::fake()->createWithContent('chunk.part', $content));
        $uploads->complete($user, $model->fresh());
        $post = $this->makePost($user);
        app(SocialMediaService::class)->attachCompletedUploads($post, $user->id, [$session['public_id']]);

        $media = $post->media()->firstOrFail();
        $this->assertSame('document', $media->type);
        $this->assertSame('ready', $media->status);
        Storage::disk('social')->assertExists($media->path);
    }

    public function test_scheduled_publication_command_preserves_state_transition(): void
    {
        $post = $this->makePost($this->learner(), ['body' => 'Scheduled marker', 'lifecycle_status' => 'scheduled', 'scheduled_at' => now()->subMinute(), 'published_at' => null]);
        $this->artisan('social:publish-scheduled')->assertSuccessful();
        $this->assertSame('published', $post->fresh()->lifecycle_status);
        $this->assertNotNull($post->fresh()->published_at);
        $this->assertDatabaseHas('professional_social_events', ['event_type' => 'PostPublished', 'subject_id' => $post->id]);
    }

    public function test_ajax_scheduled_post_creation_does_not_try_to_render_it_in_the_public_feed(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $user = $this->learner();
        $response = $this->actingAs($user)->withHeaders(['Idempotency-Key' => (string) Str::uuid()])->postJson('/network/posts', [
            'body' => 'Scheduled through the composer', 'visibility' => 'public', 'comments_enabled' => 1,
            'scheduled_at' => now()->addHour()->toDateTimeString(),
        ]);

        $response->assertCreated()->assertJsonPath('data.post.lifecycle_status', 'scheduled')->assertJsonPath('html.post', '');
        $this->assertDatabaseHas('professional_posts', ['body' => 'Scheduled through the composer', 'lifecycle_status' => 'scheduled']);
    }

    public function test_author_can_save_review_and_publish_a_draft(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $user = $this->learner();
        $response = $this->actingAs($user)->withHeaders(['Idempotency-Key' => (string) Str::uuid()])->postJson('/network/posts', [
            'body' => 'Private draft acceptance marker', 'visibility' => 'public', 'comments_enabled' => 1, 'lifecycle_status' => 'draft',
        ])->assertCreated()->assertJsonPath('data.post.lifecycle_status', 'draft')->assertJsonPath('html.post', '');
        $publicId = $response->json('data.post.public_id');

        $this->actingAs($user)->get('/')->assertOk()->assertDontSee('Private draft acceptance marker');
        $this->actingAs($user)->get('/?tab=drafts')->assertOk()->assertSee('Private draft acceptance marker');
        $this->actingAs($user)->postJson("/network/posts/{$publicId}/publish")->assertOk()->assertJsonPath('data.published', true);
        $this->get('/?tab=latest')->assertOk()->assertSee('Private draft acceptance marker');
    }

    public function test_api_feed_uses_public_ids_and_visibility_rules(): void
    {
        $author = $this->learner();
        $public = $this->makePost($author, ['body' => 'API public marker']);
        $this->makePost($author, ['body' => 'API private marker', 'visibility' => 'private']);
        $headers = ['x-api-key' => getMobileAppGeneralSettings('api_key')];

        $response = $this->withHeaders($headers)->getJson('/api/v2/feed?tab=latest')->assertOk()->assertJsonPath('success', true);
        $this->assertStringContainsString('API public marker', $response->getContent());
        $this->assertStringNotContainsString('API private marker', $response->getContent());
        $this->withHeaders($headers)->getJson('/api/v2/posts/'.$public->public_id)->assertOk()->assertJsonPath('data.public_id', $public->public_id);
    }

    public function test_creator_social_analytics_render_aggregated_metrics(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $author = $this->learner();
        $post = $this->makePost($author, ['reactions_count' => 2, 'comments_count' => 1, 'shares_count' => 1]);
        DB::table('professional_post_impressions')->insert([
            'post_id' => $post->id, 'visitor_hash' => hash('sha256', 'analytics-visitor'),
            'view_key' => hash('sha256', 'analytics-view-key'), 'source' => 'feed', 'visible_ms' => 1800, 'created_at' => now(),
        ]);

        $this->actingAs($author)->get('/network/analytics/me')
            ->assertOk()
            ->assertSee(trans('social.analytics'))
            ->assertSee($post->body);
    }

    public function test_inertia_analytics_pilot_falls_back_to_blade_while_disabled(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $author = $this->learner();

        $this->actingAs($author)
            ->get('/panel/professional/social-analytics-v2')
            ->assertRedirect('/network/analytics/me');
    }

    public function test_inertia_analytics_pilot_exposes_only_explicit_dtos_when_enabled(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $author = $this->learner();
        $post = $this->makePost($author, ['body' => 'Inertia analytics DTO marker']);
        $this->setFeatures(['react_frontend_pilot' => true, 'inertia_panel_pilot' => true, 'react_social_analytics' => true]);

        $response = $this->actingAs($author)->get('/panel/professional/social-analytics-v2');

        $response->assertOk()->assertInertia(fn (AssertableInertia $page) => $page
            ->component('SocialAnalytics')
            ->where('auth.username', $author->username)
            ->where('permissions.viewSocialAnalytics', true)
            ->where('posts.data.0.publicId', $post->public_id)
            ->has('totals')
            ->has('retention')
            ->has('sources'));

        $payload = $response->getContent();
        $this->assertStringNotContainsString($author->email, $payload);
        $this->assertStringNotContainsString('password', $payload);
        $this->assertStringNotContainsString('remember_token', $payload);
    }

    private function setFeatures(array $changes): void
    {
        $setting = Setting::query()->where('name', Setting::$featuresName)->firstOrFail();
        $features = array_merge(Setting::getFeaturesSettings(), $changes);
        SettingTranslation::query()
            ->where('setting_id', $setting->id)
            ->where('locale', Setting::$defaultSettingsLocale)
            ->update(['value' => json_encode($features)]);
        Cache::forget('settings.'.Setting::$featuresName);
        Setting::$features = null;
    }

    private function learner(): User
    {
        return User::query()->where('email', 'user@gmail.com')->firstOrFail();
    }

    private function makePost(User $author, array $overrides = []): ProfessionalPost
    {
        return ProfessionalPost::query()->create(array_merge([
            'author_id' => $author->id, 'body' => 'Social acceptance post', 'post_type' => 'post', 'visibility' => 'public',
            'status' => 'published', 'lifecycle_status' => 'published', 'comments_enabled' => true, 'media_status' => 'none',
            'language' => 'en', 'published_at' => now(), 'last_activity_at' => now(),
        ], $overrides));
    }
}
