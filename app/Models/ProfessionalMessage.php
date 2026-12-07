<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\SoftDeletes;
use Illuminate\Support\Str;

class ProfessionalMessage extends Model
{
    use SoftDeletes;
    protected $guarded = ['id'];
    protected $casts = ['metadata' => 'array'];
    protected static function booted(): void { static::creating(fn (self $message) => $message->public_id ??= (string) Str::uuid()); }
    public function conversation() { return $this->belongsTo(ProfessionalConversation::class); }
    public function sender() { return $this->belongsTo(User::class, 'sender_id'); }
    public function replyTo() { return $this->belongsTo(self::class, 'reply_to_id'); }
}
