<?php

namespace App\Http\Requests\Research;

use Illuminate\Foundation\Http\FormRequest;
use Illuminate\Validation\Rule;

class ResearchEditorialDecisionRequest extends FormRequest
{
    public function authorize(): bool { return auth()->check(); }
    public function rules(): array
    {
        return [
            'decision' => ['required', Rule::in(['approve', 'request_changes', 'reject', 'withdraw', 'retract'])],
            'reason' => ['required_unless:decision,approve', 'nullable', 'string', 'max:10000'],
        ];
    }
}
