<?php

namespace App\Models;

use Astrotomic\Translatable\Contracts\Translatable as TranslatableContract;
use Astrotomic\Translatable\Translatable;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Str;

class ResearchSubject extends Model implements TranslatableContract
{
    use Translatable;

    protected $guarded = ['id'];
    protected $casts = ['synonyms' => 'array', 'active' => 'boolean'];
    public $translatedAttributes = ['title', 'description'];

    protected static function booted(): void
    {
        static::creating(fn (self $subject) => $subject->public_id ??= (string) Str::uuid());
    }

    public function parent() { return $this->belongsTo(self::class, 'parent_id'); }
    public function children() { return $this->hasMany(self::class, 'parent_id'); }
    public function records() { return $this->belongsToMany(ResearchRecord::class, 'research_record_subjects')->withPivot('is_primary'); }
}
