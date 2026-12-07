<?php

namespace App\Policies;

use App\Models\ResearchFile;
use App\Services\Research\ResearchFileAccessService;
use App\User;

class ResearchFilePolicy
{
    public function view(?User $user, ResearchFile $file): bool
    {
        return app(ResearchFileAccessService::class)->canAccess($user, $file);
    }
}
