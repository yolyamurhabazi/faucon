<?php

namespace App\Events;

use App\Models\ImpactPath;
use Illuminate\Foundation\Events\Dispatchable;
use Illuminate\Queue\SerializesModels;

class ImpactPathGenerated
{
    use Dispatchable, SerializesModels;
    public function __construct(public ImpactPath $path) {}
}
