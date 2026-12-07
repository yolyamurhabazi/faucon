<?php

namespace Tests\Feature;

use App\Models\Role;
use App\Http\Middleware\SerializeWindowsBladeCompilation;
use App\Support\WindowsSafeFilesystem;
use App\User;
use Illuminate\Foundation\Testing\DatabaseTransactions;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Hash;
use Illuminate\Support\Facades\Mail;
use Illuminate\Support\Facades\Password;
use Tests\TestCase;

class PasswordRecoveryExperienceTest extends TestCase
{
    use DatabaseTransactions;

    public function test_forgot_password_opens_inside_the_public_authentication_modal(): void
    {
        $this->get('/forget-password')
            ->assertRedirect('/?auth=forgot');

        $this->get('/?auth=forgot')
            ->assertOk()
            ->assertSee('auth-access-modal is-open', false)
            ->assertSee('data-mode="forgot"', false)
            ->assertSee('data-auth-panel="forgot"', false)
            ->assertSee('data-password-forgot-form', false)
            ->assertSee('data-auth-panel="reset"', false)
            ->assertDontSee('auth-access-page', false);
    }

    public function test_password_recovery_is_ajax_generic_and_stores_only_a_hashed_token(): void
    {
        $user = $this->recoveryUser('forgot-modal-' . uniqid() . '@example.com');
        $rawToken = null;

        Mail::shouldReceive('send')
            ->once()
            ->withArgs(function ($views, $data, $callback) use (&$rawToken, $user) {
                $rawToken = $data['token'] ?? null;

                return is_array($views)
                    && ($data['email'] ?? null) === $user->email
                    && is_callable($callback);
            });

        $response = $this->withHeaders(['X-Auth-Modal' => '1'])->postJson('/forget-password', [
            'type' => 'email',
            'email' => $user->email,
        ]);

        $response->assertOk()
            ->assertJsonPath('success', true)
            ->assertJsonPath('data.auth_mode', 'forgot')
            ->assertJsonPath('message', trans('auth.password_reset_generic_response'));

        $this->assertNotEmpty($rawToken);
        $storedToken = DB::table('password_resets')->where('email', $user->email)->value('token');
        $this->assertNotSame($rawToken, $storedToken);
        $this->assertTrue(Password::broker()->tokenExists($user, $rawToken));
    }

    public function test_unknown_email_receives_the_same_safe_ajax_response(): void
    {
        Mail::fake();

        $this->withHeaders(['X-Auth-Modal' => '1'])->postJson('/forget-password', [
            'type' => 'email',
            'email' => 'unknown-' . uniqid() . '@example.com',
        ])->assertOk()
            ->assertJsonPath('success', true)
            ->assertJsonPath('data.auth_mode', 'forgot')
            ->assertJsonPath('message', trans('auth.password_reset_generic_response'));
    }

    public function test_invalid_ajax_request_returns_inline_validation_errors(): void
    {
        $this->withHeaders(['X-Auth-Modal' => '1'])->postJson('/forget-password', [
            'type' => 'email',
            'email' => 'not-an-email',
        ])->assertUnprocessable()
            ->assertJsonValidationErrors('email');
    }

    public function test_password_recovery_failure_message_is_translated_in_supported_languages(): void
    {
        foreach (['fr', 'en'] as $locale) {
            app()->setLocale($locale);
            $this->assertNotSame('auth.failed_send_email', trans('auth.failed_send_email'));
        }
    }

    public function test_mail_failure_returns_a_controlled_error_and_removes_the_token(): void
    {
        $user = $this->recoveryUser('failed-mail-' . uniqid() . '@example.com');
        Mail::shouldReceive('send')->once()->andThrow(new \RuntimeException('Simulated mail failure'));

        $this->withHeaders(['X-Auth-Modal' => '1'])->postJson('/forget-password', [
            'type' => 'email',
            'email' => $user->email,
        ])->assertStatus(503)
            ->assertJsonPath('success', false)
            ->assertJsonPath('message', trans('auth.failed_send_email'));

        $this->assertDatabaseMissing('password_resets', ['email' => $user->email]);
    }

    public function test_valid_reset_link_opens_the_modal_and_changes_the_password_once(): void
    {
        $user = $this->recoveryUser('reset-modal-' . uniqid() . '@example.com');
        $token = Password::broker()->createToken($user);

        $this->get('/reset-password/' . $token . '?email=' . urlencode($user->email))
            ->assertRedirect('/?auth=reset');

        $this->get('/?auth=reset')
            ->assertOk()
            ->assertSee('auth-access-modal is-open', false)
            ->assertSee('data-mode="reset"', false)
            ->assertSee('data-password-reset-form', false)
            ->assertSee('value="' . $user->email . '"', false)
            ->assertSee('value="' . $token . '"', false);

        $response = $this->withHeaders(['X-Auth-Modal' => '1'])->postJson('/reset-password', [
            'email' => $user->email,
            'rs_token' => $token,
            'password' => 'new-secure-password',
            'password_confirmation' => 'new-secure-password',
        ]);

        $response->assertOk()
            ->assertJsonPath('success', true)
            ->assertJsonPath('data.redirect_url', url('/?auth=login'));

        $this->assertTrue(Hash::check('new-secure-password', $user->fresh()->password));
        $this->assertFalse(Password::broker()->tokenExists($user->fresh(), $token));
        $this->assertNull(session('passwordResetModal'));
    }

    public function test_windows_filesystem_handles_existing_and_concurrent_compiled_views(): void
    {
        if (DIRECTORY_SEPARATOR !== '\\') {
            $this->markTestSkipped('Windows-specific compiled view protection.');
        }

        $filesystem = app('files');
        $this->assertInstanceOf(WindowsSafeFilesystem::class, $filesystem);
        $this->assertContains(
            SerializeWindowsBladeCompilation::class,
            app('router')->getMiddlewareGroups()['web']
        );

        $path = storage_path('framework/views/windows-safe-filesystem-test.php');
        $filesystem->put($path, '<?php echo "same";');
        $handle = fopen($path, 'rb');

        try {
            $filesystem->replace($path, '<?php echo "same";');
        } finally {
            if (is_resource($handle)) {
                fclose($handle);
            }
        }

        $filesystem->replace($path, '<?php echo "updated";');
        $this->assertSame('<?php echo "updated";', $filesystem->get($path));
        $filesystem->delete($path);
    }

    private function recoveryUser(string $email): User
    {
        return User::query()->create([
            'full_name' => 'Password Recovery User',
            'role_name' => Role::$user,
            'role_id' => Role::getUserRoleId(),
            'email' => $email,
            'password' => Hash::make('old-password'),
            'status' => User::$active,
            'created_at' => time(),
        ]);
    }
}
