<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Model;

class ResearchAffiliation extends Model
{
    protected $guarded = ['id'];
    public function contributor() { return $this->belongsTo(ResearchContributor::class, 'research_contributor_id'); }
}
