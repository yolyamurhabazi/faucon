<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\SoftDeletes;
use Illuminate\Support\Str;

class ProfessionalPost extends Model
{
    use SoftDeletes;
    protected $guarded = ['id'];
    protected $casts = [
        'metadata' => 'array', 'comments_enabled' => 'boolean', 'published_at' => 'datetime',
        'scheduled_at' => 'datetime', 'edited_at' => 'datetime', 'last_activity_at' => 'datetime',
    ];

    protected static function booted(): void
    {
        static::creating(fn (self $post) => $post->public_id ??= (string) Str::uuid());
    }

    public function author() { return $this->belongsTo(User::class, 'author_id'); }
    public function publisher() { return $this->morphTo(); }
    public function media() { return $this->hasMany(ProfessionalPostMedia::class, 'post_id')->orderBy('order'); }
    public function reactions() { return $this->morphMany(ProfessionalReaction::class, 'reactable'); }
    public function comments() { return $this->morphMany(ProfessionalComment::class, 'commentable'); }
    public function repostOf() { return $this->belongsTo(self::class, 'repost_of_id'); }
    public function hashtags() { return $this->belongsToMany(ProfessionalHashtag::class, 'professional_post_hashtags', 'post_id', 'hashtag_id'); }
    public function skills() { return $this->belongsToMany(Skill::class, 'professional_post_skills', 'post_id', 'skill_id'); }
    public function mentions() { return $this->belongsToMany(User::class, 'professional_post_mentions', 'post_id', 'user_id')->withTimestamps(); }
    public function pollOptions() { return $this->hasMany(ProfessionalPollOption::class, 'post_id')->orderBy('position'); }
    public function shares() { return $this->hasMany(ProfessionalPostShare::class, 'post_id'); }
    public function impressions() { return $this->hasMany(ProfessionalPostImpression::class, 'post_id'); }
    public function videoViews() { return $this->hasMany(ProfessionalVideoView::class, 'post_id'); }
}
