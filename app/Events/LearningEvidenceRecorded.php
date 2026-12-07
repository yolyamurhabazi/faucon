<?php

namespace App\Events;

use App\Models\SkillEvidence;
use Illuminate\Foundation\Events\Dispatchable;
use Illuminate\Queue\SerializesModels;

class LearningEvidenceRecorded
{
    use Dispatchable, SerializesModels;
    public function __construct(public SkillEvidence $evidence) {}
}
