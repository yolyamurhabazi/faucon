<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Model;

class ProfessionalVideoView extends Model
{
    protected $guarded = ['id'];
    protected $casts = ['milestones' => 'array'];
    public function post() { return $this->belongsTo(ProfessionalPost::class, 'post_id'); }
    public function media() { return $this->belongsTo(ProfessionalPostMedia::class, 'media_id'); }
}
