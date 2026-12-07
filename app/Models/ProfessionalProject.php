<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\SoftDeletes;
use Illuminate\Support\Str;

class ProfessionalProject extends Model
{
    use SoftDeletes;
    protected $guarded = ['id'];

    protected static function booted(): void
    {
        static::creating(fn (self $project) => $project->public_id ??= (string) Str::uuid());
    }

    public function owner() { return $this->belongsTo(User::class, 'owner_id'); }
    public function projectable() { return $this->morphTo(); }
    public function members() { return $this->belongsToMany(User::class, 'project_members', 'project_id', 'user_id')->withPivot(['role', 'status'])->withTimestamps(); }
    public function media() { return $this->hasMany(ProjectMedia::class, 'project_id'); }
    public function skills() { return $this->morphToMany(Skill::class, 'skillable', 'skillables')->withPivot(['importance', 'target_level', 'weight']); }
    public function reactions() { return $this->morphMany(ProfessionalReaction::class, 'reactable'); }
    public function comments() { return $this->morphMany(ProfessionalComment::class, 'commentable'); }
    public function researchRecords() { return $this->morphToMany(ResearchRecord::class, 'recordable', 'research_recordables')->withPivot('relation_role')->withTimestamps(); }
}
