<?php

namespace App\Http\Requests\Professional;

use Illuminate\Foundation\Http\FormRequest;

class StoreProfessionalMessageRequest extends FormRequest
{
    public function authorize(): bool
    {
        return $this->user()?->can('panel_professional_messages') ?? false;
    }

    public function rules(): array
    {
        return [
            'body' => ['required', 'string', 'max:10000'],
            'reply_to_id' => ['nullable', 'integer'],
            'reply_to_public_id' => ['nullable', 'uuid'],
        ];
    }
}
