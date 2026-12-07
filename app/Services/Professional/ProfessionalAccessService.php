<?php

namespace App\Services\Professional;

use App\Models\Follow;
use App\Models\ProfessionalProfile;
use App\User;
use Illuminate\Database\Eloquent\Builder;
use Illuminate\Support\Collection;
use Illuminate\Support\Facades\DB;

class ProfessionalAccessService
{
    public function usersAreBlocked(int $firstUserId, int $secondUserId): bool
    {
        return DB::table('professional_blocks')
            ->where(fn ($query) => $query->where('blocker_id', $firstUserId)->where('blocked_id', $secondUserId))
            ->orWhere(fn ($query) => $query->where('blocker_id', $secondUserId)->where('blocked_id', $firstUserId))
            ->exists();
    }

    public function blockedUserIds(int $userId): array
    {
        return DB::table('professional_blocks')
            ->where('blocker_id', $userId)->orWhere('blocked_id', $userId)
            ->get()->map(fn ($block) => (int) ((int) $block->blocker_id === $userId ? $block->blocked_id : $block->blocker_id))
            ->unique()->values()->all();
    }

    public function excludeBlockedAuthors(Builder $query, string $authorColumn, int $userId): Builder
    {
        $ids = $this->blockedUserIds($userId);
        return $ids ? $query->whereNotIn($authorColumn, $ids) : $query;
    }

    /**
     * People with whom the user has an established social relationship.
     *
     * The LMS currently contains three compatible relationship stores. We
     * deliberately merge them here so messaging never leaks the complete user
     * directory and old profile follows keep working during the migration to
     * professional connections.
     */
    public function messagingContactIds(int $userId): array
    {
        $ids = collect();

        $connections = DB::table('professional_connections')
            ->where('status', 'accepted')
            ->where(fn ($query) => $query->where('requester_id', $userId)->orWhere('addressee_id', $userId))
            ->get(['requester_id', 'addressee_id']);
        $ids = $ids->merge($connections->map(fn ($connection) => (int) (
            (int) $connection->requester_id === $userId ? $connection->addressee_id : $connection->requester_id
        )));

        $legacyFollows = DB::table('follows')
            ->where('status', Follow::$accepted)
            ->where(fn ($query) => $query->where('follower', $userId)->orWhere('user_id', $userId))
            ->get(['follower', 'user_id']);
        $ids = $ids->merge($legacyFollows->map(fn ($follow) => (int) (
            (int) $follow->follower === $userId ? $follow->user_id : $follow->follower
        )));

        $ids = $ids->merge($this->professionalFollowContactIds($userId));

        return $ids->filter(fn ($id) => $id && (int) $id !== $userId)
            ->diff($this->blockedUserIds($userId))
            ->unique()->values()->map(fn ($id) => (int) $id)->all();
    }

    public function usersCanMessage(int $firstUserId, int $secondUserId): bool
    {
        if ($firstUserId === $secondUserId || $this->usersAreBlocked($firstUserId, $secondUserId)) {
            return false;
        }

        return in_array($secondUserId, $this->messagingContactIds($firstUserId), true);
    }

    private function professionalFollowContactIds(int $userId): Collection
    {
        $userMorph = (new User())->getMorphClass();
        $profileMorph = (new ProfessionalProfile())->getMorphClass();
        $profileId = DB::table('professional_profiles')->where('user_id', $userId)->value('id');

        $outgoing = DB::table('professional_follows')
            ->where('user_id', $userId)
            ->where(function ($query) use ($userMorph, $profileMorph) {
                $query->where('followable_type', $userMorph)
                    ->orWhere('followable_type', $profileMorph);
            })->get(['followable_type', 'followable_id']);

        $ids = $outgoing->where('followable_type', $userMorph)->pluck('followable_id');
        $profileTargets = $outgoing->where('followable_type', $profileMorph)->pluck('followable_id');
        if ($profileTargets->isNotEmpty()) {
            $ids = $ids->merge(DB::table('professional_profiles')->whereIn('id', $profileTargets)->pluck('user_id'));
        }

        $incoming = DB::table('professional_follows')
            ->where(function ($query) use ($userId, $profileId, $userMorph, $profileMorph) {
                $query->where(fn ($direct) => $direct->where('followable_type', $userMorph)->where('followable_id', $userId));
                if ($profileId) {
                    $query->orWhere(fn ($profile) => $profile->where('followable_type', $profileMorph)->where('followable_id', $profileId));
                }
            })->pluck('user_id');

        return $ids->merge($incoming);
    }
}
