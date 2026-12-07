<?php

namespace App\Http\Controllers\Auth;

use App\Http\Controllers\Controller;
use App\Notifications\SendResetPasswordSMS;
use App\User;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Hash;
use Illuminate\Support\Facades\Mail;
use Illuminate\Support\Facades\Password;
use Illuminate\Support\Str;

class ForgotPasswordController extends Controller
{
    /*
    |--------------------------------------------------------------------------
    | Password Reset Controller
    |--------------------------------------------------------------------------
    |
    | This controller is responsible for handling password reset emails and
    | includes a trait which assists in sending these notifications from
    | your application to your users. Feel free to explore this trait.
    |
    */

    public function __construct()
    {
        $this->middleware('guest');
    }

    public function showLinkRequestForm(Request $request)
    {
        $query = ['auth' => 'forgot'];
        $redirect = $request->query('redirect');

        if (is_string($redirect) && Str::startsWith($redirect, '/') && !Str::startsWith($redirect, '//')) {
            $query['redirect'] = $redirect;
        }

        return redirect('/?' . http_build_query($query));
    }

    public function forgot(Request $request)
    {
        $type = $request->get('type');

        if ($type == 'mobile') {
            $rules = [
                'mobile' => 'required|numeric',
                'country_code' => 'required',
            ];
        } else {
            $rules = [
                'email' => 'required|email',
            ];
        }

        if (!empty(getGeneralSecuritySettings('captcha_for_forgot_pass'))) {
            $rules['captcha'] = 'required|captcha';
        }

        $this->validate($request, $rules, [], [
            'mobile' => trans('auth.mobile'),
            'email' => trans('auth.email'),
            'captcha' => trans('site.captcha'),
        ]);

        if ($type == 'mobile') {
            return $this->getByMobile($request);
        } else {
            return $this->getByEmail($request);
        }
    }

    private function getByMobile(Request $request)
    {
        $data = $request->all();
        $mobile = ltrim($data['country_code'], '+') . ltrim($data['mobile'], '0');

        $user = User::query()->where('mobile', $mobile)->first();

        if (!empty($user)) {
            $newPass = random_str(6, true, false);

            $user->notify(new SendResetPasswordSMS($user, $newPass));

            $user->update([
                'password' => Hash::make($newPass)
            ]);

            return $this->successResponse($request, trans('update.the_new_password_has_been_sent_to_your_number'), true);
        }

        // Do not disclose whether a phone number is registered.
        return $this->successResponse($request, trans('auth.password_reset_generic_response'));
    }

    private function getByEmail(Request $request)
    {
        $email = $request->get('email');
        $user = User::query()->where('email', $email)->first();
        $expiresInMinutes = (int) config('auth.passwords.users.expire', 60);

        // Always return the same public response so the endpoint cannot be
        // used to enumerate registered e-mail addresses.
        if (!$user) {
            return $this->successResponse($request, trans('auth.password_reset_generic_response'));
        }

        try {
            $token = Password::broker()->createToken($user);
            $generalSettings = getGeneralSettings();
            $resetUrl = url('/reset-password/' . $token) . '?' . http_build_query(['email' => $email]);
            $emailData = [
                'token' => $token,
                'generalSettings' => $generalSettings,
                'email' => $email,
                'resetUrl' => $resetUrl,
                'expiresInMinutes' => $expiresInMinutes,
            ];

            $senderEmail = config('mail.from.address');
            $senderName = config('mail.from.name');

            Mail::send([
                'html' => 'design_1.web.emails.password_verify',
                'text' => 'design_1.web.emails.password_verify_text',
            ], $emailData, function ($message) use ($email, $senderEmail, $senderName) {
                $message->from($senderEmail, $senderName);
                $message->to($email);
                $message->subject(trans('auth.reset_password_notification'));
            });

            return $this->successResponse($request, trans('auth.password_reset_generic_response'));
        } catch (\Throwable $e) {
            Password::broker()->deleteToken($user);
            report($e);

            return $this->errorResponse($request, trans('auth.failed_send_email'));
        }
    }

    private function successResponse(Request $request, string $message, bool $completed = false)
    {
        if ($request->expectsJson() || $request->header('X-Auth-Modal') === '1') {
            return new JsonResponse([
                'success' => true,
                'data' => [
                    'auth_mode' => 'forgot',
                    'completed' => $completed,
                ],
                'message' => $message,
            ]);
        }

        return redirect('/?auth=forgot')->with(['toast' => [
            'title' => trans('public.request_success'),
            'msg' => $message,
            'status' => 'success',
        ]]);
    }

    private function errorResponse(Request $request, string $message)
    {
        if ($request->expectsJson() || $request->header('X-Auth-Modal') === '1') {
            return new JsonResponse([
                'success' => false,
                'message' => $message,
                'errors' => [],
            ], 503);
        }

        return redirect('/?auth=forgot')->withInput($request->except('captcha'))->with(['toast' => [
            'title' => trans('public.request_failed'),
            'msg' => $message,
            'status' => 'error',
        ]]);
    }

    public function username()
    {
        $email_regex = "/^[_a-z0-9-]+(\.[_a-z0-9-]+)*@[a-z0-9-]+(\.[a-z0-9-]+)*(\.[a-z]{2,})$/i";

        if (empty($this->username)) {
            $this->username = 'mobile';

            if (preg_match($email_regex, request('username', null))) {
                $this->username = 'email';
            }
        }
        return $this->username;
    }
}
