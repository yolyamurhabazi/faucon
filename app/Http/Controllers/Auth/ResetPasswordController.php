<?php

namespace App\Http\Controllers\Auth;

use App\Http\Controllers\Controller;
use App\Providers\RouteServiceProvider;
use App\User;
use Illuminate\Auth\Events\PasswordReset;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Hash;
use Illuminate\Support\Facades\Password;
use Illuminate\Support\Str;

class ResetPasswordController extends Controller
{
    /*
    |--------------------------------------------------------------------------
    | Password Reset Controller
    |--------------------------------------------------------------------------
    |
    | This controller is responsible for handling password reset requests
    | and uses a simple trait to include this behavior. You're free to
    | explore this trait and override any methods you wish to tweak.
    |
    */

    /**
     * Where to redirect users after resetting their password.
     *
     * @var string
     */
    protected $redirectTo = RouteServiceProvider::HOME;

    public function showResetForm(Request $request, $token)
    {
        $email = (string) $request->query('email', '');
        $user = User::query()->where('email', $email)->first();

        if ($user && Password::broker()->tokenExists($user, $token)) {
            $request->session()->put('passwordResetModal', [
                'email' => $email,
                'token' => $token,
            ]);

            return redirect('/?auth=reset');
        }

        abort(404);
    }

    public function updatePassword(Request $request)
    {
        $rules = [
            'email' => 'required|email',
            'password' => 'required|string|min:6|confirmed',
            'password_confirmation' => 'required',
            'rs_token' => 'required',
        ];

        if (!empty(getGeneralSecuritySettings('captcha_for_forgot_pass'))) {
            $rules['captcha'] = 'required|captcha';
        }

        $this->validate($request, $rules, [], [
            'email' => trans('auth.email'),
            'password' => trans('auth.password'),
            'password_confirmation' => trans('auth.password_repeat'),
        ]);

        $status = Password::broker()->reset([
            'email' => $request->input('email'),
            'password' => $request->input('password'),
            'password_confirmation' => $request->input('password_confirmation'),
            'token' => $request->input('rs_token'),
        ], function (User $user, string $password) {
            $user->forceFill([
                'password' => Hash::make($password),
                'remember_token' => Str::random(60),
            ])->save();

            event(new PasswordReset($user));
        });

        if ($status === Password::PASSWORD_RESET) {
            $request->session()->forget('passwordResetModal');
            $request->session()->regenerateToken();

            $toastData = [
                'title' => trans('public.request_success'),
                'msg' => trans('auth.reset_password_success'),
                'status' => 'success',
            ];

            if ($request->expectsJson() || $request->header('X-Auth-Modal') === '1') {
                $request->session()->flash('toast', $toastData);

                return new JsonResponse([
                    'success' => true,
                    'data' => ['redirect_url' => url('/?auth=login')],
                    'message' => trans('auth.reset_password_success'),
                ]);
            }

            return redirect('/?auth=login')->with(['toast' => $toastData]);
        }

        $request->session()->forget('passwordResetModal');
        $message = trans('auth.reset_password_token_invalid');

        if ($request->expectsJson() || $request->header('X-Auth-Modal') === '1') {
            return new JsonResponse([
                'success' => false,
                'message' => $message,
                'errors' => ['email' => [$message]],
            ], 422);
        }

        return redirect('/?auth=forgot')->withInput($request->only('email'))->with(['toast' => [
            'title' => trans('public.request_failed'),
            'msg' => $message,
            'status' => 'error',
        ]]);
    }
}
