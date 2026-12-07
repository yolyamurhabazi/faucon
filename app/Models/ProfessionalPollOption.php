<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Str;

class ProfessionalPollOption extends Model
{
    protected $guarded = ['id'];
    protected static function booted(): void { static::creating(fn (self $option) => $option->public_id ??= (string) Str::uuid()); }
    public function post() { return $this->belongsTo(ProfessionalPost::class, 'post_id'); }
}
