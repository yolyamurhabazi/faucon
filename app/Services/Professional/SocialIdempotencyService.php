<?php

namespace App\Services\Professional;

use App\User;
use Illuminate\Support\Facades\DB;

class SocialIdempotencyService
{
    public function run(User $user, ?string $key, string $action, callable $callback): array
    {
        if (!$key) return DB::transaction(fn () => $callback());

        return DB::transaction(function () use ($user, $key, $action, $callback) {
            $identity = ['user_id' => $user->id, 'key' => mb_substr($key, 0, 100), 'action' => mb_substr($action, 0, 120)];
            $inserted = DB::table('professional_idempotency_keys')->insertOrIgnore($identity + [
                'status_code' => 102,
                'response' => null,
                'created_at' => now(),
                'updated_at' => now(),
            ]);
            $existing = DB::table('professional_idempotency_keys')->where($identity)->lockForUpdate()->first();
            if (!$inserted && $existing && $existing->response !== null) {
                return (array) json_decode($existing->response, true);
            }

            $response = $callback();
            DB::table('professional_idempotency_keys')->where($identity)->update([
                'status_code' => 200,
                'response' => json_encode($response),
                'updated_at' => now(),
            ]);
            return $response;
        });
    }
}
