<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Str;

class ProfessionalReport extends Model
{
    protected $guarded = ['id'];
    protected static function booted(): void { static::creating(fn (self $report) => $report->public_id ??= (string) Str::uuid()); }
    public function reporter() { return $this->belongsTo(User::class, 'reporter_id'); }
    public function moderator() { return $this->belongsTo(User::class, 'moderator_id'); }
    public function reportable() { return $this->morphTo(); }
}
