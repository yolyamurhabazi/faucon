<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\SoftDeletes;
use Illuminate\Support\Str;

class ProfessionalStory extends Model
{
    use SoftDeletes;

    protected $guarded = ['id'];
    protected $casts = ['expires_at' => 'datetime'];

    protected static function booted(): void
    {
        static::creating(fn (self $story) => $story->public_id ??= (string) Str::uuid());
    }

    public function author() { return $this->belongsTo(User::class, 'author_id'); }
    public function views() { return $this->hasMany(ProfessionalStoryView::class, 'story_id'); }
}
