<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Str;

class ImpactPath extends Model
{
    protected $guarded = ['id'];
    protected $casts = ['explanation' => 'array', 'generated_at' => 'datetime'];

    protected static function booted(): void
    {
        static::creating(fn (self $path) => $path->public_id ??= (string) Str::uuid());
    }

    public function goal() { return $this->belongsTo(ImpactGoal::class, 'goal_id'); }
    public function steps() { return $this->hasMany(ImpactPathStep::class, 'path_id')->orderBy('position'); }
}
