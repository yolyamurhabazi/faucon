<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Str;

class MarketplacePaymentLedger extends Model
{
    protected $table = 'marketplace_payment_ledger';
    protected $guarded = ['id'];
    protected $casts = ['metadata' => 'array'];
    protected static function booted(): void { static::creating(fn (self $entry) => $entry->public_id ??= (string) Str::uuid()); }
    public function contract() { return $this->belongsTo(FreelanceContract::class); }
    public function milestone() { return $this->belongsTo(FreelanceMilestone::class); }
}
