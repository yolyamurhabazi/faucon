<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Model;

class ResearchMetricAggregate extends Model
{
    protected $guarded = ['id'];
    protected $casts = ['metric_date' => 'date'];

    public function record()
    {
        return $this->belongsTo(ResearchRecord::class, 'research_record_id');
    }
}
