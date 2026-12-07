<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\SoftDeletes;
use Illuminate\Support\Str;

class ProfessionalConversation extends Model
{
    use SoftDeletes;
    protected $guarded = ['id'];
    protected static function booted(): void { static::creating(fn (self $conversation) => $conversation->public_id ??= (string) Str::uuid()); }
    public function context() { return $this->morphTo(); }
    public function participants() { return $this->belongsToMany(User::class, 'professional_conversation_participants', 'conversation_id', 'user_id')->withPivot(['role', 'last_read_at', 'muted_until', 'archived_at', 'joined_at']); }
    public function messages() { return $this->hasMany(ProfessionalMessage::class, 'conversation_id'); }
    public function latestMessage() { return $this->hasOne(ProfessionalMessage::class, 'conversation_id')->latestOfMany(); }
}
