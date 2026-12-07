<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Str;

class FreelanceDispute extends Model
{
    protected $guarded = ['id'];
    protected static function booted(): void { static::creating(fn (self $dispute) => $dispute->public_id ??= (string) Str::uuid()); }
    public function contract() { return $this->belongsTo(FreelanceContract::class); }
    public function milestone() { return $this->belongsTo(FreelanceMilestone::class); }
    public function opener() { return $this->belongsTo(User::class, 'opened_by'); }
}
