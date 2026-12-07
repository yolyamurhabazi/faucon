<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;

class JobAlert extends Model
{
    protected $guarded = ['id'];
    protected $casts = ['filters' => 'array', 'active' => 'boolean'];

    public function user()
    {
        return $this->belongsTo(User::class);
    }
}
