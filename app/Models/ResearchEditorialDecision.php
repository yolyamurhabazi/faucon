<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Str;

class ResearchEditorialDecision extends Model
{
    public $timestamps = false;
    protected $guarded = ['id'];
    protected $casts = ['metadata' => 'array', 'created_at' => 'datetime'];
    protected static function booted(): void { static::creating(fn (self $item) => $item->public_id ??= (string) Str::uuid()); }
    public function record() { return $this->belongsTo(ResearchRecord::class, 'research_record_id'); }
    public function actor() { return $this->belongsTo(User::class, 'actor_id'); }
}
