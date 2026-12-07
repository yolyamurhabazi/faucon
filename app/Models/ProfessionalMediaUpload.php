<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Str;

class ProfessionalMediaUpload extends Model
{
    protected $guarded = ['id'];
    protected $casts = ['parts' => 'array', 'expires_at' => 'datetime'];

    protected static function booted(): void
    {
        static::creating(fn (self $upload) => $upload->public_id ??= (string) Str::uuid());
    }

    public function user() { return $this->belongsTo(User::class); }
    public function post() { return $this->belongsTo(ProfessionalPost::class); }
}
