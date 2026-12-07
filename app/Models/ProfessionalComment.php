<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\SoftDeletes;
use Illuminate\Support\Str;

class ProfessionalComment extends Model
{
    use SoftDeletes;
    protected $guarded = ['id'];
    protected static function booted(): void { static::creating(fn (self $comment) => $comment->public_id ??= (string) Str::uuid()); }
    public function user() { return $this->belongsTo(User::class); }
    public function commentable() { return $this->morphTo(); }
    public function replies() { return $this->hasMany(self::class, 'parent_id'); }
    public function parent() { return $this->belongsTo(self::class, 'parent_id'); }
    public function reactions() { return $this->morphMany(ProfessionalReaction::class, 'reactable'); }
}
