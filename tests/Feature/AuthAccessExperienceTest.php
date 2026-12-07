<?php

namespace Tests\Feature;

use App\User;
use App\Models\Role;
use App\Models\Verification;
use App\Notifications\SendVerificationEmailCode;
use Illuminate\Foundation\Testing\DatabaseTransactions;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Hash;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Notification;
use Illuminate\Support\Facades\Schema;
use Illuminate\Support\Facades\URL;
use Tests\TestCase;

class AuthAccessExperienceTest extends TestCase
{
    use DatabaseTransactions;

    public function test_direct_login_redirects_to_the_public_modal_experience(): void
    {
        $this->get('/login')
            ->assertRedirect('/?auth=login');

        $this->get('/?auth=login')
            ->assertOk()
            ->assertSee('data-public-discovery-shell', false)
            ->assertSee('auth-access-modal is-open', false)
            ->assertSee('data-mode="login"', false)
            ->assertSee('data-auto-open="true"', false)
            ->assertSee('FAUCON TECH')
            ->assertSee('/assets/brand/faucon-tech-logo.png', false)
            ->assertSee('href="/google"', false)
            ->assertSee('href="/github"', false)
            ->assertSee(trans('auth_access.continue_with_google'))
            ->assertSee(trans('auth_access.continue_with_github'))
            ->assertSee(trans('auth_access.professional_email'))
            ->assertSee('data-auth-modal-root', false)
            ->assertSee('name="redirect" value="/"', false)
            ->assertDontSee('auth-access-page', false);
    }

    public function test_faucon_tech_brand_assets_are_configured_for_every_surface(): void
    {
        $this->assertSame('FAUCON TECH', getGeneralSettings('site_name'));
        $this->assertSame('/assets/brand/faucon-tech-logo.png', getGeneralSettings('logo'));
        $this->assertSame('/assets/brand/faucon-tech-logo-white.png', getGeneralSettings('dark_mode_logo'));
        $this->assertSame('/assets/brand/faucon-tech-favicon.png', getGeneralSettings('fav_icon'));

        foreach ([
            'faucon-tech-logo.png',
            'faucon-tech-logo-white.png',
            'faucon-tech-mark.png',
            'faucon-tech-mark-white.png',
            'faucon-tech-favicon.png',
        ] as $asset) {
            $this->assertFileExists(public_path("assets/brand/{$asset}"));
        }
    }

    public function test_registration_also_offers_google_and_github(): void
    {
        $this->get('/register')->assertRedirect('/?auth=register');

        $this->get('/?auth=register')
            ->assertOk()
            ->assertSee('auth-access-modal is-open', false)
            ->assertSee('data-mode="register"', false)
            ->assertSee('href="/google"', false)
            ->assertSee('href="/github"', false)
            ->assertSee(trans('auth_access.continue_with_google'))
            ->assertSee(trans('auth_access.continue_with_github'));
    }

    public function test_public_pages_embed_the_login_and_registration_modal_without_changing_links(): void
    {
        $this->get('/')
            ->assertOk()
            ->assertSee('data-auth-modal-root', false)
            ->assertSee('data-auth-panel="login"', false)
            ->assertSee('data-auth-panel="register"', false)
            ->assertSee('data-auth-panel="verification"', false)
            ->assertSee('data-verification-form', false)
            ->assertSee('data-verification-resend', false)
            ->assertSee('name="code[4]"', false)
            ->assertSee('data-auth-switch="register"', false)
            ->assertSee('href="/login"', false)
            ->assertSee('href="/register"', false);
    }

    public function test_modal_registration_verification_and_resend_are_fully_ajax(): void
    {
        config()->set('mail.verification_enabled', false);
        $email = 'modal-register-' . uniqid() . '@example.com';

        $registration = $this->withHeaders(['X-Auth-Modal' => '1'])->postJson('/register', [
            'account_type' => 'user',
            'email' => $email,
            'full_name' => 'Modal Verification User',
            'password' => 'modal-verification-password',
            'password_confirmation' => 'modal-verification-password',
            'term' => '1',
        ]);

        $registration->assertCreated()
            ->assertJsonPath('success', true)
            ->assertJsonPath('data.auth_mode', 'verification')
            ->assertJsonPath('data.username', 'email')
            ->assertJsonPath('data.usernameValue', $email)
            ->assertJsonMissingPath('data.redirect_url');

        $user = User::query()->where('email', $email)->firstOrFail();
        $verification = Verification::query()->where('user_id', $user->id)->firstOrFail();
        $this->assertSame(User::$pending, $user->status);
        $this->assertGuest();

        $this->withHeaders(['X-Auth-Modal' => '1'])->postJson('/verification', [
            'username' => 'email',
            'usernameValue' => $email,
            'code' => ['0', '0', '0', '0', '0'],
        ])->assertUnprocessable()->assertJsonValidationErrors('code');

        $oldCode = (string) $verification->code;
        $verification->update(['created_at' => time() - 3600]);
        $this->withHeaders(['X-Auth-Modal' => '1'])->postJson('/verification/resend')
            ->assertOk()
            ->assertJsonPath('success', true)
            ->assertJsonPath('data.auth_mode', 'verification');

        $verification->refresh();
        $this->assertNotSame($oldCode, (string) $verification->code);

        $confirmed = $this->withHeaders(['X-Auth-Modal' => '1'])->postJson('/verification', [
            'username' => 'email',
            'usernameValue' => $email,
            'code' => str_split((string) $verification->code),
        ]);

        $confirmed->assertOk()
            ->assertJsonPath('success', true)
            ->assertJsonPath('data.redirect_url', url('/'));
        $this->assertAuthenticatedAs($user);
        $this->assertSame(User::$active, $user->fresh()->status);
        $this->assertNotNull($verification->fresh()->verified_at);
        $this->assertNull(session('verificationId'));
    }

    public function test_pending_login_switches_to_verification_without_losing_the_ajax_session(): void
    {
        config()->set('mail.verification_enabled', false);
        $email = 'pending-modal-login-' . uniqid() . '@example.com';
        $user = User::query()->create([
            'full_name' => 'Pending Modal Login',
            'role_name' => Role::$user,
            'role_id' => Role::getUserRoleId(),
            'email' => $email,
            'password' => Hash::make('pending-modal-password'),
            'status' => User::$pending,
            'created_at' => time(),
        ]);

        $login = $this->withHeaders(['X-Auth-Modal' => '1'])->postJson('/login', [
            'type' => 'email',
            'email' => $email,
            'password' => 'pending-modal-password',
        ]);

        $login->assertOk()
            ->assertJsonPath('success', true)
            ->assertJsonPath('data.auth_mode', 'verification')
            ->assertJsonPath('data.usernameValue', $email)
            ->assertJsonMissingPath('data.redirect_url');
        $this->assertGuest();

        $verification = Verification::query()->where('user_id', $user->id)->firstOrFail();
        $this->withHeaders(['X-Auth-Modal' => '1'])->postJson('/verification', [
            'username' => 'email',
            'usernameValue' => $email,
            'code' => str_split((string) $verification->code),
        ])->assertOk()->assertJsonPath('data.redirect_url', url('/'));

        $this->assertAuthenticatedAs($user);
        $this->assertSame(User::$active, $user->fresh()->status);
    }

    public function test_direct_verification_route_opens_the_modern_form_inside_the_public_modal(): void
    {
        $email = 'direct-verification-' . uniqid() . '@example.com';
        $user = User::query()->create([
            'full_name' => 'Direct Verification User',
            'role_name' => Role::$user,
            'role_id' => Role::getUserRoleId(),
            'email' => $email,
            'password' => Hash::make('direct-verification-password'),
            'status' => User::$pending,
            'created_at' => time(),
        ]);
        $verification = Verification::query()->create([
            'user_id' => $user->id,
            'email' => $email,
            'code' => '48371',
            'created_at' => time(),
            'expired_at' => time() + Verification::EXPIRE_TIME,
        ]);

        $this->withSession(['verificationId' => $verification->id])
            ->get('/login')
            ->assertRedirect('/?auth=verification');

        $this->withSession(['verificationId' => $verification->id])
            ->get('/verification')
            ->assertRedirect('/?auth=verification');

        $this->get('/?auth=verification')
            ->assertOk()
            ->assertSee('data-public-discovery-shell', false)
            ->assertSee('auth-access-modal is-open', false)
            ->assertSee('data-mode="verification"', false)
            ->assertSee('value="'.$email.'" data-verification-value', false)
            ->assertSee('auth-verification-steps', false)
            ->assertSee('data-verification-form', false)
            ->assertSee('type="submit"', false)
            ->assertSee('autocomplete="one-time-code"', false)
            ->assertSee('name="code[4]"', false)
            ->assertSee('method="post" action="/verification/resend"', false)
            ->assertSee('data-verification-resend', false)
            ->assertDontSee('js-submit-verification-form-btn', false);
    }

    public function test_resend_still_works_as_a_classic_post_without_javascript(): void
    {
        config()->set('mail.verification_enabled', false);
        $email = 'classic-resend-' . uniqid() . '@example.com';
        $user = User::query()->create([
            'full_name' => 'Classic Resend User',
            'role_name' => Role::$user,
            'role_id' => Role::getUserRoleId(),
            'email' => $email,
            'password' => Hash::make('classic-resend-password'),
            'status' => User::$pending,
            'created_at' => time(),
        ]);
        $verification = Verification::query()->create([
            'user_id' => $user->id,
            'email' => $email,
            'code' => '48371',
            'created_at' => time() - 3600,
            'expired_at' => time() + Verification::EXPIRE_TIME,
        ]);

        $this->withSession(['verificationId' => $verification->id])
            ->post('/verification/resend')
            ->assertRedirect('/?auth=verification')
            ->assertSessionHas('toast.status', 'success');

        $this->assertNotSame('48371', (string) $verification->fresh()->code);
    }

    public function test_classic_public_pages_use_only_the_minimal_copyright_footer(): void
    {
        $this->get('/contact')
            ->assertOk()
            ->assertSee('minimal-platform-footer', false)
            ->assertSee(trans('auth_access.all_rights_reserved'))
            ->assertDontSee('theme-footer-1', false)
            ->assertDontSee('theme-footer-2', false);
    }

    public function test_invalid_ajax_login_returns_inline_validation_errors(): void
    {
        $user = User::query()->whereNotNull('email')->firstOrFail();

        $this->postJson('/login', [
            'type' => 'email',
            'email' => $user->email,
            'password' => 'definitely-not-the-password',
        ])->assertUnprocessable()
            ->assertJsonValidationErrors('email');
    }

    public function test_successful_ajax_login_returns_a_redirect_contract(): void
    {
        $user = User::query()
            ->where('role_name', 'user')
            ->whereNotNull('email')
            ->firstOrFail();

        $user->update([
            'password' => Hash::make('auth-modal-password'),
            'status' => User::$active,
            'ban' => false,
            'logged_count' => 0,
        ]);

        $response = $this->withHeaders(['X-Auth-Modal' => '1'])->postJson('/login', [
            'type' => 'email',
            'email' => $user->email,
            'password' => 'auth-modal-password',
        ]);

        $response->assertOk()
            ->assertJsonPath('success', true)
            ->assertJsonPath('data.redirect_url', url('/'));

        $this->assertAuthenticatedAs($user);
    }

    public function test_github_oauth_storage_and_routes_are_available(): void
    {
        $this->assertTrue(Schema::hasColumn('users', 'github_id'));

        $redirectRoute = app('router')->getRoutes()->match(Request::create('/github', 'GET'));
        $callbackRoute = app('router')->getRoutes()->match(Request::create('/github/callback', 'GET'));

        $this->assertSame('App\\Http\\Controllers\\Auth\\SocialiteController@redirectToGithub', $redirectRoute->getActionName());
        $this->assertSame('App\\Http\\Controllers\\Auth\\SocialiteController@handleGithubCallback', $callbackRoute->getActionName());
    }

    public function test_verification_email_delivery_uses_an_explicit_safe_switch(): void
    {
        Notification::fake();

        $verification = Verification::query()->create([
            'email' => 'verification-test@example.com',
            'code' => '48371',
            'created_at' => time(),
            'expired_at' => time() + Verification::EXPIRE_TIME,
        ]);

        config()->set('mail.verification_enabled', false);
        $verification->sendEmailCode();
        Notification::assertNothingSent();

        config()->set('mail.verification_enabled', true);
        $verification->sendEmailCode();
        Notification::assertSentTo($verification, SendVerificationEmailCode::class);
    }

    public function test_verification_email_has_brand_code_signed_action_and_plain_text_fallback(): void
    {
        app()->setLocale('fr');

        $verification = Verification::query()->create([
            'email' => 'email-template-test@example.com',
            'code' => '57391',
            'created_at' => time(),
            'expired_at' => time() + Verification::EXPIRE_TIME,
        ]);

        $mail = (new SendVerificationEmailCode($verification))->toMail($verification);
        $confirm = $mail->viewData['confirm'];
        $html = (string) $mail->render();
        $signatureRequest = Request::create($confirm['action_url'], 'GET');

        $this->assertTrue(URL::hasValidSignature($signatureRequest));
        $this->assertStringContainsString('57391', $html);
        $this->assertStringContainsString(trans('auth.email_verification_action'), $html);
        $this->assertStringContainsString('email-code-box', $html);
        $this->assertStringContainsString('alt="FAUCON TECH"', $html);
        $this->assertStringContainsString('signature=', $html);
        $this->assertSame('design_1.web.emails.confirmCode_text', $mail->view['text']);
        $this->assertStringNotContainsString('57391', $confirm['action_url']);
    }

    public function test_signed_email_link_verifies_and_activates_the_account(): void
    {
        $email = 'signed-verification-' . uniqid() . '@example.com';
        $user = User::query()->create([
            'full_name' => 'Signed Verification User',
            'role_name' => Role::$user,
            'role_id' => Role::getUserRoleId(),
            'email' => $email,
            'password' => Hash::make('signed-verification-password'),
            'status' => User::$pending,
            'created_at' => time(),
        ]);

        $verification = Verification::query()->create([
            'user_id' => $user->id,
            'email' => $email,
            'code' => '62841',
            'created_at' => time(),
            'expired_at' => time() + Verification::EXPIRE_TIME,
        ]);

        $signedUrl = URL::temporarySignedRoute(
            'verification.email.confirm',
            now()->addMinutes(30),
            ['verification' => $verification->id]
        );

        $this->get($signedUrl)->assertRedirect(url('/panel'));

        $this->assertAuthenticatedAs($user);
        $this->assertSame(User::$active, $user->fresh()->status);
        $this->assertNotNull($verification->fresh()->verified_at);
    }

    public function test_tampered_email_confirmation_link_is_rejected(): void
    {
        $verification = Verification::query()->create([
            'email' => 'tampered-link-test@example.com',
            'code' => '74126',
            'created_at' => time(),
            'expired_at' => time() + Verification::EXPIRE_TIME,
        ]);

        $signedUrl = URL::temporarySignedRoute(
            'verification.email.confirm',
            now()->addMinutes(30),
            ['verification' => $verification->id]
        );

        $this->get($signedUrl . '&tampered=1')->assertForbidden();
        $this->assertNull($verification->fresh()->verified_at);
    }

    public function test_password_reset_email_uses_the_shared_brand_and_secure_action(): void
    {
        app()->setLocale('fr');

        $resetUrl = url('/reset-password/template-test-token') . '?email=reset-template%40example.com';
        $html = view('design_1.web.emails.password_verify', [
            'generalSettings' => getGeneralSettings(),
            'email' => 'reset-template@example.com',
            'resetUrl' => $resetUrl,
            'expiresInMinutes' => 60,
        ])->render();

        $this->assertStringContainsString('alt="FAUCON TECH"', $html);
        $this->assertStringContainsString(trans('auth.email_password_reset_action'), $html);
        $this->assertStringContainsString($resetUrl, $html);
        $this->assertStringContainsString(trans('auth.email_password_reset_expires', ['minutes' => 60]), $html);
    }

    public function test_expired_password_reset_link_is_rejected(): void
    {
        $user = User::query()->whereNotNull('email')->firstOrFail();
        $token = 'expired-reset-' . uniqid();
        $expiresInMinutes = (int) config('auth.passwords.users.expire', 60);

        DB::table('password_resets')->where('email', $user->email)->delete();
        DB::table('password_resets')->insert([
            'email' => $user->email,
            'token' => $token,
            'created_at' => now()->subMinutes($expiresInMinutes + 1),
        ]);

        $this->get('/reset-password/' . $token . '?email=' . urlencode($user->email))
            ->assertNotFound();
    }
}
