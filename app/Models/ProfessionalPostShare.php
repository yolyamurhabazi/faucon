<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Model;

class ProfessionalPostShare extends Model
{
    protected $guarded = ['id'];
    public function post() { return $this->belongsTo(ProfessionalPost::class, 'post_id'); }
}
