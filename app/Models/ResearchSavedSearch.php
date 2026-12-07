<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Str;

class ResearchSavedSearch extends Model
{
    protected $guarded = ['id'];
    protected $casts = ['filters' => 'array', 'alerts_enabled' => 'boolean', 'last_notified_at' => 'datetime'];
    protected static function booted(): void { static::creating(fn (self $item) => $item->public_id ??= (string) Str::uuid()); }
    public function user() { return $this->belongsTo(User::class); }
}
