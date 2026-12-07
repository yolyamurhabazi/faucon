<?php

namespace App\Services\Professional;

use App\Models\ProfessionalVerification;
use App\User;

class ReputationService
{
    public function dimensions(User $user): array
    {
        $skills = $user->professionalSkills()->get();
        $contracts = $user->freelanceServices()->withCount('packages')->get();

        $verifications = ProfessionalVerification::query()->where('user_id', $user->id)->where('status', 'verified')->pluck('type');
        $verifiedReviews = \DB::table('professional_reviews')->where('reviewee_id', $user->id)->where('status', 'published')->count();
        $completedContracts = \DB::table('freelance_contracts')->where(fn ($query) => $query->where('client_id', $user->id)->orWhere('freelancer_id', $user->id))->where('status', 'completed')->count();

        return [
            'contact_trust' => $verifications->contains('contact') || $user->verified ? 100 : 40,
            'skill_evidence' => min(100, $skills->sum(fn ($skill) => match ($skill->pivot->status) {
                'verified' => 20, 'endorsed', 'demonstrated' => 15, 'assessed', 'acquired' => 10, default => 3,
            })),
            'certifications' => min(100, $user->certificates()->count() * 20),
            'project_delivery' => min(100, $user->professionalProjects()->where('status', 'published')->count() * 20),
            'community' => min(100, ($user->professionalPosts()->count() * 4) + ($user->following()->count() * 2)),
            'marketplace_delivery' => min(100, ($completedContracts * 20) + ($verifiedReviews * 10)),
            'identity_verification' => $verifications->contains('identity') ? 100 : 0,
            'payment_verification' => $verifications->contains('payment') ? 100 : 0,
            'marketplace_readiness' => $contracts->isNotEmpty() ? 50 : 10,
        ];
    }
}
