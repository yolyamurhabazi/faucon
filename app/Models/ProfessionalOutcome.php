<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Str;

class ProfessionalOutcome extends Model
{
    protected $guarded = ['id'];
    protected $casts = ['metadata' => 'array', 'occurred_at' => 'date', 'verified_at' => 'datetime'];

    protected static function booted(): void
    {
        static::creating(fn (self $outcome) => $outcome->public_id ??= (string) Str::uuid());
    }

    public function user() { return $this->belongsTo(User::class); }
    public function goal() { return $this->belongsTo(ImpactGoal::class, 'goal_id'); }
    public function source() { return $this->morphTo(); }
    public function verifier() { return $this->belongsTo(User::class, 'verifier_id'); }
}
