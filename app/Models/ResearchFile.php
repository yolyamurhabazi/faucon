<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\SoftDeletes;
use Illuminate\Support\Str;

class ResearchFile extends Model
{
    use SoftDeletes;
    protected $guarded = ['id'];
    protected $casts = ['embargo_until' => 'datetime'];
    protected static function booted(): void { static::creating(fn (self $item) => $item->public_id ??= (string) Str::uuid()); }
    public function version() { return $this->belongsTo(ResearchVersion::class, 'research_version_id'); }
    public function record() { return $this->hasOneThrough(ResearchRecord::class, ResearchVersion::class, 'id', 'id', 'research_version_id', 'research_record_id'); }
}
