<?php

namespace App\Http\Requests\Impact;

class UpdateImpactGoalRequest extends StoreImpactGoalRequest
{
    public function rules(): array
    {
        return array_merge(parent::rules(), ['status' => 'sometimes|in:draft,active,paused,achieved,abandoned']);
    }
}
