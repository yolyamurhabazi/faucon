<?php

namespace App\Events;

use App\Models\UserSkill;
use Illuminate\Foundation\Events\Dispatchable;
use Illuminate\Queue\SerializesModels;

class SkillLevelChanged
{
    use Dispatchable, SerializesModels;
    public function __construct(public UserSkill $userSkill, public array $before) {}
}
