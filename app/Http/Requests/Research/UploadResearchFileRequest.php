<?php

namespace App\Http\Requests\Research;

use Illuminate\Foundation\Http\FormRequest;
use Illuminate\Validation\Rule;

class UploadResearchFileRequest extends FormRequest
{
    public function authorize(): bool { return auth()->check() || auth('api')->check(); }
    public function rules(): array
    {
        $maxKb = (int) app(\App\Services\Research\ResearchSettingsService::class)->get('max_file_size_mb', 100) * 1024;
        $maxEmbargoDate = now()->addMonths((int) app(\App\Services\Research\ResearchSettingsService::class)->get('max_embargo_months', 60))->toDateString();
        return [
            'file' => ['required', 'file', 'max:' . $maxKb],
            'role' => ['required', Rule::in(['primary', 'supplement', 'dataset'])],
            'access_level' => ['required', Rule::in(['inherit', 'public', 'authenticated', 'embargo', 'private'])],
            'embargo_until' => ['nullable', 'date', 'after:today', 'before_or_equal:' . $maxEmbargoDate],
        ];
    }
}
