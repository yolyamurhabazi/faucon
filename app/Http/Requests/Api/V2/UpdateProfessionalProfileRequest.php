<?php

namespace App\Http\Requests\Api\V2;

use Illuminate\Foundation\Http\FormRequest;
use Illuminate\Validation\Rule;

class UpdateProfessionalProfileRequest extends FormRequest
{
    public function authorize(): bool { return auth('api')->check(); }
    public function rules(): array
    {
        $profileId = auth('api')->user()?->professionalProfile?->id;
        return [
            'slug' => ['sometimes', 'required', 'alpha_dash', 'max:100', Rule::unique('professional_profiles')->ignore($profileId)],
            'professional_title' => 'nullable|string|max:150', 'summary' => 'nullable|string|max:3000',
            'availability' => 'nullable|in:unavailable,open_to_work,open_to_freelance,open_to_both',
            'location' => 'nullable|string|max:160', 'preferred_work_arrangement' => 'nullable|in:on_site,remote,hybrid',
            'preferred_currency' => 'nullable|string|size:3', 'is_public' => 'nullable|boolean', 'analytics_consent' => 'nullable|boolean',
        ];
    }
}
