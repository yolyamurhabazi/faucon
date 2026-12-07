<?php

namespace App\Models;

use Astrotomic\Translatable\Contracts\Translatable as TranslatableContract;
use Astrotomic\Translatable\Translatable;
use Illuminate\Database\Eloquent\Model;

class SkillCategory extends Model implements TranslatableContract
{
    use Translatable;
    protected $guarded = ['id'];
    public $translatedAttributes = ['title'];

    public function skills()
    {
        return $this->hasMany(Skill::class, 'category_id');
    }
}
