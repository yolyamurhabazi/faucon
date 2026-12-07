<?php

namespace App\Http\Requests\Api\V2;

use Illuminate\Foundation\Http\FormRequest;

class StoreProfessionalProjectRequest extends FormRequest
{
    public function authorize(): bool { return auth('api')->check(); }
    public function rules(): array
    {
        return [
            'title' => 'required|string|max:160', 'summary' => 'nullable|string|max:600', 'description' => 'nullable|string|max:12000',
            'cover_image' => 'nullable|string|max:500',
            'demo_url' => 'nullable|url|max:255', 'repository_url' => 'nullable|url|max:255',
            'visibility' => 'required|in:public,connections,members,private', 'looking_for_collaborators' => 'nullable|boolean',
            'skill_ids' => 'nullable|array|max:30', 'skill_ids.*' => 'integer|exists:skills,id',
        ];
    }
}
