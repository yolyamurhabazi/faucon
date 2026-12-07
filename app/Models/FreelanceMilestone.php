<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Str;

class FreelanceMilestone extends Model
{
    protected $guarded = ['id'];
    protected $casts = ['due_date' => 'date', 'submitted_at' => 'datetime', 'approved_at' => 'datetime'];
    protected static function booted(): void { static::creating(fn (self $milestone) => $milestone->public_id ??= (string) Str::uuid()); }
    public function contract() { return $this->belongsTo(FreelanceContract::class); }
}
