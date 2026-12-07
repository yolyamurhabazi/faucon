<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Model;

class ProfessionalHashtag extends Model
{
    protected $guarded = ['id'];
    public function posts() { return $this->belongsToMany(ProfessionalPost::class, 'professional_post_hashtags', 'hashtag_id', 'post_id'); }
}
