<?php

namespace App\Http\Requests\Api\V2;

use Illuminate\Foundation\Http\FormRequest;

class StoreProfessionalPostRequest extends FormRequest
{
    public function authorize(): bool { return auth('api')->check(); }
    public function rules(): array { return ['body' => 'required|string|max:10000', 'visibility' => 'required|in:public,connections']; }
}
