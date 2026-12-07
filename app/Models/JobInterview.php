<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Str;

class JobInterview extends Model
{
    protected $guarded = ['id'];
    protected $casts = ['scheduled_at' => 'datetime'];
    protected static function booted(): void { static::creating(fn (self $interview) => $interview->public_id ??= (string) Str::uuid()); }
    public function jobRequest() { return $this->belongsTo(JobRequest::class); }
    public function creator() { return $this->belongsTo(User::class, 'created_by'); }
}
