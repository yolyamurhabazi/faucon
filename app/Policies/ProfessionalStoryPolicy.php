<?php

namespace App\Policies;

use App\Models\ProfessionalStory;
use App\Services\Professional\ProfessionalStoryService;
use App\User;

class ProfessionalStoryPolicy
{
    public function view(?User $user, ProfessionalStory $story): bool
    {
        return app(ProfessionalStoryService::class)->canView($user, $story);
    }

    public function delete(User $user, ProfessionalStory $story): bool
    {
        return (int) $story->author_id === (int) $user->id;
    }
}
