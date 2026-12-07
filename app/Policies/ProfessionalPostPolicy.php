<?php

namespace App\Policies;

use App\Models\ProfessionalPost;
use App\User;

class ProfessionalPostPolicy
{
    public function view(?User $user, ProfessionalPost $post): bool { return app(\App\Services\Professional\ProfessionalFeedService::class)->canView($user, $post); }
    public function interact(User $user, ProfessionalPost $post): bool { return $this->view($user, $post) && !app(\App\Services\Professional\ProfessionalAccessService::class)->usersAreBlocked($user->id, $post->author_id); }
    public function update(User $user, ProfessionalPost $post): bool { return $user->id === $post->author_id || $user->isAdmin(); }
    public function delete(User $user, ProfessionalPost $post): bool { return $this->update($user, $post); }
}
