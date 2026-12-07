<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;

class UserSkill extends Model
{
    protected $guarded = ['id'];
    protected $casts = ['is_visible' => 'boolean'];

    public function user() { return $this->belongsTo(User::class); }
    public function skill() { return $this->belongsTo(Skill::class); }
    public function evidences() { return $this->hasMany(SkillEvidence::class, 'skill_id', 'skill_id')->where('user_id', $this->user_id); }
}
