<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Model;

class ResearchIdentifier extends Model
{
    protected $guarded = ['id'];
    protected $casts = ['verified' => 'boolean'];
    public function record() { return $this->belongsTo(ResearchRecord::class, 'research_record_id'); }
}
