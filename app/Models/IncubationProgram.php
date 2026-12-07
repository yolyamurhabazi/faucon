<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Str;

class IncubationProgram extends Model
{
    protected $guarded = ['id'];
    protected $casts = ['applications_open_at' => 'date', 'applications_close_at' => 'date', 'starts_at' => 'date', 'ends_at' => 'date'];
    protected static function booted(): void { static::creating(fn (self $program) => $program->public_id ??= (string) Str::uuid()); }
    public function organization() { return $this->belongsTo(User::class, 'organization_id'); }
    public function startups() { return $this->belongsToMany(Startup::class, 'incubation_applications', 'program_id', 'startup_id')->withPivot(['motivation', 'status'])->withTimestamps(); }
}
