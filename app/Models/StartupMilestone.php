<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Model;

class StartupMilestone extends Model
{
    protected $guarded = ['id'];
    protected $casts = ['target_date' => 'date', 'completed_at' => 'date'];
    public function startup() { return $this->belongsTo(Startup::class); }
}
