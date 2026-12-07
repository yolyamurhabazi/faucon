<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Str;

class ResearchMetricEvent extends Model
{
    public $timestamps = false;
    protected $guarded = ['id'];
    protected $casts = ['metadata' => 'array', 'occurred_at' => 'datetime'];
    protected static function booted(): void { static::creating(fn (self $item) => $item->event_id ??= (string) Str::uuid()); }
    public function record() { return $this->belongsTo(ResearchRecord::class, 'research_record_id'); }
    public function file() { return $this->belongsTo(ResearchFile::class, 'research_file_id'); }
    public function user() { return $this->belongsTo(User::class); }
}
