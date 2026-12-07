<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;

class ProfessionalVerification extends Model
{
    protected $guarded = ['id'];
    protected $casts = ['metadata' => 'array', 'verified_at' => 'datetime', 'expires_at' => 'datetime'];
    public function user() { return $this->belongsTo(User::class); }
    public function subject() { return $this->morphTo(); }
}
