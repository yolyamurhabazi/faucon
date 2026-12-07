<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Model;

class ProfessionalSocialHealthDaily extends Model
{
    protected $table = 'professional_social_health_daily';
    protected $guarded = ['id'];
    protected $casts = ['date' => 'date'];
}
