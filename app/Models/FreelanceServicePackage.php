<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Model;

class FreelanceServicePackage extends Model
{
    protected $guarded = ['id'];
    protected $casts = ['deliverables' => 'array'];
    public function service() { return $this->belongsTo(FreelanceService::class); }
}
