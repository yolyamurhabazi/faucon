<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Str;

class ProfessionalProfile extends Model
{
    protected $guarded = ['id'];
    protected $casts = [
        'section_order' => 'array',
        'privacy' => 'array',
        'is_public' => 'boolean',
        'analytics_consent' => 'boolean',
    ];

    protected static function booted(): void
    {
        static::creating(function (self $profile) {
            $profile->public_id ??= (string) Str::uuid();
        });
    }

    public function user()
    {
        return $this->belongsTo(User::class);
    }

    public function visits()
    {
        return $this->hasMany(PortfolioVisit::class);
    }

    public function userProfessionalProjects()
    {
        return $this->hasMany(ProfessionalProject::class, 'owner_id', 'user_id')
            ->where('status', 'published')->where('visibility', 'public');
    }

    public function userCertificates()
    {
        return $this->hasMany(Certificate::class, 'student_id', 'user_id');
    }

    public function userPublishedServices()
    {
        return $this->hasMany(FreelanceService::class, 'freelancer_id', 'user_id')->where('status', 'published');
    }

    public function getPublicUrlAttribute(): string
    {
        return url("/portfolio/{$this->slug}");
    }
}
