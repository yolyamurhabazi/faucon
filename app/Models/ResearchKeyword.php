<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Model;

class ResearchKeyword extends Model
{
    public $timestamps = false;
    protected $guarded = ['id'];
    public function record() { return $this->belongsTo(ResearchRecord::class, 'research_record_id'); }
}
