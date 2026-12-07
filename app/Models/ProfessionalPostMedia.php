<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Str;

class ProfessionalPostMedia extends Model
{
    protected $table = 'professional_post_media';
    protected $guarded = ['id'];
    protected $casts = ['variants' => 'array'];

    protected static function booted(): void
    {
        static::creating(fn (self $media) => $media->public_id ??= (string) Str::uuid());
    }

    public function post() { return $this->belongsTo(ProfessionalPost::class, 'post_id'); }
    public function videoViews() { return $this->hasMany(ProfessionalVideoView::class, 'media_id'); }
}
