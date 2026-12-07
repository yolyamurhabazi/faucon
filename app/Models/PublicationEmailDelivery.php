<?php

namespace App\Models;

use App\User;
use Illuminate\Database\Eloquent\Model;

class PublicationEmailDelivery extends Model
{
    protected $guarded = ['id'];
    protected $casts = ['sent_at' => 'datetime'];

    public function user()
    {
        return $this->belongsTo(User::class);
    }
}
