<?php

namespace App\Http\Requests\Social;

use Illuminate\Foundation\Http\FormRequest;

class StoreProfessionalStoryRequest extends FormRequest
{
    public function authorize(): bool
    {
        return auth('web')->check();
    }

    public function rules(): array
    {
        return [
            'media' => ['required', 'file', 'max:102400', 'mimetypes:image/jpeg,image/png,image/webp,video/mp4,video/webm,video/quicktime'],
            'caption' => ['nullable', 'string', 'max:2000'],
            'visibility' => ['required', 'in:public,connections'],
        ];
    }
}
