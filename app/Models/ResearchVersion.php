<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Str;

class ResearchVersion extends Model
{
    protected $guarded = ['id'];
    protected $casts = ['metadata_snapshot' => 'array', 'published_at' => 'datetime'];
    protected static function booted(): void { static::creating(fn (self $item) => $item->public_id ??= (string) Str::uuid()); }
    public function record() { return $this->belongsTo(ResearchRecord::class, 'research_record_id'); }
    public function creator() { return $this->belongsTo(User::class, 'created_by'); }
    public function files() { return $this->hasMany(ResearchFile::class); }
}
