<?php

namespace App\Policies;

use App\Models\ResearchRecord;
use App\Services\Research\ResearchSettingsService;
use App\User;

class ResearchRecordPolicy
{
    public function view(?User $user, ResearchRecord $record): bool
    {
        if ($user && $user->id !== $record->owner_id && !$user->isAdmin()
            && app(\App\Services\Professional\ProfessionalAccessService::class)->usersAreBlocked((int) $user->id, (int) $record->owner_id)) {
            return false;
        }
        return (in_array($record->status, ResearchRecord::PUBLIC_STATUSES, true) && $record->published_at)
            || ($user && ($user->id === $record->owner_id || $user->isAdmin()));
    }
    public function create(User $user): bool
    {
        return !app(ResearchSettingsService::class)->get('submission_requires_verified_user', true) || (bool) $user->verified || $user->isAdmin();
    }
    public function update(User $user, ResearchRecord $record): bool
    {
        return ($user->id === $record->owner_id && in_array($record->status, ['draft', 'changes_requested'], true)) || $user->isAdmin();
    }
    public function submit(User $user, ResearchRecord $record): bool
    {
        return $user->id === $record->owner_id && in_array($record->status, ['draft', 'changes_requested'], true) && $this->create($user);
    }
    public function upload(User $user, ResearchRecord $record): bool { return $this->update($user, $record); }
    public function link(User $user, ResearchRecord $record): bool
    {
        return ($user->id === $record->owner_id && !in_array($record->status, ['withdrawn', 'retracted'], true)) || $user->isAdmin();
    }
    public function moderate(User $user): bool { return $user->isAdmin() || $user->can('admin_research_moderation'); }
}
