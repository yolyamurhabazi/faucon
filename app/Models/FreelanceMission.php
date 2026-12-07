<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\SoftDeletes;
use Illuminate\Support\Str;

class FreelanceMission extends Model
{
    use SoftDeletes;
    protected $guarded = ['id'];
    protected $casts = ['deadline' => 'date'];

    protected static function booted(): void
    {
        static::creating(fn (self $mission) => $mission->public_id ??= (string) Str::uuid());
    }

    public function client() { return $this->belongsTo(User::class, 'client_id'); }
    public function publisher() { return $this->morphTo(); }
    public function proposals() { return $this->hasMany(FreelanceProposal::class, 'mission_id'); }
    public function skills() { return $this->morphToMany(Skill::class, 'skillable', 'skillables')->withPivot(['importance', 'target_level', 'weight']); }
}
