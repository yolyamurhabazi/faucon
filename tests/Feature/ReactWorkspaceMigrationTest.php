<?php

namespace Tests\Feature;

use App\Http\Middleware\SessionValidity;
use App\Models\ProfessionalConversation;
use App\Models\ProfessionalMessage;
use App\Models\ProfessionalPost;
use App\Models\Setting;
use App\Models\Translation\SettingTranslation;
use App\Support\ReactModules;
use App\User;
use Illuminate\Foundation\Testing\DatabaseTransactions;
use Illuminate\Support\Facades\Cache;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Str;
use Inertia\Testing\AssertableInertia as AssertableInertia;
use Tests\TestCase;

class ReactWorkspaceMigrationTest extends TestCase
{
    use DatabaseTransactions;

    protected function setUp(): void
    {
        parent::setUp();
        $this->withoutMiddleware(SessionValidity::class);
        $this->setFeatures(array_fill_keys(array_merge([
            'react_frontend_pilot', 'professional_network', 'social_feed_v2', 'social_video', 'social_realtime',
            'professional_projects', 'professional_messaging', 'freelance_marketplace',
        ], ReactModules::FLAGS), true));
    }

    protected function tearDown(): void
    {
        Cache::forget('settings.'.Setting::$featuresName);
        Setting::$features = null;
        parent::tearDown();
    }

    public function test_home_mounts_react_feed_and_keeps_classic_fallback(): void
    {
        $this->get('/')->assertOk()
            ->assertSee('react-home-feed-root', false)
            ->assertSee('react-home-feed-data', false)
            ->assertSee('/build/assets/', false)
            ->assertDontSee('social_network.min.js', false);

        $this->get('/?react=0')->assertOk()
            ->assertSee('data-social-network', false)
            ->assertDontSee('react-home-feed-root', false);
    }

    public function test_structured_feed_uses_public_dtos_without_private_identity(): void
    {
        $user = $this->learner();
        $response = $this->actingAs($user)->getJson('/network/feed/data?tab=latest');
        $response->assertOk()->assertJsonStructure([
            'data' => ['tab', 'posts', 'nextCursor', 'hasMore', 'stories', 'discovery', 'publisherOptions', 'skills', 'viewer', 'labels', 'endpoints'],
        ]);
        $this->assertStringNotContainsString($user->email, $response->getContent());
        $this->assertStringNotContainsString('password', $response->getContent());
    }

    public function test_post_detail_uses_react_and_preserves_blade_fallback(): void
    {
        $user = $this->learner();
        $post = ProfessionalPost::query()->create([
            'author_id' => $user->id,
            'body' => 'React detail publication',
            'post_type' => 'post',
            'visibility' => 'public',
            'language' => 'fr',
            'comments_enabled' => true,
            'status' => 'published',
            'lifecycle_status' => 'published',
            'published_at' => now(),
            'last_activity_at' => now(),
        ]);

        $this->get('/network/posts/'.$post->public_id)->assertOk()
            ->assertSee('react-post-detail-root', false)
            ->assertSee('react-post-detail-data', false)
            ->assertDontSee('social_network.min.js', false);

        $this->get('/network/posts/'.$post->public_id.'?react=0')->assertOk()
            ->assertSee('data-social-network', false)
            ->assertSee('React detail publication')
            ->assertDontSee('react-post-detail-root', false);
    }

    public function test_panel_modules_render_their_inertia_pages_and_support_blade_bypass(): void
    {
        $user = $this->learner();
        $routes = [
            '/panel/professional' => 'ProfessionalDashboard',
            '/panel/professional/projects' => 'ProfessionalProjects',
            '/panel/professional/messages' => 'ProfessionalMessages',
            '/panel/freelance' => 'FreelanceWorkspace',
        ];
        foreach ($routes as $route => $component) {
            $this->actingAs($user)->get($route)->assertOk()->assertInertia(fn (AssertableInertia $page) => $page
                ->component($component)->where('auth.username', $user->username)->has('permissions')->has('features'));
        }

        $this->actingAs($user)->get('/panel/professional/projects?react=0')->assertOk()->assertSee('Project title');
        $this->actingAs($user)->get('/panel/professional/messages?react=0')->assertOk()->assertSee(trans('professional.messages'));
    }

    public function test_react_message_response_exposes_public_identifier_and_is_idempotent(): void
    {
        $user = $this->learner();
        $conversation = $user->professionalConversations()->first();
        if (!$conversation) {
            $other = User::query()->whereKeyNot($user->id)->firstOrFail();
            $conversation = ProfessionalConversation::query()->create(['type' => 'direct', 'created_by' => $user->id]);
            $conversation->participants()->attach([$user->id => ['role' => 'owner'], $other->id => ['role' => 'member']]);
        }
        $key = (string) Str::uuid();
        $before = ProfessionalMessage::query()->where('conversation_id', $conversation->id)->count();
        $first = $this->actingAs($user)->withHeaders(['Idempotency-Key' => $key])->postJson('/panel/professional/messages/'.$conversation->public_id, ['body' => 'React secure message']);
        $first->assertCreated()->assertJsonStructure(['data' => ['message' => ['publicId', 'body', 'sentAt', 'mine']]]);
        $this->actingAs($user)->withHeaders(['Idempotency-Key' => $key])->postJson('/panel/professional/messages/'.$conversation->public_id, ['body' => 'React secure message'])->assertCreated();
        $this->assertSame($before + 1, ProfessionalMessage::query()->where('conversation_id', $conversation->id)->count());
        $this->assertStringNotContainsString('message_id', $first->getContent());
    }

    public function test_message_reply_cannot_reference_another_conversation(): void
    {
        $user = $this->learner();
        $other = User::query()->whereKeyNot($user->id)->firstOrFail();
        $target = ProfessionalConversation::query()->create(['type' => 'direct', 'created_by' => $user->id]);
        $target->participants()->attach([$user->id => ['role' => 'owner'], $other->id => ['role' => 'member']]);
        $foreign = ProfessionalConversation::query()->create(['type' => 'direct', 'created_by' => $user->id]);
        $foreign->participants()->attach([$user->id => ['role' => 'owner'], $other->id => ['role' => 'member']]);
        $foreignMessage = ProfessionalMessage::query()->create([
            'conversation_id' => $foreign->id,
            'sender_id' => $other->id,
            'body' => 'Foreign conversation message',
        ]);

        $before = $target->messages()->count();
        $this->actingAs($user)->postJson('/panel/professional/messages/'.$target->public_id, [
            'body' => 'Invalid cross-conversation reply',
            'reply_to_public_id' => $foreignMessage->public_id,
        ])->assertUnprocessable();

        $this->assertSame($before, $target->messages()->count());
    }

    public function test_messenger_overlay_is_available_from_public_and_panel_headers(): void
    {
        $user = $this->learner();

        $this->actingAs($user)->get('/')->assertOk()
            ->assertSee('data-messenger-launcher', false)
            ->assertSee('react-messenger-overlay', false)
            ->assertSee('react-messenger-overlay-data', false);

        $this->actingAs($user)->get('/panel')->assertOk()
            ->assertSee('data-messenger-launcher', false)
            ->assertSee('react-messenger-overlay', false)
            ->assertSee('/panel/professional/messages', false);
    }

    public function test_messenger_workspace_actions_are_authorized_and_functional(): void
    {
        $user = $this->learner();
        $other = User::query()->whereKeyNot($user->id)->where('status', User::$active)->firstOrFail();
        DB::table('professional_connections')->updateOrInsert(
            ['requester_id' => $user->id, 'addressee_id' => $other->id],
            ['status' => 'accepted', 'created_at' => now(), 'updated_at' => now()]
        );
        $conversation = ProfessionalConversation::query()->create(['type' => 'direct', 'created_by' => $user->id]);
        $conversation->participants()->attach([$user->id => ['role' => 'owner'], $other->id => ['role' => 'member']]);
        ProfessionalMessage::query()->create([
            'conversation_id' => $conversation->id,
            'sender_id' => $other->id,
            'body' => 'Unique searchable messenger text',
        ]);

        $workspace = $this->actingAs($user)->getJson('/panel/professional/messages/data');
        $workspace->assertOk()->assertJsonStructure(['data' => [
            'unreadTotal',
            'conversations' => [['publicId', 'type', 'muted', 'archived', 'participants']],
            'activeConversation',
        ]]);
        $this->assertStringNotContainsString($other->email, $workspace->getContent());
        $this->actingAs($user)->getJson('/panel/professional/messages/unread-count')
            ->assertOk()->assertJsonPath('data.unread', fn ($count) => $count >= 1);

        $this->actingAs($user)->getJson('/panel/professional/messages/'.$conversation->public_id.'/search?search=searchable')
            ->assertOk()->assertJsonPath('data.messages.0.body', 'Unique searchable messenger text');

        $this->actingAs($user)->getJson('/panel/professional/messages/recipients?search='.urlencode(mb_substr($other->full_name, 0, 3)))
            ->assertOk()->assertJsonFragment(['username' => $other->username]);

        $this->actingAs($user)->patchJson('/panel/professional/messages/'.$conversation->public_id.'/preferences', ['muted' => true, 'archived' => true])
            ->assertOk()->assertJsonPath('data.muted', true)->assertJsonPath('data.archived', true);
        $this->assertDatabaseHas('professional_conversation_participants', [
            'conversation_id' => $conversation->id,
            'user_id' => $user->id,
        ]);
        $pivot = $conversation->participants()->where('users.id', $user->id)->firstOrFail()->pivot;
        $this->assertNotNull($pivot->muted_until);
        $this->assertNotNull($pivot->archived_at);

        $this->actingAs($user)->postJson('/panel/professional/messages/read-all')->assertOk()->assertJsonPath('data.read', true);
        $this->assertNotNull($conversation->participants()->where('users.id', $user->id)->firstOrFail()->pivot->last_read_at);

        $this->actingAs($user)->postJson('/panel/professional/messages/start/username/'.$other->username)
            ->assertOk()->assertJsonPath('data.conversation_public_id', $conversation->public_id);
    }

    public function test_new_conversations_are_limited_to_existing_contacts(): void
    {
        $user = $this->learner();
        $contact = User::query()->where('email', 'teacher@gmail.com')->firstOrFail();
        $stranger = User::query()->where('status', User::$active)
            ->whereKeyNot($user->id)->whereKeyNot($contact->id)->firstOrFail();

        DB::table('professional_connections')->where(fn ($query) => $query
            ->where('requester_id', $user->id)->where('addressee_id', $stranger->id))
            ->orWhere(fn ($query) => $query->where('requester_id', $stranger->id)->where('addressee_id', $user->id))->delete();
        DB::table('follows')->where(fn ($query) => $query->where('follower', $user->id)->where('user_id', $stranger->id))
            ->orWhere(fn ($query) => $query->where('follower', $stranger->id)->where('user_id', $user->id))->delete();

        DB::table('professional_connections')->updateOrInsert(
            ['requester_id' => $user->id, 'addressee_id' => $contact->id],
            ['status' => 'accepted', 'created_at' => now(), 'updated_at' => now()]
        );

        $this->actingAs($user)->getJson('/panel/professional/messages/recipients?search='.$contact->username)
            ->assertOk()->assertJsonFragment(['username' => $contact->username]);
        $this->actingAs($user)->getJson('/panel/professional/messages/recipients?search='.$stranger->username)
            ->assertOk()->assertJsonMissing(['username' => $stranger->username]);
        $this->actingAs($user)->postJson('/panel/professional/messages/start/username/'.$stranger->username)
            ->assertForbidden();
    }

    private function setFeatures(array $changes): void
    {
        $setting = Setting::query()->where('name', Setting::$featuresName)->firstOrFail();
        $features = array_merge(Setting::getFeaturesSettings(), $changes);
        SettingTranslation::query()->where('setting_id', $setting->id)->where('locale', Setting::$defaultSettingsLocale)
            ->update(['value' => json_encode($features)]);
        Cache::forget('settings.'.Setting::$featuresName);
        Setting::$features = null;
    }

    private function learner(): User
    {
        return User::query()->where('email', 'user@gmail.com')->firstOrFail();
    }
}
