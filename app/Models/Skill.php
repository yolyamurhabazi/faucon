<?php

namespace App\Models;

use App\User;
use Astrotomic\Translatable\Contracts\Translatable as TranslatableContract;
use Astrotomic\Translatable\Translatable;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Str;

class Skill extends Model implements TranslatableContract
{
    use Translatable;

    protected $guarded = ['id'];
    protected $casts = ['synonyms' => 'array', 'active' => 'boolean'];
    public $translatedAttributes = ['title', 'description'];

    protected static function booted(): void
    {
        static::creating(fn (self $skill) => $skill->public_id ??= (string) Str::uuid());
    }

    public function category()
    {
        return $this->belongsTo(SkillCategory::class, 'category_id');
    }

    public function users()
    {
        return $this->belongsToMany(User::class, 'user_skills')->withPivot(['level', 'progress', 'status', 'is_visible'])->withTimestamps();
    }

    public function evidences()
    {
        return $this->hasMany(SkillEvidence::class);
    }
}
