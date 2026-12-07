<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Str;

class ResearchContributor extends Model
{
    protected $guarded = ['id'];
    protected $casts = ['orcid_verified' => 'boolean', 'is_corresponding' => 'boolean'];
    protected static function booted(): void { static::creating(fn (self $item) => $item->public_id ??= (string) Str::uuid()); }
    public function record() { return $this->belongsTo(ResearchRecord::class, 'research_record_id'); }
    public function user() { return $this->belongsTo(User::class); }
    public function affiliations() { return $this->hasMany(ResearchAffiliation::class); }
}
