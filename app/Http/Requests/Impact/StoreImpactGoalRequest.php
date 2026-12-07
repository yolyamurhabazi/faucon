<?php

namespace App\Http\Requests\Impact;

use Illuminate\Foundation\Http\FormRequest;

class StoreImpactGoalRequest extends FormRequest
{
    public function authorize(): bool { return auth()->check() || auth('api')->check(); }
    public function rules(): array
    {
        return [
            'goal_type' => 'required|in:career_job,freelance,promotion,entrepreneurship,research,career_change,other',
            'title' => 'required|string|max:180',
            'description' => 'nullable|string|max:3000',
            'target_role' => 'nullable|string|max:180',
            'target_country' => 'nullable|string|size:2',
            'work_arrangement' => 'required|in:any,on_site,remote,hybrid',
            'preferred_language' => 'required|string|max:12',
            'strategy' => 'required|in:fastest,affordable,flexible,local_opportunity,remote',
            'weekly_hours' => 'required|integer|min:1|max:80',
            'budget_minor' => 'nullable|integer|min:0',
            'currency' => 'required|string|size:3',
            'target_date' => 'nullable|date|after_or_equal:today',
            'skill_ids' => 'required|array|min:1|max:20',
            'skill_ids.*' => 'integer|distinct|exists:skills,id',
            'insights_enabled' => 'nullable|boolean',
        ];
    }
}
