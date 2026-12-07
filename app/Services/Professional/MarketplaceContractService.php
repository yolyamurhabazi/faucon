<?php

namespace App\Services\Professional;

use App\Models\FreelanceContract;
use App\Models\FreelanceMission;
use App\Models\FreelanceProposal;
use App\Models\ProfessionalConversation;
use App\Models\ProfessionalMessage;
use Illuminate\Support\Facades\DB;
use RuntimeException;

class MarketplaceContractService
{
    public function __construct(private ProfessionalAuditService $audit, private ProfessionalSettingsService $settings)
    {
    }

    public function acceptProposal(FreelanceProposal $proposal, int $clientId): FreelanceContract
    {
        return DB::transaction(function () use ($proposal, $clientId) {
            $mission = FreelanceMission::query()->lockForUpdate()->findOrFail($proposal->mission_id);
            if ($mission->client_id !== $clientId || $mission->status !== 'published' || $proposal->status !== 'submitted') {
                throw new RuntimeException('This proposal can no longer be accepted.');
            }

            $contract = FreelanceContract::query()->create([
                'client_id' => $clientId,
                'freelancer_id' => $proposal->freelancer_id,
                'mission_id' => $mission->id,
                'version' => 1,
                'terms' => $mission->description,
                'total_minor' => $proposal->amount_minor,
                'commission_minor' => (int) round($proposal->amount_minor * ((float) $this->settings->get('marketplace_commission_percent', 10) / 100)),
                'currency' => $proposal->currency,
                'status' => 'pending_acceptance',
                'client_accepted_at' => now(),
            ]);

            $proposal->update(['status' => 'accepted']);
            FreelanceProposal::query()->where('mission_id', $mission->id)->whereKeyNot($proposal->id)->where('status', 'submitted')->update(['status' => 'rejected']);
            $mission->update(['status' => 'awarded']);

            $conversation = ProfessionalConversation::query()->create(['type' => 'context', 'context_type' => $contract->getMorphClass(), 'context_id' => $contract->id, 'title' => $mission->title, 'created_by' => $clientId]);
            $conversation->participants()->attach([$clientId => ['role' => 'owner'], $proposal->freelancer_id => ['role' => 'member']]);
            ProfessionalMessage::query()->create(['conversation_id' => $conversation->id, 'sender_id' => null, 'type' => 'system', 'body' => 'Contract created. Both parties must accept before work begins.']);

            $this->audit->record('freelance.contract.created', $contract, [], ['proposal_id' => $proposal->id], $clientId);

            return $contract;
        });
    }

    public function acceptContract(FreelanceContract $contract, int $userId): FreelanceContract
    {
        return DB::transaction(function () use ($contract, $userId) {
            $contract = FreelanceContract::query()->lockForUpdate()->findOrFail($contract->id);
            if (!in_array($userId, [$contract->client_id, $contract->freelancer_id], true)) {
                throw new RuntimeException('Forbidden.');
            }
            $field = $userId === $contract->client_id ? 'client_accepted_at' : 'freelancer_accepted_at';
            $contract->update([$field => now()]);
            $contract->refresh();
            if ($contract->client_accepted_at && $contract->freelancer_accepted_at) {
                $contract->update(['status' => 'active']);
            }
            $this->audit->record('freelance.contract.accepted', $contract, [], ['party_id' => $userId], $userId);
            return $contract->refresh();
        });
    }
}
