<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;

class EmailPreference extends Model
{
    public const CATEGORIES = [
        'jobs' => 'new_jobs',
        'research' => 'new_research',
        'projects' => 'new_projects',
        'startups' => 'new_startups',
    ];

    protected $guarded = ['id'];
    protected $casts = [
        'new_jobs' => 'boolean',
        'new_research' => 'boolean',
        'new_projects' => 'boolean',
        'new_startups' => 'boolean',
    ];

    public function user()
    {
        return $this->belongsTo(User::class);
    }

    public static function allows(User $user, string $category): bool
    {
        $column = self::CATEGORIES[$category] ?? null;
        if (!$column) {
            return false;
        }

        $preference = self::query()->where('user_id', $user->id)->first();

        return !$preference || (bool) $preference->{$column};
    }
}
