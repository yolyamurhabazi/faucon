<?php

namespace App\Http\Controllers\Auth;

use App\Http\Controllers\Controller;
use App\Mixins\RegistrationBonus\RegistrationBonusAccounting;
use App\Models\Affiliate;
use App\Models\Verification;
use App\User;
use Illuminate\Http\Request;
use Illuminate\Support\Str;
use Illuminate\Validation\ValidationException;

class VerificationController extends Controller
{
    public function index(Request $request)
    {
        $challenge = $this->currentChallenge();

        if ($challenge) {
            $query = ['auth' => 'verification'];
            $redirect = $request->query('redirect');
            if (is_string($redirect) && Str::startsWith($redirect, '/') && !Str::startsWith($redirect, '//')) {
                $query['redirect'] = $redirect;
            }

            return redirect('/?' . http_build_query($query));
        }

        return redirect('/?auth=login');
    }

    public function resendCode(Request $request)
    {
        $verification = $this->currentVerification(false);
        if (!$verification) {
            return $this->resendFailureResponse(
                $request,
                trans('auth_access.verification_session_expired'),
                422
            );
        }

        $time = time();
        $retryAfter = $this->resendAvailableAt($verification) - $time;
        if ($retryAfter > 0) {
            return $this->resendFailureResponse(
                $request,
                trans('auth_access.resend_wait', ['seconds' => $retryAfter]),
                429,
                $retryAfter
            );
        }

        $verification->update([
            'code' => $this->getNewCode(),
            'created_at' => $time,
            'expired_at' => $time + Verification::EXPIRE_TIME,
        ]);

        if (!empty($verification->mobile)) {
            $verification->sendSMSCode();
        } else {
            $verification->sendEmailCode();
        }

        $message = trans('update.new_verification_code_sent_successfully');

        if (!$request->expectsJson()) {
            return redirect('/?auth=verification')->with(['toast' => [
                'title' => trans('public.request_success'),
                'msg' => $message,
                'status' => 'success',
            ]]);
        }

        return response()->json([
            'success' => true,
            'data' => $this->challengeFrom($verification),
            'meta' => ['retry_after' => $this->resendDelaySeconds()],
            'message' => $message,
            // Kept for older clients using the original response contract.
            'code' => 200,
            'title' => trans('public.request_success'),
            'msg' => $message,
        ]);
    }

    public function checkConfirmed($user, $username, $value)
    {
        $disableRegistrationVerificationProcess = getGeneralOptionsSettings('disable_registration_verification_process');

        if (!empty($disableRegistrationVerificationProcess)) {
            return [
                'status' => 'verified'
            ];
        }

        if (!empty($value)) {
            $verification = Verification::where($username, $value)
                ->where('expired_at', '>', time())
                ->where(function ($query) {
                    $query->whereNotNull('user_id')
                        ->orWhereHas('user');
                })
                ->first();

            $data = [];
            $time = time();

            if (!empty($verification)) {
                if (!empty($verification->verified_at)) {
                    return [
                        'status' => 'verified'
                    ];
                } else {
                    $data['created_at'] = $time;
                    $data['expired_at'] = $time + Verification::EXPIRE_TIME;

                    if ($time > $verification->expired_at) {
                        $data['code'] = $this->getNewCode();
                    } else {
                        $data['code'] = $verification->code;
                    }
                }
            } else {
                $data[$username] = $value;
                $data['code'] = $this->getNewCode();
                $data['user_id'] = !empty($user) ? $user->id : (auth()->check() ? auth()->id() : null);
                $data['created_at'] = $time;
                $data['expired_at'] = $time + Verification::EXPIRE_TIME;
            }

            $data['verified_at'] = null;

            $verification = Verification::updateOrCreate([$username => $value], $data);

            session()->put('verificationId', $verification->id);

            if ($username == 'mobile') {
                $verification->sendSMSCode();
            } else {
                $verification->sendEmailCode();
            }

            return [
                'status' => 'send'
            ];
        }

        abort(404);
    }

    public function confirmEmailLink(Request $request, Verification $verification)
    {
        if (empty($verification->email)) {
            abort(404);
        }

        if (!empty($verification->verified_at)) {
            $toastData = [
                'title' => trans('public.request_success'),
                'msg' => trans('auth.email_verification_already_completed'),
                'status' => 'success',
            ];

            return redirect(auth()->check() ? '/panel' : '/login')->with(['toast' => $toastData]);
        }

        if ((int) $verification->expired_at < time()) {
            $toastData = [
                'title' => trans('public.request_failed'),
                'msg' => trans('auth.email_verification_link_expired'),
                'status' => 'error',
            ];

            return redirect('/login')->with(['toast' => $toastData]);
        }

        return $this->completeVerification($request, $verification, 'email', $verification->email);
    }

    public function confirmCode(Request $request)
    {
        $username = (string) $request->input('username');
        $usernameValue = (string) $request->input('usernameValue');
        $digits = $request->input('code', []);
        $code = is_array($digits)
            ? implode('', array_map(fn ($digit) => is_scalar($digit) ? (string) $digit : '', array_values($digits)))
            : (string) $digits;
        $code = preg_replace('/\D+/', '', $code);

        if (!in_array($username, ['email', 'mobile'], true) || $usernameValue === '' || !preg_match('/^\d{5}$/', $code)) {
            throw ValidationException::withMessages([
                'code' => [trans('update.verification_code_required')],
            ]);
        }

        $verification = $this->currentVerification(false);
        if (!$verification
            || (string) $verification->{$username} !== $usernameValue
            || !hash_equals((string) $verification->code, $code)) {
            throw ValidationException::withMessages([
                'code' => [trans('update.verification_code_is_invalid')],
            ]);
        }

        if ($verification->expired_at < time()) {
            throw ValidationException::withMessages([
                'code' => [trans('update.verification_code_is_expired')],
            ]);
        }

        return $this->completeVerification($request, $verification, $username, $usernameValue);
    }

    private function completeVerification(Request $request, Verification $verification, string $username, string $usernameValue)
    {
        $authUser = $verification->user ?: User::where($username, $usernameValue)->first();
        $loginController = new LoginController();

        if (empty($authUser)) {
            return $loginController->sendFailedLoginResponse($request);
        }

        $time = time();

        $verification->update([
            'verified_at' => $time,
            'expired_at' => $time + 50,
        ]);

        if (auth()->check() && auth()->id() !== $authUser->id) {
            \Auth::logout();
        }

        if (!auth()->check()) {
            \Auth::loginUsingId($authUser->id);
            $request->session()->regenerate();
        }

        $referralCode = session()->get('referralCode');
        if (!empty($referralCode)) {
            Affiliate::storeReferral($authUser, $referralCode);
        }

        $enableRegistrationBonus = false;
        $registrationBonusAmount = null;
        $registrationBonusSettings = getRegistrationBonusSettings();
        if (!empty($registrationBonusSettings['status']) and !empty($registrationBonusSettings['registration_bonus_amount'])) {
            $enableRegistrationBonus = true;
            $registrationBonusAmount = $registrationBonusSettings['registration_bonus_amount'];
        }

        $authUser->update([
            'enable_registration_bonus' => $enableRegistrationBonus,
            'registration_bonus_amount' => $registrationBonusAmount,
        ]);

        $registrationBonusAccounting = new RegistrationBonusAccounting();
        $registrationBonusAccounting->storeRegistrationBonusInstantly($authUser);

        return $loginController->afterLogged($request, true);
    }

    public function currentChallenge(): ?array
    {
        $verification = $this->currentVerification();

        return $verification ? $this->challengeFrom($verification) : null;
    }

    private function currentVerification(bool $requireUnexpired = true): ?Verification
    {
        $verificationId = session()->get('verificationId');
        if (!$verificationId) {
            return null;
        }

        $query = Verification::query()->whereKey($verificationId)->whereNull('verified_at');
        if ($requireUnexpired) {
            $query->where('expired_at', '>', time());
        }

        $verification = $query->first();
        if (!$verification || !$verification->user || $verification->user->status === User::$active) {
            return null;
        }

        return $verification;
    }

    private function challengeFrom(Verification $verification): array
    {
        $username = !empty($verification->mobile) ? 'mobile' : 'email';
        $value = (string) $verification->{$username};

        return [
            'auth_mode' => 'verification',
            'username' => $username,
            'usernameValue' => $value,
            'maskedDestination' => $this->maskDestination($username, $value),
            'resendAfter' => max(0, $this->resendAvailableAt($verification) - time()),
            'expiresAfter' => max(0, (int) $verification->expired_at - time()),
        ];
    }

    private function maskDestination(string $username, string $value): string
    {
        if ($username === 'email' && str_contains($value, '@')) {
            [$local, $domain] = explode('@', $value, 2);
            $visible = mb_substr($local, 0, min(2, mb_strlen($local)));

            return $visible . str_repeat('•', max(3, mb_strlen($local) - mb_strlen($visible))) . '@' . $domain;
        }

        return Str::mask($value, '•', 2, max(0, strlen($value) - 4));
    }

    private function resendAvailableAt(Verification $verification): int
    {
        return (int) $verification->created_at + $this->resendDelaySeconds();
    }

    private function resendDelaySeconds(): int
    {
        $minutes = max(0, (int) getGeneralOptionsSettings('duration_of_resend_verification_code'));

        return $minutes * 60;
    }

    private function resendFailureResponse(Request $request, string $message, int $status, int $retryAfter = 0)
    {
        if (!$request->expectsJson()) {
            return redirect('/?auth=verification')->withErrors(['code' => $message]);
        }

        $response = response()->json([
            'success' => false,
            'message' => $message,
            'meta' => ['retry_after' => $retryAfter],
        ], $status);

        return $retryAfter > 0
            ? $response->header('Retry-After', (string) $retryAfter)
            : $response;
    }

    private function getNewCode()
    {
        return random_int(10000, 99999);
    }
}
