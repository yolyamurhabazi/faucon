<?php

namespace App\Http\Controllers\Auth;

use App\Http\Controllers\Controller;
use App\Http\Controllers\Web\CartManagerController;
use App\Mixins\Logs\UserLoginHistoryMixin;
use App\Models\Reward;
use App\Models\RewardAccounting;
use App\Models\UserSession;
use App\User;
use Illuminate\Foundation\Auth\AuthenticatesUsers;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Auth;
use Illuminate\Support\Str;
use Illuminate\Validation\ValidationException;

class LoginController extends Controller
{
    /*
    |--------------------------------------------------------------------------
    | Login Controller
    |--------------------------------------------------------------------------
    |
    | This controller handles authenticating users for the application and
    | redirecting them to your home screen. The controller uses a trait
    | to conveniently provide its functionality to your applications.
    |
    */

    use AuthenticatesUsers;

    /**
     * Where to redirect users after login.
     *
     * @var string
     */
    protected $redirectTo = '/panel';

    /**
     * Create a new controller instance.
     *
     * @return void
     */
    public function __construct()
    {
        $this->middleware('guest')->except('logout');
    }

    public function showLoginForm(Request $request)
    {
        $mode = (new VerificationController())->currentChallenge() ? 'verification' : 'login';

        return redirect($this->authModalEntryUrl($mode, $request->query('redirect')));
    }

    public function login(Request $request)
    {

        $type = $request->get('type', 'email');

        if ($type == 'mobile') {
            $rules = [
                'mobile' => 'required|numeric',
                'country_code' => 'required',
                'password' => 'required|min:6',
            ];
        } else {
            $rules = [
                'email' => 'required|email|exists:users,email',
                'password' => 'required|min:6',
            ];
        }

        if (!empty(getGeneralSecuritySettings('captcha_for_login'))) {
            $rules['captcha'] = 'required|captcha';
        }

        $this->validate($request, $rules, [], [
            'mobile' => trans('auth.mobile'),
            'email' => trans('auth.email'),
            'captcha' => trans('site.captcha'),
            'password' => trans('auth.password'),
        ]);

        if ($type == 'mobile') {
            $value = $this->getUsernameValue($request);

            $checkIsValid = checkMobileNumber("+{$value}");

            if (!$checkIsValid) {
                throw ValidationException::withMessages([
                    'mobile' => [trans('update.mobile_number_is_not_valid')],
                ]);
            }
        }

        if ($this->attemptLogin($request)) {
            return $this->afterLogged($request);
        }

        return $this->sendFailedLoginResponse($request);
    }

    public function logout(Request $request)
    {
        $user = auth()->user();

        if (!empty($user)) {
            $userLoginHistoryMixin = new UserLoginHistoryMixin();
            $userLoginHistoryMixin->storeUserLogoutHistory($user->id);

            if ($user->logged_count > 0) {
                $user->update([
                    'logged_count' => $user->logged_count - 1
                ]);
            }
        }

        $request->session()->invalidate();

        $request->session()->regenerateToken();

        $this->guard()->logout();

        return redirect('/');
    }

    protected function getUsername(Request $request)
    {
        $type = $request->get('type');

        if ($type == 'mobile') {
            return 'mobile';
        } else {
            return 'email';
        }
    }

    protected function getUsernameValue(Request $request)
    {
        $type = $request->get('type');
        $data = $request->all();

        if ($type == 'mobile') {
            return ltrim($data['country_code'], '+') . ltrim($data['mobile'], '0');
        } else {
            return $request->get('email');
        }
    }

    protected function attemptLogin(Request $request)
    {
        $credentials = [
            $this->getUsername($request) => $this->getUsernameValue($request),
            'password' => $request->get('password')
        ];
        $remember = true;

        /*if (!empty($request->get('remember')) and $request->get('remember') == true) {
            $remember = true;
        }*/

        return $this->guard()->attempt($credentials, $remember);
    }

    public function sendFailedLoginResponse(Request $request)
    {
        throw ValidationException::withMessages([
            $this->getUsername($request) => [trans('validation.password_or_username')],
        ]);
    }

    protected function sendBanResponse(Request $request, $user)
    {
        throw ValidationException::withMessages([
            $this->getUsername($request) => [trans('auth.ban_msg', ['date' => dateTimeFormat($user->ban_end_at, 'j M Y')])],
        ]);
    }

    protected function sendNotActiveResponse($user, ?Request $request = null)
    {
        if ($request && ($request->expectsJson() || $request->header('X-Auth-Modal') === '1')) {
            return new JsonResponse([
                'success' => false,
                'errors' => [
                    $this->getUsername($request) => [trans('auth.login_failed_your_account_is_not_verified')],
                ],
                'message' => trans('auth.login_failed_your_account_is_not_verified'),
            ], 422);
        }

        $toastData = [
            'title' => trans('public.request_failed'),
            'msg' => trans('auth.login_failed_your_account_is_not_verified'),
            'status' => 'error'
        ];

        return redirect('/login')->with(['toast' => $toastData]);
    }

    protected function sendMaximumActiveSessionResponse(?Request $request = null)
    {
        if ($request && ($request->expectsJson() || $request->header('X-Auth-Modal') === '1')) {
            return new JsonResponse([
                'success' => false,
                'errors' => [
                    $this->getUsername($request) => [trans('update.device_limit_reached_please_try_again')],
                ],
                'message' => trans('update.device_limit_reached_please_try_again'),
            ], 422);
        }

        $toastData = [
            'title' => trans('update.login_failed'),
            'msg' => trans('update.device_limit_reached_please_try_again'),
            'status' => 'error'
        ];

        return redirect('/login')->with(['login_failed_active_session' => $toastData]);
    }

    public function afterLogged(Request $request, $verify = false)
    {
        $user = auth()->user();

        if ($user->ban) {
            $time = time();
            $endBan = $user->ban_end_at;
            if (!empty($endBan) and $endBan > $time) {
                $this->guard()->logout();
                $request->session()->flush();
                $request->session()->regenerate();

                return $this->sendBanResponse($request, $user);
            } elseif (!empty($endBan) and $endBan < $time) {
                $user->update([
                    'ban' => false,
                    'ban_start_at' => null,
                    'ban_end_at' => null,
                ]);
            }
        }

        if ($user->status != User::$active and !$verify) {
            $this->guard()->logout();

            $verificationController = new VerificationController();
            $checkConfirmed = $verificationController->checkConfirmed($user, $this->getUsername($request), $this->getUsernameValue($request));

            if ($checkConfirmed['status'] == 'send') {
                return $this->authRedirectResponse($request, '/verification');
            } elseif ($checkConfirmed['status'] == 'verified') {
                Auth::login($user);

                $user->update([
                    'status' => User::$active,
                ]);
            }
        } elseif ($verify) {
            session()->forget('verificationId');

            $user->update([
                'status' => User::$active,
            ]);

            $registerReward = RewardAccounting::calculateScore(Reward::REGISTER);
            RewardAccounting::makeRewardAccounting($user->id, $registerReward, Reward::REGISTER, $user->id, true);
        }

        if ($user->status != User::$active) {
            $this->guard()->logout();
            $request->session()->flush();
            $request->session()->regenerate();

            return $this->sendNotActiveResponse($user, $request);
        }

        $checkLoginDeviceLimit = $this->checkLoginDeviceLimit($user);
        if ($checkLoginDeviceLimit != "ok") {
            $this->guard()->logout();
            $request->session()->flush();
            $request->session()->regenerate();

            return $this->sendMaximumActiveSessionResponse($request);
        }

        if (!$verify) {
            $request->session()->regenerate();
        }

        $user->update([
            'logged_count' => (int) $user->logged_count + 1
        ]);

        $cartManagerController = new CartManagerController();
        $cartManagerController->storeCookieCartsToDB($request);

        $userLoginHistoryMixin = new UserLoginHistoryMixin();
        $userLoginHistoryMixin->storeUserLoginHistory($user);

        $modalRequest = $request->header('X-Auth-Modal') === '1';
        $requestedDestination = $this->safeLocalPath($request->input('redirect'));
        $destination = $user->isAdmin()
            ? getAdminPanelUrl()
            : ($requestedDestination ?: ($modalRequest ? '/' : '/panel'));

        return $this->authRedirectResponse($request, $destination);
    }

    private function authRedirectResponse(Request $request, string $destination)
    {
        if ($request->expectsJson() || $request->header('X-Auth-Modal') === '1') {
            if ($destination === '/verification' && $request->header('X-Auth-Modal') === '1') {
                return new JsonResponse([
                    'success' => true,
                    'data' => (new VerificationController())->currentChallenge(),
                    'message' => null,
                ]);
            }

            return new JsonResponse([
                'success' => true,
                'data' => [
                    'redirect_url' => url($destination),
                ],
                'message' => null,
            ]);
        }

        return redirect($destination);
    }

    private function authModalEntryUrl(string $mode, $redirect = null): string
    {
        $query = ['auth' => $mode];
        $safeRedirect = $this->safeLocalPath($redirect);
        if ($safeRedirect) {
            $query['redirect'] = $safeRedirect;
        }

        return '/?' . http_build_query($query);
    }

    private function safeLocalPath($path): ?string
    {
        if (!is_string($path) || !Str::startsWith($path, '/') || Str::startsWith($path, '//')) {
            return null;
        }

        $parts = parse_url($path);
        if ($parts === false || isset($parts['scheme']) || isset($parts['host'])) {
            return null;
        }

        return $path;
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
}
