<?php

namespace App\Http\Requests\Professional;

use Illuminate\Foundation\Http\FormRequest;

class UpdateConversationPreferenceRequest extends FormRequest
{
    public function authorize(): bool
    {
        return $this->user()?->can('panel_professional_messages') ?? false;
    }

    public function rules(): array
    {
        return [
            'muted' => ['sometimes', 'boolean'],
            'archived' => ['sometimes', 'boolean'],
        ];
    }
}
