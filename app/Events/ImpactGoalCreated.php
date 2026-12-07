<?php

namespace App\Events;

use App\Models\ImpactGoal;
use Illuminate\Foundation\Events\Dispatchable;
use Illuminate\Queue\SerializesModels;

class ImpactGoalCreated
{
    use Dispatchable, SerializesModels;
    public function __construct(public ImpactGoal $goal) {}
}
