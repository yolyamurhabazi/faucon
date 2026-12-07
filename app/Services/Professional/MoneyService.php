<?php

namespace App\Services\Professional;

use App\Models\Currency;
use InvalidArgumentException;

class MoneyService
{
    public function toMinor(string|int|float $amount, string $currency): int
    {
        $decimals = $this->decimals($currency);
        $normalized = str_replace([' ', ','], ['', '.'], trim((string) $amount));
        if (!is_numeric($normalized) || (float) $normalized < 0) {
            throw new InvalidArgumentException('Invalid money amount.');
        }

        return (int) round(((float) $normalized) * (10 ** $decimals));
    }

    public function fromMinor(int $amount, string $currency): float
    {
        return $amount / (10 ** $this->decimals($currency));
    }

    public function decimals(string $currency): int
    {
        $item = Currency::query()->where('currency', strtoupper($currency))->first();
        if ($item && $item->currency_decimal !== null) {
            return (int) $item->currency_decimal;
        }
        return in_array(strtoupper($currency), ['JPY', 'KRW', 'XAF', 'XOF'], true) ? 0 : (in_array(strtoupper($currency), ['BHD', 'JOD', 'KWD', 'OMR', 'TND'], true) ? 3 : 2);
    }
}
