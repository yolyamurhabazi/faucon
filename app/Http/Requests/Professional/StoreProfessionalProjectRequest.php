<?php

namespace App\Http\Requests\Professional;

use App\Models\ProfessionalProject;
use Illuminate\Foundation\Http\FormRequest;

class StoreProfessionalProjectRequest extends FormRequest
{
    public function authorize(): bool
    {
        return $this->user()?->can('create', ProfessionalProject::class) ?? false;
    }

    public function rules(): array
    {
        return [
            'title' => ['required', 'string', 'max:160'],
            'summary' => ['nullable', 'string', 'max:600'],
            'description' => ['nullable', 'string', 'max:12000'],
            'cover_image' => ['nullable', 'string', 'max:500'],
            'demo_url' => ['nullable', 'url', 'max:255'],
            'repository_url' => ['nullable', 'url', 'max:255'],
            'visibility' => ['required', 'in:public,connections,members,private'],
            'looking_for_collaborators' => ['nullable', 'boolean'],
        ];
    }
}
