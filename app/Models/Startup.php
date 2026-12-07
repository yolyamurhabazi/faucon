<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\SoftDeletes;
use Illuminate\Support\Str;

class Startup extends Model
{
    use SoftDeletes;
    protected $guarded = ['id'];
    protected $casts = ['traction' => 'array'];

    protected static function booted(): void
    {
        static::creating(fn (self $startup) => $startup->public_id ??= (string) Str::uuid());
    }

    public function owner() { return $this->belongsTo(User::class, 'owner_id'); }
    public function members() { return $this->belongsToMany(User::class, 'startup_members')->withPivot(['role', 'title', 'status'])->withTimestamps(); }
    public function projects() { return $this->morphMany(ProfessionalProject::class, 'projectable'); }
    public function jobs() { return $this->hasMany(Job::class); }
    public function missions() { return $this->morphMany(FreelanceMission::class, 'publisher'); }
    public function milestones() { return $this->hasMany(StartupMilestone::class); }
    public function incubationPrograms() { return $this->belongsToMany(IncubationProgram::class, 'incubation_applications', 'startup_id', 'program_id')->withPivot(['motivation', 'status'])->withTimestamps(); }
    public function mentorshipSessions() { return $this->hasMany(MentorshipSession::class); }
    public function researchRecords() { return $this->morphToMany(ResearchRecord::class, 'recordable', 'research_recordables')->withPivot('relation_role')->withTimestamps(); }
}
