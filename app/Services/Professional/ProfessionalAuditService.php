<?php

namespace App\Services\Professional;

use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Facades\DB;

class ProfessionalAuditService
{
    public function record(string $action, ?Model $auditable = null, array $before = [], array $after = [], ?int $actorId = null): void
    {
        DB::table('professional_audit_logs')->insert([
            'actor_id' => $actorId ?? auth()->id(),
            'action' => $action,
            'auditable_type' => $auditable?->getMorphClass(),
            'auditable_id' => $auditable?->getKey(),
            'before' => $before ? json_encode($before) : null,
            'after' => $after ? json_encode($after) : null,
            'ip_hash' => request()->ip() ? hash_hmac('sha256', request()->ip(), config('app.key')) : null,
            'created_at' => now(),
        ]);
    }
}
