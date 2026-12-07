<?php

namespace App\Http\Requests\Impact;

use Illuminate\Foundation\Http\FormRequest;

class StoreProfessionalOutcomeRequest extends FormRequest
{
    public function authorize(): bool { return auth()->check() || auth('api')->check(); }
    public function rules(): array
    {
        return [
            'outcome_type' => 'required|in:skill_demonstrated,project_completed,credential_earned,interview,mission_signed,employment,promotion,research_published,startup_launched,startup_milestone,other',
            'title' => 'required|string|max:255',
            'description' => 'nullable|string|max:3000',
            'occurred_at' => 'required|date|before_or_equal:today',
        ];
    }
}
