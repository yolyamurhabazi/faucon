<?php

namespace App\Http\Controllers\Web;

use App\Http\Controllers\Controller;
use App\Models\SkillEvidence;
use App\Services\Impact\EvidencePassportService;

class CredentialController extends Controller
{
    public function show(string $publicId, EvidencePassportService $passports)
    {
        abort_if(empty(getFeaturesSettings('evidence_passport')), 404);
        $evidence = SkillEvidence::query()->where('public_id', $publicId)->whereNotNull('verified_at')
            ->whereHas('user.professionalProfile', fn ($query) => $query->where('is_public', true))
            ->with(['user.professionalProfile', 'skill.translations', 'issuer.professionalProfile'])->firstOrFail();
        abort_unless($evidence->user->professionalSkills()->where('skills.id', $evidence->skill_id)->wherePivot('is_visible', true)->exists(), 404);
        return view('design_1.web.professional.credential', ['pageTitle' => trans('impact.verify_credential'), 'credential' => $passports->credential($evidence), 'evidence' => $evidence]);
    }
}
