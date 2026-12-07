<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;

class ProfessionalStoryView extends Model
{
    public $timestamps = false;
    protected $guarded = ['id'];
    protected $casts = ['viewed_at' => 'datetime'];

    public function story() { return $this->belongsTo(ProfessionalStory::class, 'story_id'); }
    public function user() { return $this->belongsTo(User::class, 'user_id'); }
}
