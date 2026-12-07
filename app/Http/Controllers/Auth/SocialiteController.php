<?php

namespace App\Http\Controllers\Auth;

use App\Http\Controllers\Controller;
use App\Models\Role;
use Illuminate\Http\Request;
use Laravel\Socialite\Facades\Socialite;
use Illuminate\Support\Facades\Auth;
use Illuminate\Support\Facades\Config;
use Exception;
use App\User;

class SocialiteController extends Controller
{

    public function __construct()
    {
        $settings = getFeaturesSettings();

        Config::set('services.google.client_id', !empty($settings['google_client_id']) ? $settings['google_client_id'] : config('services.google.client_id'));
        Config::set('services.google.client_secret', !empty($settings['google_client_secret']) ? $settings['google_client_secret'] : config('services.google.client_secret'));
        Config::set('services.google.redirect', url('/google/callback'));

        Config::set('services.github.client_id', !empty($settings['github_client_id']) ? $settings['github_client_id'] : config('services.github.client_id'));
        Config::set('services.github.client_secret', !empty($settings['github_client_secret']) ? $settings['github_client_secret'] : config('services.github.client_secret'));
        Config::set('services.github.redirect', url('/github/callback'));

        Config::set('services.facebook.client_id', !empty($settings['facebook_client_id']) ? $settings['facebook_client_id'] : config('services.facebook.client_id'));
        Config::set('services.facebook.client_secret', !empty($settings['facebook_client_secret']) ? $settings['facebook_client_secret'] : config('services.facebook.client_secret'));
        Config::set('services.facebook.redirect', url('/facebook/callback'));

    }

    /**
     * Redirect the user to GitHub while requesting access to a verified e-mail.
     */
    public function redirectToGithub()
    {
        if (empty(config('services.github.client_id'))
            || empty(config('services.github.client_secret'))) {
            return redirect('/login')->with(['toast' => [
                'title' => trans('public.request_failed'),
                'msg' => trans('auth_access.github_login_failed'),
                'status' => 'error',
            ]]);
        }

        return Socialite::driver('github')
            ->scopes(['read:user', 'user:email'])
            ->redirect();
    }

    /**
     * Authenticate an existing account or create a new one from GitHub.
     */
    public function handleGithubCallback(Request $request)
    {
        try {
            $account = Socialite::driver('github')->user();
            $email = mb_strtolower(trim((string) $account->getEmail()));

            if (empty($email)) {
                throw new Exception('GitHub did not return a verified e-mail address.');
            }

            $providerUser = User::query()->where('github_id', (string) $account->getId())->first();
            $emailUser = User::query()->where('email', $email)->first();

            if ($providerUser && $emailUser && $providerUser->id !== $emailUser->id) {
                throw new Exception('GitHub identity conflicts with an existing account.');
            }

            $user = $providerUser ?: $emailUser;
            $isNewUser = empty($user);

            if ($isNewUser) {
                $name = trim((string) $account->getName())
                    ?: trim((string) $account->getNickname())
                    ?: strstr($email, '@', true);

                $user = User::create([
                    'full_name' => $name,
                    'email' => $email,
                    'github_id' => (string) $account->getId(),
                    'role_id' => Role::getUserRoleId(),
                    'role_name' => Role::$user,
                    'status' => User::$active,
                    'verified' => false,
                    'created_at' => time(),
                    'password' => null,
                ]);
            } else {
                $checkLoginDeviceLimit = $this->checkLoginDeviceLimit($user);

                if ($checkLoginDeviceLimit !== 'ok') {
                    Auth::logout();
                    $request->session()->flush();
                    $request->session()->regenerate();

                    return $this->sendMaximumActiveSessionResponse();
                }

                $user->update([
                    'github_id' => (string) $account->getId(),
                ]);
            }

            Auth::loginUsingId($user->id);

            return (new LoginController())->afterLogged($request, $isNewUser);
        } catch (Exception $e) {
            $toastData = [
                'title' => trans('public.request_failed'),
                'msg' => trans('auth_access.github_login_failed'),
                'status' => 'error',
            ];

            return redirect('/login')->with(['toast' => $toastData]);
        }
    }

    /**
     * Create a new controller instance.
     *
     */
    public function redirectToGoogle()
    {
        if (empty(config('services.google.client_id')) || empty(config('services.google.client_secret'))) {
            return redirect('/login')->with(['toast' => [
                'title' => trans('public.request_failed'),
                'msg' => trans('auth.fail_login_by_google'),
                'status' => 'error',
            ]]);
        }

        return Socialite::driver('google')->redirect();
    }

    /**
     * Create a new controller instance.
     *
     * @return \Illuminate\Http\RedirectResponse|\Illuminate\Routing\Redirector
     */
    public function handleGoogleCallback(Request $request)
    {
        try {
            $account = Socialite::driver('google')->user();

            $user = User::query()->where(function ($query) use ($account) {
                $query->where('google_id', $account->id)
                    ->orWhere('email', $account->email);
            })->first();
            $isNewUser = empty($user);

            if ($isNewUser) {
                $user = User::create([
                    'full_name' => $account->name,
                    'email' => $account->email,
                    'google_id' => $account->id,
                    'role_id' => Role::getUserRoleId(),
                    'role_name' => Role::$user,
                    'status' => User::$active,
                    'verified' => false,
                    'created_at' => time(),
                    'password' => null
                ]);
            } else {
                $checkLoginDeviceLimit = $this->checkLoginDeviceLimit($user);

                if ($checkLoginDeviceLimit != "ok") {
                    Auth::logout();

                    $request->session()->flush();
                    $request->session()->regenerate();

                    return $this->sendMaximumActiveSessionResponse();
                }
            }

            $user->update([
                'google_id' => $account->id,
            ]);

            Auth::loginUsingId($user->id);

            $loginController = (new LoginController());
            return $loginController->afterLogged($request, $isNewUser);

        } catch (Exception $e) {
            $toastData = [
                'title' => trans('public.request_failed'),
                'msg' => trans('auth.fail_login_by_google'),
                'status' => 'error'
            ];
            return back()->with(['toast' => $toastData]);
        }
    }

    /**
     * Create a redirect method to facebook api.
     *
     */
    public function redirectToFacebook()
    {
        return Socialite::driver('facebook')->redirect();
    }

    /**
     * Return a callback method from facebook api.
     *
     * @return \Illuminate\Http\RedirectResponse|\Illuminate\Routing\Redirector
     */
    public function handleFacebookCallback(Request $request)
    {
        try {
            $account = Socialite::driver('facebook')->user();

            $user = User::query()->where('facebook_id', $account->id)->first();
            $isNewUser = empty($user);

            if ($isNewUser) {
                $user = User::create([
                    'full_name' => $account->name,
                    'email' => $account->email,
                    'facebook_id' => $account->id,
                    'role_id' => Role::getUserRoleId(),
                    'role_name' => Role::$user,
                    'status' => User::$active,
                    'verified' => false,
                    'created_at' => time(),
                    'password' => null
                ]);
            } else {
                $checkLoginDeviceLimit = $this->checkLoginDeviceLimit($user);

                if ($checkLoginDeviceLimit != "ok") {
                    Auth::logout();

                    $request->session()->flush();
                    $request->session()->regenerate();

                    return $this->sendMaximumActiveSessionResponse();
                }
            }

            Auth::loginUsingId($user->id);

            $loginController = (new LoginController());
            return $loginController->afterLogged($request, $isNewUser);

        } catch (Exception $e) {
            $toastData = [
                'title' => trans('public.request_failed'),
                'msg' => trans('auth.fail_login_by_facebook'),
                'status' => 'error'
            ];
            return back()->with(['toast' => $toastData]);
        }
    }


    private function checkLoginDeviceLimit($user)
    {
        $securitySettings = getGeneralSecuritySettings();

        if (!empty($securitySettings) and !empty($securitySettings['login_device_limit'])) {
            $limitCount = !empty($securitySettings['number_of_allowed_devices']) ? $securitySettings['number_of_allowed_devices'] : 1;

            $count = $user->logged_count;

            if ($count >= $limitCount) {
                return "no";
            }
        }

        return 'ok';
    }

    protected function sendMaximumActiveSessionResponse()
    {
        $toastData = [
            'title' => trans('update.login_failed'),
            'msg' => trans('update.device_limit_reached_please_try_again'),
            'status' => 'error'
        ];

        return redirect('/login')->with(['login_failed_active_session' => $toastData]);
    }

}
