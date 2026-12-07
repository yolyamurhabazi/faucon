<?php

namespace App\Http\Controllers\Admin;

use App\Http\Controllers\Controller;
use App\Models\Role;
use App\User;
use Carbon\Carbon;
use Illuminate\Foundation\Auth\SendsPasswordResetEmails;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Mail;
use Illuminate\Support\Facades\Password;
use Psy\Util\Str;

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

    use SendsPasswordResetEmails;

    public function __construct()
    {
        $this->middleware('guest');
    }

    public function showLinkRequestForm()
    {
        $data = [
            'pageTitle' => trans('auth.forget_password'),
        ];

        return view('admin.auth.new.forgot_password', $data);
    }

    public function forgot(Request $request)
    {
        $rules = [
            'email' => 'required|email|exists:users',
        ];

        if (!empty(getGeneralSecuritySettings('captcha_for_admin_forgot_pass'))) {
            $rules['captcha'] = 'required|captcha';
        }

        $request->validate($rules);

        $adminRoleIds = Role::where('is_admin', true)->pluck('id')->toArray();
        $user = User::where('email', $request->get('email'))->first();

        if (empty($user) or !in_array($user->role_id, $adminRoleIds)) {
            return back()->withErrors([
                'email' => [trans('validation.exists', ['attribute' => trans('auth.email')])]
            ]);
        }

        $token = \Illuminate\Support\Str::random(60);
        $email = $request->input('email');
        $expiresInMinutes = (int) config('auth.passwords.users.expire', 60);

        DB::table('password_resets')->where('email', $email)->delete();

        DB::table('password_resets')->insert([
            'email' => $email,
            'token' => $token,
            'created_at' => Carbon::now()
        ]);

        $generalSettings = getGeneralSettings();
        $resetUrl = url(getAdminPanelUrl('/reset-password/' . $token)) . '?' . http_build_query(['email' => $email]);
        $emailData = [
            'token' => $token,
            'generalSettings' => $generalSettings,
            'email' => $email,
            'resetUrl' => $resetUrl,
            'expiresInMinutes' => $expiresInMinutes,
        ];

        Mail::send([
            'html' => 'design_1.web.emails.password_verify',
            'text' => 'design_1.web.emails.password_verify_text',
        ], $emailData, function ($message) use ($email) {
            $message->from(config('mail.from.address'), config('mail.from.name'));
            $message->to($email);
            $message->subject(trans('auth.reset_password_notification'));
        });

        $toastData = [
            'title' => trans('public.request_success'),
            'msg' => trans('auth.send_email_for_reset_password'),
            'status' => 'success'
        ];
        return back()->with(['toast' => $toastData]);
    }
}
