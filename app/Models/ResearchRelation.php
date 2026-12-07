<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Model;

class ResearchRelation extends Model
{
    protected $guarded = ['id'];
    public function record() { return $this->belongsTo(ResearchRecord::class, 'research_record_id'); }
    public function relatedRecord() { return $this->belongsTo(ResearchRecord::class, 'related_record_id'); }
}
