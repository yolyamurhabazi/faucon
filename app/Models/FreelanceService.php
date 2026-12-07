<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\SoftDeletes;
use Illuminate\Support\Str;

class FreelanceService extends Model
{
    use SoftDeletes;
    protected $guarded = ['id'];
    protected static function booted(): void { static::creating(fn (self $service) => $service->public_id ??= (string) Str::uuid()); }
    public function freelancer() { return $this->belongsTo(User::class, 'freelancer_id'); }
    public function packages() { return $this->hasMany(FreelanceServicePackage::class, 'service_id'); }
    public function skills() { return $this->morphToMany(Skill::class, 'skillable', 'skillables')->withPivot(['importance', 'target_level', 'weight']); }
}
