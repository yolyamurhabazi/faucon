<?php

namespace App\Http\Middleware;

use App\Http\Controllers\Web\CartManagerController;
use App\Http\Controllers\Auth\RegisterController;
use App\Http\Controllers\Auth\VerificationController;
use App\User;
use App\Mixins\Financial\MultiCurrency;
use App\Mixins\PurchaseNotifications\PurchaseNotificationsHelper;
use App\Models\Cart;
use App\Models\CartDiscount;
use App\Models\Currency;
use App\Models\FloatingBar;
use Closure;
use Illuminate\Support\Facades\App;
use Illuminate\Support\Facades\Cookie;
use Illuminate\Support\Facades\Password;
use Illuminate\Support\Facades\Session;
use Jenssegers\Agent\Agent;

class Share
{
    /**
     * Handle an incoming request.
     *
     * @param \Illuminate\Http\Request $request
     * @param \Closure $next
     * @return mixed
     */
    public function handle($request, Closure $next)
    {
        $data = $this->getShareData($request);

        foreach ($data as $key => $value) {
            view()->share($key, $value);
        }

        return $next($request);
    }

    /**
     * Handle an incoming request.
     *
     * @param \Illuminate\Http\Request $request
     * @return array
     */

    public function getShareData($request): array
    {
        $data = [];

        $agent = new Agent();
        $userDeviceType = ($agent->deviceType() == "phone") ? "mobile" : "desktop";
        $data['userDeviceType'] = $userDeviceType;

        if ($userDeviceType == "desktop") { // Show Notifications Just in Desktop
            $purchaseNotificationsHelper = new PurchaseNotificationsHelper();
            $purchaseNotifications = $purchaseNotificationsHelper->getDisplayableNotifications();
            $data['purchaseNotifications'] = $purchaseNotifications;
        }

        if (auth()->check()) {
            $user = auth()->user();
            $data['authUser'] = $user;

            if (!$user->isAdmin()) {

                $unReadNotifications = $user->getUnReadNotifications();

                $data['unReadNotifications'] = $unReadNotifications;
            }
        }

        if (!auth()->check()) {
            $registerController = app(RegisterController::class);
            $data['authModalRegistration'] = [
                'referralSettings' => getReferralSettings(),
                'referralCode' => Cookie::get('referral_code'),
                'formFields' => $registerController->getFormFieldsByUserType($request, 'user', true),
            ];

            $requestedMode = $request->query('auth');
            $allowedModes = ['login', 'register', 'verification', 'forgot', 'reset'];
            $verificationChallenge = app(VerificationController::class)->currentChallenge();
            $passwordResetChallenge = Session::get('passwordResetModal');

            if (is_array($passwordResetChallenge)) {
                $resetUser = User::query()->where('email', $passwordResetChallenge['email'] ?? null)->first();
                $resetToken = (string) ($passwordResetChallenge['token'] ?? '');

                if (!$resetUser || !$resetToken || !Password::broker()->tokenExists($resetUser, $resetToken)) {
                    Session::forget('passwordResetModal');
                    $passwordResetChallenge = null;
                }
            }
            if (!in_array($requestedMode, $allowedModes, true)) {
                $requestedMode = 'login';
            }
            if ($requestedMode === 'verification' && empty($verificationChallenge)) {
                $requestedMode = 'login';
            }
            if ($requestedMode === 'reset' && empty($passwordResetChallenge)) {
                $requestedMode = 'forgot';
            }

            $data['authModalInitialMode'] = $requestedMode;
            $data['authModalAutoOpen'] = in_array($request->query('auth'), $allowedModes, true);
            $data['authModalVerification'] = $verificationChallenge ?: [];
            $data['authModalPasswordReset'] = $passwordResetChallenge ?: [];
            $data['authModalRedirect'] = $this->getAuthRedirectPath($request);
        }

        $cartManagerController = new CartManagerController();
        $carts = $cartManagerController->getCarts();
        $totalCartsPrice = Cart::getCartsTotalPrice($carts);

        $data['userCarts'] = $carts;
        $data['totalCartsPrice'] = $totalCartsPrice;
        $data['userCartCount'] = count($carts);

        $cartDiscount = CartDiscount::query()->where('enable', true)->count();
        $data['userCartDiscount'] = $cartDiscount;

        $generalSettings = getGeneralSettings();
        $data['generalSettings'] = $generalSettings;


        $currency = currencySign();
        $data['currency'] = $currency;

        if (getFinancialCurrencySettings('multi_currency')) {
            $multiCurrency = new MultiCurrency();
            $currencies = $multiCurrency->getCurrencies();

            if ($currencies->isNotEmpty()) {
                $data['currencies'] = $currencies;
            }
        }


        // locale config
        if (!Session::has('locale')) {
            Session::put('locale', mb_strtolower(getDefaultLocale()));
        }
        App::setLocale(session('locale'));

        $data['categories'] = \App\Models\Category::getCategories();


        if (!$request->is("course/learning*")) {
            $floatingBar = FloatingBar::getFloatingBar($request);
            $data['floatingBar'] = $floatingBar;
        }

        $userTimezone = getTimezone();
        config()->set('app.timezone', $userTimezone);


        // Theme Color Mode
        $data['userThemeColorMode'] = getUserThemeColorMode();

        // Theme Header
        $data['themeHeaderData'] = getThemeHeaderData($userDeviceType);

        // Theme Header
        $data['themeFooterData'] = getThemeFooterData();

        return $data;
    }

    private function getAuthRedirectPath($request): string
    {
        $redirect = $request->query('redirect');
        if (is_string($redirect) && str_starts_with($redirect, '/') && !str_starts_with($redirect, '//')) {
            return $redirect;
        }

        $query = $request->query();
        unset($query['auth'], $query['redirect']);
        $path = '/' . ltrim($request->path(), '/');
        if ($path === '//') {
            $path = '/';
        }

        return $path . (!empty($query) ? '?' . http_build_query($query) : '');
    }
}
