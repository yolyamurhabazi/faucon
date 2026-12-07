<?php

namespace App\Policies;

use App\Models\FreelanceContract;
use App\User;

class FreelanceContractPolicy
{
    public function view(User $user, FreelanceContract $contract): bool { return in_array($user->id, [$contract->client_id, $contract->freelancer_id], true); }
    public function update(User $user, FreelanceContract $contract): bool { return $this->view($user, $contract) && !in_array($contract->status, ['completed', 'canceled'], true); }
}
