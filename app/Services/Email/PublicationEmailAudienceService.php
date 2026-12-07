<?php

namespace App\Services\Email;

use App\Models\Job;
use App\Models\JobAlert;
use App\Models\ProfessionalProfile;
use App\Models\ProfessionalProject;
use App\Models\ResearchRecord;
use App\Models\ResearchSavedSearch;
use App\Models\Skill;
use App\Models\Startup;
use App\Services\Professional\ProfessionalAccessService;
use App\Services\Research\Contracts\ResearchSearchEngine;
use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Http\Request;
use Illuminate\Support\Collection;
use Illuminate\Support\Facades\DB;

class PublicationEmailAudienceService
{
    public function __construct(
        private ProfessionalAccessService $access,
        private ResearchSearchEngine $researchSearch
    ) {
    }

    public function for(Model $content): Collection
    {
        $ownerId = $this->ownerId($content);
        $ids = collect($this->networkUserIds($ownerId));

        if ($content instanceof Job) {
            $ids = $ids->merge($this->jobAlertUserIds($content))->merge($this->jobSkillUserIds($content));
        } elseif ($content instanceof ProfessionalProject) {
            $ids = $ids->merge($this->followableUserIds($content));
            $ids = $ids->merge($this->skillFollowerUserIds($content->skills()->pluck('skills.id')->all()));
            if ($content->looking_for_collaborators) {
                $ids = $ids->merge($this->skilledFreelancerIds($content->skills()->pluck('skills.id')->all()));
            }
        } elseif ($content instanceof Startup) {
            $ids = $ids->merge($this->followableUserIds($content));
        } elseif ($content instanceof ResearchRecord) {
            $ids = $ids->merge($this->researchAlertUserIds($content));
        }

        $ids = $ids->map(fn ($id) => (int) $id)->filter()->unique()->reject(fn ($id) => $id === $ownerId);
        if ($ids->isEmpty()) {
            return collect();
        }

        $limit = max(1, min(5000, (int) config('mail.publication_audience_limit', 250)));

        return User::query()
            ->whereIn('id', $ids)
            ->where('status', User::$active)
            ->whereNotNull('email')->where('email', '<>', '')
            ->orderBy('id')->limit($limit)->get()
            ->reject(fn (User $user) => $ownerId && $this->access->usersAreBlocked($ownerId, (int) $user->id))
            ->values();
    }

    private function networkUserIds(?int $ownerId): array
    {
        if (!$ownerId) {
            return [];
        }

        $ids = collect();
        $profileId = ProfessionalProfile::query()->where('user_id', $ownerId)->value('id');
        if ($profileId) {
            $ids = $ids->merge(DB::table('professional_follows')
                ->where('followable_type', (new ProfessionalProfile())->getMorphClass())
                ->where('followable_id', $profileId)->pluck('user_id'));
        }

        $connections = DB::table('professional_connections')->where('status', 'accepted')
            ->where(fn ($query) => $query->where('requester_id', $ownerId)->orWhere('addressee_id', $ownerId))
            ->get(['requester_id', 'addressee_id']);

        return $ids->merge($connections->map(fn ($connection) => (int) $connection->requester_id === $ownerId
            ? $connection->addressee_id
            : $connection->requester_id))->unique()->values()->all();
    }

    private function followableUserIds(Model $content): array
    {
        return DB::table('professional_follows')
            ->where('followable_type', $content->getMorphClass())
            ->where('followable_id', $content->getKey())
            ->pluck('user_id')->all();
    }

    private function jobAlertUserIds(Job $job): array
    {
        return JobAlert::query()->where('active', true)->where('frequency', 'instant')->limit(2000)->get()
            ->filter(fn (JobAlert $alert) => $this->jobMatchesFilters($job, (array) $alert->filters))
            ->pluck('user_id')->all();
    }

    private function jobSkillUserIds(Job $job): array
    {
        $skillIds = $job->professionalSkills()->pluck('skills.id');
        if ($skillIds->isEmpty()) {
            return [];
        }

        return DB::table('user_skills')->join('professional_profiles', 'professional_profiles.user_id', '=', 'user_skills.user_id')
            ->whereIn('user_skills.skill_id', $skillIds)
            ->whereIn('professional_profiles.availability', ['open_to_work', 'open_to_both'])
            ->where('professional_profiles.is_public', true)
            ->distinct()->pluck('user_skills.user_id')->all();
    }

    private function skillFollowerUserIds(array $skillIds): array
    {
        if (!$skillIds) {
            return [];
        }

        return DB::table('professional_follows')
            ->where('followable_type', (new Skill())->getMorphClass())
            ->whereIn('followable_id', $skillIds)->pluck('user_id')->all();
    }

    private function skilledFreelancerIds(array $skillIds): array
    {
        if (!$skillIds) {
            return [];
        }

        return DB::table('user_skills')->join('professional_profiles', 'professional_profiles.user_id', '=', 'user_skills.user_id')
            ->whereIn('user_skills.skill_id', $skillIds)
            ->whereIn('professional_profiles.availability', ['open_to_freelance', 'open_to_both'])
            ->where('professional_profiles.is_public', true)->distinct()->pluck('user_skills.user_id')->all();
    }

    private function researchAlertUserIds(ResearchRecord $record): array
    {
        return ResearchSavedSearch::query()->where('alerts_enabled', true)->limit(2000)->get()
            ->filter(function (ResearchSavedSearch $saved) use ($record) {
                $filters = array_filter((array) $saved->filters, fn ($value) => is_scalar($value) && $value !== '');
                $request = Request::create('/research', 'GET', $filters);

                return $this->researchSearch->query($request, (int) $saved->user_id)
                    ->whereKey($record->id)->exists();
            })->pluck('user_id')->all();
    }

    private function jobMatchesFilters(Job $job, array $filters): bool
    {
        if (!empty($filters['category_id']) && (int) $filters['category_id'] !== (int) $job->category_id) return false;
        if (!empty($filters['work_arrangement']) && $filters['work_arrangement'] !== $job->work_arrangement) return false;
        if (!empty($filters['employment_type_id']) && (int) $filters['employment_type_id'] !== (int) $job->employment_type_id) return false;
        if (!empty($filters['search'])) {
            $haystack = mb_strtolower(strip_tags($job->title . ' ' . $job->summary . ' ' . $job->description));
            if (!str_contains($haystack, mb_strtolower(trim((string) $filters['search'])))) return false;
        }
        if (!empty($filters['skill_id']) && !$job->professionalSkills()->whereKey((int) $filters['skill_id'])->exists()) return false;

        return true;
    }

    private function ownerId(Model $content): ?int
    {
        $id = $content instanceof Job ? $content->creator_id : $content->owner_id;

        return $id ? (int) $id : null;
    }
}
