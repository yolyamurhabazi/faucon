<?php

namespace App\Http\Controllers\Api\V2;

use App\Http\Controllers\Controller;
use App\Models\SkillEvidence;
use App\Services\Impact\EvidencePassportService;

class ImpactController extends Controller
{
    public function credential(string $publicId, EvidencePassportService $passports)
    {
        abort_if(empty(getFeaturesSettings('evidence_passport')), 404);
        $evidence = SkillEvidence::query()->where('public_id', $publicId)->whereNotNull('verified_at')
            ->whereHas('user.professionalProfile', fn ($query) => $query->where('is_public', true))->firstOrFail();
        abort_unless($evidence->user->professionalSkills()->where('skills.id', $evidence->skill_id)->wherePivot('is_visible', true)->exists(), 404);
        return response()->json(['success' => true, 'data' => $passports->credential($evidence), 'meta' => ['api_version' => 'v2']]);
    }
}
