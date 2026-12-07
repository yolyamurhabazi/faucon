<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Model;

class IncubationApplication extends Model
{
    protected $guarded = ['id'];
    public function program() { return $this->belongsTo(IncubationProgram::class, 'program_id'); }
    public function startup() { return $this->belongsTo(Startup::class); }
}
