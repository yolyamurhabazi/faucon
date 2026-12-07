<?php

namespace App\Services\Research;

use App\Models\ResearchFile;
use App\Models\ResearchRecord;
use App\Services\Professional\ProfessionalAccessService;
use App\User;

class ResearchFileAccessService
{
    public function __construct(private ProfessionalAccessService $professionalAccess)
    {
    }

    public function canAccess(?User $user, ResearchFile $file): bool
    {
        $record = $file->version?->record;
        if (!$record) {
            return false;
        }
        if ($user && ($user->id === $record->owner_id || $user->isAdmin())) {
            return true;
        }
        if ($user && $this->professionalAccess->usersAreBlocked((int) $user->id, (int) $record->owner_id)) {
            return false;
        }
        if (!in_array($record->status, ResearchRecord::PUBLIC_STATUSES, true) || $record->status === 'retracted') {
            return false;
        }
        if (!$this->isScanAcceptable($file)) {
            return false;
        }

        $access = $file->access_level === 'inherit' ? $record->access_level : $file->access_level;
        $embargoUntil = $file->embargo_until ?: $record->embargo_until;
        if ($access === 'embargo') {
            return $embargoUntil && $embargoUntil->isPast();
        }
        if ($access === 'authenticated') {
            return (bool) $user;
        }

        return $access === 'public';
    }

    public function isScanAcceptable(ResearchFile $file): bool
    {
        if ($file->virus_scan_status === 'clean') {
            return true;
        }

        return $file->virus_scan_status === 'not_configured'
            && !app(ResearchSettingsService::class)->get('require_antivirus', false);
    }
}
