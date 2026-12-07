<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Str;

class ImpactGoal extends Model
{
    protected $guarded = ['id'];
    protected $casts = [
        'constraints' => 'array',
        'insights_enabled' => 'boolean',
        'target_date' => 'date',
        'achieved_at' => 'datetime',
    ];

    protected static function booted(): void
    {
        static::creating(fn (self $goal) => $goal->public_id ??= (string) Str::uuid());
    }

    public function user() { return $this->belongsTo(User::class); }
    public function skills() { return $this->belongsToMany(Skill::class, 'impact_goal_skills', 'goal_id', 'skill_id')->withPivot(['importance', 'target_level', 'source'])->withTimestamps(); }
    public function paths() { return $this->hasMany(ImpactPath::class, 'goal_id'); }
    public function activePath() { return $this->hasOne(ImpactPath::class, 'goal_id')->where('status', 'active')->latestOfMany('version'); }
    public function outcomes() { return $this->hasMany(ProfessionalOutcome::class, 'goal_id'); }
}
