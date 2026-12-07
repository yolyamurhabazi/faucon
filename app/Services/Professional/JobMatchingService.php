<?php

namespace App\Services\Professional;

use App\Models\Job;
use App\Models\Webinar;
use App\User;

class JobMatchingService
{
    public function __construct(private ProfessionalSettingsService $settings)
    {
    }

    public function score(User $user, Job $job): array
    {
        $requirements = $job->professionalSkills()->get();
        $userSkills = $user->professionalSkills()->get()->keyBy('id');

        $required = $requirements->where('pivot.importance', 'required');
        $preferred = $requirements->where('pivot.importance', 'preferred');
        $all = $required->concat($preferred);

        $skillRatio = $all->isEmpty() ? 1 : $all->avg(function ($skill) use ($userSkills) {
            $candidate = $userSkills->get($skill->id);
            if (!$candidate) {
                return 0;
            }
            return min(1, max(0.25, ((int) $candidate->pivot->level) / max(1, (int) $skill->pivot->target_level)));
        });

        $evidenceRatio = $all->isEmpty() ? 1 : $all->avg(function ($skill) use ($userSkills) {
            $candidate = $userSkills->get($skill->id);
            if (!$candidate) {
                return 0;
            }
            return match ($candidate->pivot->status) {
                'verified' => 1,
                'endorsed', 'demonstrated' => .8,
                'assessed', 'acquired' => .65,
                'learning' => .35,
                default => .2,
            };
        });

        $profile = $user->professionalProfile;
        $experienceRatio = min(1, (($user->professionalProjects()->where('status', 'published')->count() * .25) + ($user->certificates()->count() * .2)));
        $locationRatio = $this->locationRatio($profile, $job);
        $preferenceRatio = $this->preferenceRatio($profile, $job);

        $weights = $this->settings->get('matching_weights');
        $components = [
            'skills' => round($skillRatio * $weights['skills'], 2),
            'evidence' => round($evidenceRatio * $weights['evidence'], 2),
            'experience' => round($experienceRatio * $weights['experience'], 2),
            'location_availability' => round($locationRatio * $weights['location_availability'], 2),
            'preferences' => round($preferenceRatio * $weights['preferences'], 2),
        ];

        $missing = $required->filter(fn ($skill) => !$userSkills->has($skill->id))->map(fn ($skill) => [
            'id' => $skill->public_id,
            'title' => $skill->title,
            'target_level' => (int) $skill->pivot->target_level,
        ])->values();

        $missingIds = $required->filter(fn ($skill) => !$userSkills->has($skill->id))->pluck('id');
        $recommendedCourses = $missingIds->isEmpty()
            ? collect()
            : Webinar::query()
                ->where('status', 'active')
                ->whereHas('professionalSkills', fn ($query) => $query->whereIn('skills.id', $missingIds))
                ->with('translations')
                ->limit(5)
                ->get()
                ->map(fn (Webinar $course) => [
                    'slug' => $course->slug,
                    'title' => $course->title,
                    'url' => $course->getUrl(),
                ]);

        return [
            'score' => round(array_sum($components), 2),
            'components' => $components,
            'weights' => $weights,
            'matched_skills' => $all->filter(fn ($skill) => $userSkills->has($skill->id))->count(),
            'required_skills' => $all->count(),
            'missing_skills' => $missing,
            'recommended_courses' => $recommendedCourses->values(),
        ];
    }

    private function locationRatio($profile, Job $job): float
    {
        if ($job->work_arrangement === 'remote') {
            return 1;
        }
        if (!$profile) {
            return .3;
        }
        return $profile->preferred_work_arrangement === $job->work_arrangement ? 1 : .5;
    }

    private function preferenceRatio($profile, Job $job): float
    {
        if (!$profile || $profile->availability === 'unavailable') {
            return .25;
        }
        return in_array($profile->availability, ['open_to_work', 'open_to_both'], true) ? 1 : .5;
    }
}
