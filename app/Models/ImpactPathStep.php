<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Str;

class ImpactPathStep extends Model
{
    protected $guarded = ['id'];
    protected $casts = ['metadata' => 'array', 'due_at' => 'date', 'completed_at' => 'datetime', 'is_required' => 'boolean'];

    protected static function booted(): void
    {
        static::creating(fn (self $step) => $step->public_id ??= (string) Str::uuid());
    }

    public function path() { return $this->belongsTo(ImpactPath::class, 'path_id'); }
    public function related() { return $this->morphTo(); }
    public function completionEvidence() { return $this->belongsTo(SkillEvidence::class, 'completion_evidence_id'); }
}
