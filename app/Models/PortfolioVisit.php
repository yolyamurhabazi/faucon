<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Model;

class PortfolioVisit extends Model
{
    public $timestamps = false;
    protected $guarded = ['id'];
    protected $casts = ['created_at' => 'datetime'];

    public function profile()
    {
        return $this->belongsTo(ProfessionalProfile::class, 'professional_profile_id');
    }
}
