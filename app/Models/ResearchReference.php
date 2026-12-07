<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Model;

class ResearchReference extends Model
{
    protected $guarded = ['id'];
    protected $casts = ['authors' => 'array'];
    public function record() { return $this->belongsTo(ResearchRecord::class, 'research_record_id'); }
    public function citedRecord() { return $this->belongsTo(ResearchRecord::class, 'cited_record_id'); }
}
