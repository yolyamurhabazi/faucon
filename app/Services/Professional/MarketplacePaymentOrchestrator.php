<?php

namespace App\Services\Professional;

use App\Models\FreelanceContract;
use App\Models\FreelanceMilestone;
use App\Models\MarketplacePaymentLedger;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Str;
use RuntimeException;

class MarketplacePaymentOrchestrator
{
    public function registerIntent(FreelanceContract $contract, FreelanceMilestone $milestone, string $method, string $country, string $idempotencyKey): MarketplacePaymentLedger
    {
        if (empty(getFeaturesSettings('freelance_payments'))) {
            throw new RuntimeException('Marketplace payments are disabled until an approved provider is configured.');
        }

        return DB::transaction(function () use ($contract, $milestone, $method, $country, $idempotencyKey) {
            $existing = MarketplacePaymentLedger::query()->where('idempotency_key', $idempotencyKey)->first();
            if ($existing) {
                return $existing;
            }

            $coverage = DB::table('payment_provider_coverages')
                ->where('active', true)->where('marketplace_capable', true)
                ->where('currency', $contract->currency)->where('method', $method)
                ->where(fn ($query) => $query->where('country', strtoupper($country))->orWhereNull('country'))
                ->orderBy('priority')->first();
            if (!$coverage) {
                throw new RuntimeException('No approved marketplace payment provider covers this country, currency and method.');
            }
            if ($milestone->contract_id !== $contract->id || $milestone->status !== 'pending') {
                throw new RuntimeException('This milestone cannot be funded.');
            }

            $entry = MarketplacePaymentLedger::query()->create([
                'contract_id' => $contract->id,
                'milestone_id' => $milestone->id,
                'provider' => $coverage->provider,
                'idempotency_key' => $idempotencyKey ?: (string) Str::uuid(),
                'operation' => 'authorize',
                'amount_minor' => $milestone->amount_minor,
                'currency' => $contract->currency,
                'status' => 'pending',
                'metadata' => ['method' => $method, 'country' => strtoupper($country)],
            ]);
            $milestone->update(['status' => 'funding_pending']);
            return $entry;
        });
    }

    public function claimWebhook(string $provider, string $eventId, string $eventType, string $rawPayload): bool
    {
        return DB::table('payment_webhook_events')->insertOrIgnore([
            'provider' => $provider,
            'event_id' => $eventId,
            'event_type' => $eventType,
            'payload_hash' => hash('sha256', $rawPayload),
            'status' => 'received',
            'received_at' => now(),
        ]) === 1;
    }
}
