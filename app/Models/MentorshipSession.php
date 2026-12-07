<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;

class MentorshipSession extends Model
{
    protected $guarded = ['id'];
    protected $casts = ['scheduled_at' => 'datetime'];
    public function program() { return $this->belongsTo(IncubationProgram::class, 'program_id'); }
    public function startup() { return $this->belongsTo(Startup::class); }
    public function mentor() { return $this->belongsTo(User::class, 'mentor_id'); }
}
