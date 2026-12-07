<?php

namespace App\Http\Requests\Social;

use Illuminate\Foundation\Http\FormRequest;
use Illuminate\Validation\Validator;
use Carbon\CarbonImmutable;

class SocialAnalyticsRequest extends FormRequest
{
    public function authorize(): bool
    {
        return auth('web')->check();
    }

    public function rules(): array
    {
        return [
            'from' => ['nullable', 'date_format:Y-m-d', 'before_or_equal:to'],
            'to' => ['nullable', 'date_format:Y-m-d', 'after_or_equal:from', 'before_or_equal:today'],
            'page' => ['nullable', 'integer', 'min:1'],
        ];
    }

    public function after(): array
    {
        return [function (Validator $validator): void {
            if (!$this->filled('from') || !$this->filled('to')) {
                return;
            }

            if (CarbonImmutable::parse($this->string('from'))->diffInDays(CarbonImmutable::parse($this->string('to'))) > 366) {
                $validator->errors()->add('from', 'The analytics period may not exceed 366 days.');
            }
        }];
    }
}
