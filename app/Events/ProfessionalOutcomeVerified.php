<?php

namespace App\Events;

use App\Models\ProfessionalOutcome;
use Illuminate\Foundation\Events\Dispatchable;
use Illuminate\Queue\SerializesModels;

class ProfessionalOutcomeVerified
{
    use Dispatchable, SerializesModels;
    public function __construct(public ProfessionalOutcome $outcome) {}
}
