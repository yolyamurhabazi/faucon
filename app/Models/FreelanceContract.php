<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\SoftDeletes;
use Illuminate\Support\Str;

class FreelanceContract extends Model
{
    use SoftDeletes;
    protected $guarded = ['id'];
    protected $casts = ['client_accepted_at' => 'datetime', 'freelancer_accepted_at' => 'datetime'];
    protected static function booted(): void { static::creating(fn (self $contract) => $contract->public_id ??= (string) Str::uuid()); }
    public function client() { return $this->belongsTo(User::class, 'client_id'); }
    public function freelancer() { return $this->belongsTo(User::class, 'freelancer_id'); }
    public function mission() { return $this->belongsTo(FreelanceMission::class, 'mission_id'); }
    public function service() { return $this->belongsTo(FreelanceService::class, 'service_id'); }
    public function milestones() { return $this->hasMany(FreelanceMilestone::class, 'contract_id'); }
}
