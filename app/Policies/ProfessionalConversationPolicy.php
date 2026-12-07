<?php

namespace App\Policies;

use App\Models\ProfessionalConversation;
use App\User;

class ProfessionalConversationPolicy
{
    public function view(User $user, ProfessionalConversation $conversation): bool { return $conversation->participants()->where('users.id', $user->id)->exists(); }
    public function send(User $user, ProfessionalConversation $conversation): bool { return $this->view($user, $conversation); }
}
