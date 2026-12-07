<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Str;

class SkillEvidence extends Model
{
    protected $table = 'skill_evidences';
    public $timestamps = false;
    protected $guarded = ['id'];
    protected $casts = ['metadata' => 'array', 'verified_at' => 'datetime', 'created_at' => 'datetime'];

    protected static function booted(): void
    {
        static::creating(function (self $evidence) {
            $evidence->public_id ??= (string) Str::uuid();
            $evidence->created_at ??= now();
        });
    }

    public function user() { return $this->belongsTo(User::class); }
    public function skill() { return $this->belongsTo(Skill::class); }
    public function source() { return $this->morphTo(); }
    public function issuer() { return $this->belongsTo(User::class, 'issuer_id'); }
}
