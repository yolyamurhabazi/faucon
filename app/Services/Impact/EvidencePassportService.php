<?php

namespace App\Services\Impact;

use App\Models\SkillEvidence;
use App\User;

class EvidencePassportService
{
    public function forUser(User $user, bool $publicOnly = false): array
    {
        $profile = $user->professionalProfile;
        $skills = $user->professionalSkills()->with(['translations', 'category.translations'])
            ->when($publicOnly, fn ($query) => $query->wherePivot('is_visible', true))
            ->get();
        $evidenceQuery = $user->skillEvidences()->with(['skill.translations', 'issuer.professionalProfile'])->latest('created_at');
        if ($publicOnly) {
            $evidenceQuery->whereNotNull('verified_at')->whereIn('skill_id', $skills->pluck('id'));
        }
        $evidences = $evidenceQuery->get();

        return [
            'holder' => [
                'public_id' => $profile?->public_id,
                'name' => $user->full_name,
                'portfolio_url' => $profile && (!$publicOnly || $profile->is_public) ? $profile->public_url : null,
            ],
            'skills' => $skills->map(fn ($skill) => [
                'public_id' => $skill->public_id,
                'slug' => $skill->slug,
                'title' => $skill->title,
                'level' => (int) $skill->pivot->level,
                'progress' => (int) $skill->pivot->progress,
                'status' => $skill->pivot->status,
                'visible' => (bool) $skill->pivot->is_visible,
                'evidence_count' => $evidences->where('skill_id', $skill->id)->count(),
                'verified_evidence_count' => $evidences->where('skill_id', $skill->id)->whereNotNull('verified_at')->count(),
            ])->values(),
            'credentials' => $evidences->map(fn (SkillEvidence $evidence) => $this->credential($evidence))->values(),
            'standards' => [
                'current_format' => 'lms-evidence-passport-v1',
                'readiness' => ['Open Badges 3.0', 'CLR 2.0', 'CASE 1.1', 'W3C Verifiable Credentials 2.0'],
                'compliance_claimed' => false,
            ],
            'generated_at' => now()->toIso8601String(),
        ];
    }

    public function credential(SkillEvidence $evidence): array
    {
        $evidence->loadMissing(['skill.translations', 'issuer.professionalProfile', 'user.professionalProfile']);
        $canonical = [
            'id' => $evidence->public_id,
            'holder' => $evidence->user->professionalProfile?->public_id,
            'skill' => $evidence->skill->public_id,
            'type' => $evidence->evidence_type,
            'level' => (int) $evidence->level,
            'score' => $evidence->score !== null ? (int) $evidence->score : null,
            'verified_at' => optional($evidence->verified_at)->toIso8601String(),
        ];

        return $canonical + [
            'skill_title' => $evidence->skill->title,
            'issuer' => $evidence->issuer ? ['name' => $evidence->issuer->full_name, 'portfolio' => $evidence->issuer->professionalProfile?->public_url] : null,
            'issued_at' => optional($evidence->created_at)->toIso8601String(),
            'verified' => $evidence->verified_at !== null,
            'integrity' => ['algorithm' => 'sha256', 'digest' => hash('sha256', json_encode($canonical, JSON_UNESCAPED_SLASHES))],
            'verification_url' => url('/credentials/' . $evidence->public_id),
        ];
    }
}
