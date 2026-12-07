<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Builder;
use Illuminate\Database\Eloquent\Model;

class PaymentChannel extends Model
{
    protected $table = 'payment_channels';
    protected $guarded = ['id'];
    public $timestamps = false;

    static $classes = [
        'Alipay',
        'Authorizenet',
        'Bitpay',
        'Braintree',
        'Cashu',
        'Flutterwave',
        'Instamojo',
        'Iyzipay',
        'Izipay',
        'KlarnaCheckout',
        'MercadoPago',
        'Mollie',
        'Ngenius',
        'Payfort',
        'Payhere',
        'Payku',
        'Paylink',
        'Paypal',
        'Paysera',
        'Paystack',
        'Paytm',
        'Payu',
        'Razorpay',
        'Robokassa',
        'Sslcommerz',
        'Stripe',
        'Toyyibpay',
        'Voguepay',
        'Zarinpal',
        'JazzCash',
        'IPay88',
        'Redsys',
        'Xendit',
        'Paytabs',
        'Paymob',
        'Cintepay',
        'TapPayment',
        'Paytr',
        'Telebirr',
        'Chapa',
        'Clickpay',
        'Tabby',
        'Tamara',
        'Bkash'
    ];

    static $gatewayIgnoreRedirect = [
        'Paytm',
        'Payu',
        'Zarinpal',
        'Stripe',
        'Paysera',
        'Cashu',
        'Payhere',
        'Authorizenet',
        'Voguepay',
        'Payku',
        'KlarnaCheckout',
        'Izipay',
        'Iyzipay',
        'JazzCash',
        'Redsys',
        'IPay88',
        'Paytabs',
        'Cintepay',
        'Clickpay'
    ];

    static $paypal = 'Paypal';
    static $paystack = 'Paystack';
    static $paytm = 'Paytm';
    static $payu = 'Payu';
    static $razorpay = 'Razorpay';
    static $zarinpal = 'Zarinpal';
    static $stripe = 'Stripe';
    static $paysera = 'Paysera';
    static $fastpay = 'Fastpay';
    static $twoCheckout = '2checkout';
    static $bitpay = 'Bitpay';
    static $adyen = 'Adyen';
    static $flutterwave = 'Flutterwave';
    static $payfort = 'Payfort';
    static $sslcommerz = 'Sslcommerz';
    static $instamojo = 'Instamojo';
    static $payhere = 'Payhere';
    static $ngenius = 'Ngenius';
    static $authorizenet = 'Authorizenet';
    static $voguepay = 'Voguepay';
    static $payku = 'Payku';
    static $toyyibpay = 'Toyyibpay';
    static $robokassa = 'Robokassa';
    static $klarnaCheckout = 'KlarnaCheckout';
    static $mollie = 'Mollie';
    static $alipay = 'Alipay';
    static $braintree = 'Braintree';
    static $izipay = 'Izipay';
    static $paylink = 'Paylink';
    static $jazzCash = 'JazzCash';
    static $redsys = 'Redsys';
    static $ipay88 = 'Ipay88';
    static $xendit = 'Xendit';
    static $paytabs = 'Paytabs';
    static $paymob = 'Paymob';
    static $cintepay = 'Cintepay';
    static $chapa = 'Chapa';

    /**
     * Gateways may only enter a checkout flow when they are enabled and have
     * non-empty credentials. This intentionally stays server-side: hiding a
     * button in Blade is not a security boundary.
     */
    public function scopeUsable(Builder $query): Builder
    {
        return $query
            ->where('status', 'active')
            ->whereNotNull('credentials')
            ->whereNotIn('credentials', ['', 'null', '[]', '{}']);
    }

    public function isConfigured(): bool
    {
        return self::credentialsAreConfigured($this->credentials);
    }

    public static function credentialsAreConfigured(mixed $credentials): bool
    {
        if (is_string($credentials)) {
            $credentials = json_decode($credentials, true);
        }

        if (!is_array($credentials)) {
            return false;
        }

        foreach ($credentials as $key => $value) {
            if ($key === 'test_mode') {
                continue;
            }

            if (is_array($value) && self::credentialsAreConfigured($value)) {
                return true;
            }

            if (is_scalar($value) && trim((string) $value) !== '') {
                return true;
            }
        }

        return false;
    }


    public function getCredentialsAttribute()
    {
        $credentials = $this->attributes['credentials'] ?? null;

        if (!empty($credentials)) {
            $credentials = json_decode($credentials, true);
        }

        return $credentials;
    }

    public function getCurrenciesAttribute()
    {
        if (!empty($this->attributes['currencies'])) {
            return json_decode($this->attributes['currencies'], true);
        }

        return [];
    }
}
