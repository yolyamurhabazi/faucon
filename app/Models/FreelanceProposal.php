<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Str;

class FreelanceProposal extends Model
{
    protected $guarded = ['id'];
    protected static function booted(): void { static::creating(fn (self $proposal) => $proposal->public_id ??= (string) Str::uuid()); }
    public function mission() { return $this->belongsTo(FreelanceMission::class, 'mission_id'); }
    public function freelancer() { return $this->belongsTo(User::class, 'freelancer_id'); }
}
