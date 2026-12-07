<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;

class ProfessionalReaction extends Model
{
    protected $guarded = ['id'];
    public function user() { return $this->belongsTo(User::class); }
    public function reactable() { return $this->morphTo(); }
}
