<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Model;

class ProfessionalSocialEvent extends Model
{
    public $timestamps = false;
    protected $guarded = ['id'];
    protected $casts = ['payload' => 'array', 'created_at' => 'datetime'];
    public function subject() { return $this->morphTo(); }
}
