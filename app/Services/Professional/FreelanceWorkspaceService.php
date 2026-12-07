<?php

namespace App\Services\Professional;

use App\Models\FreelanceContract;
use App\Models\FreelanceMilestone;
use App\Models\FreelanceMission;
use App\Models\FreelanceProposal;
use App\Models\FreelanceService;
use App\User;

class FreelanceWorkspaceService
{
    public function __construct(private MoneyService $money) {}

    public function data(User $user, int $page = 1): array
    {
        $missions = FreelanceMission::query()->where('status', 'published')->with(['client', 'skills.translations'])
            ->withCount('proposals')->latest()->paginate(12, ['*'], 'page', $page);
        return [
            'missions' => [
                'data' => $missions->getCollection()->map(fn (FreelanceMission $mission) => $this->mission($mission, $user))->values()->all(),
                'currentPage' => $missions->currentPage(), 'lastPage' => $missions->lastPage(), 'total' => $missions->total(),
                'previousUrl' => $missions->previousPageUrl(), 'nextUrl' => $missions->nextPageUrl(),
            ],
            'myMissions' => $user->freelanceMissions()->latest()->get()->map(fn ($mission) => $this->mission($mission, $user))->values()->all(),
            'myServices' => $user->freelanceServices()->with('packages')->latest()->get()->map(fn ($service) => $this->service($service))->values()->all(),
            'myProposals' => FreelanceProposal::query()->where('freelancer_id', $user->id)->with('mission')->latest()->get()->map(fn ($proposal) => [
                'publicId' => $proposal->public_id, 'status' => $proposal->status, 'amountMinor' => (int) $proposal->amount_minor,
                'amount' => $this->format((int) $proposal->amount_minor, $proposal->currency), 'currency' => $proposal->currency,
                'deliveryDays' => (int) $proposal->delivery_days, 'coverLetter' => $proposal->cover_letter,
                'mission' => $proposal->mission ? ['publicId' => $proposal->mission->public_id, 'title' => $proposal->mission->title] : null,
            ])->values()->all(),
            'contracts' => FreelanceContract::query()->where(fn ($query) => $query->where('client_id', $user->id)->orWhere('freelancer_id', $user->id))
                ->with(['client', 'freelancer', 'mission', 'service', 'milestones'])->latest()->get()
                ->map(fn ($contract) => $this->contract($contract, $user))->values()->all(),
        ];
    }

    private function mission(FreelanceMission $mission, User $viewer): array
    {
        return [
            'publicId' => $mission->public_id, 'title' => $mission->title, 'description' => $mission->description,
            'client' => ['name' => $mission->client?->full_name], 'mine' => (int) $mission->client_id === (int) $viewer->id,
            'budgetMinMinor' => $mission->budget_min_minor, 'budgetMaxMinor' => $mission->budget_max_minor,
            'budgetMin' => $mission->budget_min_minor === null ? null : $this->format((int) $mission->budget_min_minor, $mission->currency),
            'budgetMax' => $mission->budget_max_minor === null ? null : $this->format((int) $mission->budget_max_minor, $mission->currency),
            'currency' => $mission->currency, 'budgetType' => $mission->budget_type, 'visibility' => $mission->visibility,
            'status' => $mission->status, 'deadline' => $mission->deadline?->toDateString(), 'proposalsCount' => (int) ($mission->proposals_count ?? 0),
        ];
    }

    private function service(FreelanceService $service): array
    {
        return [
            'publicId' => $service->public_id, 'title' => $service->title, 'description' => $service->description, 'status' => $service->status,
            'packages' => $service->packages->map(fn ($package) => [
                'tier' => $package->tier, 'title' => $package->title, 'priceMinor' => (int) $package->price_minor,
                'price' => $this->format((int) $package->price_minor, $package->currency), 'currency' => $package->currency,
                'deliveryDays' => (int) $package->delivery_days, 'revisions' => (int) $package->revisions,
            ])->values()->all(),
        ];
    }

    private function contract(FreelanceContract $contract, User $viewer): array
    {
        return [
            'publicId' => $contract->public_id, 'status' => $contract->status, 'currency' => $contract->currency,
            'totalMinor' => (int) $contract->total_minor, 'total' => $this->format((int) $contract->total_minor, $contract->currency),
            'client' => ['name' => $contract->client?->full_name], 'freelancer' => ['name' => $contract->freelancer?->full_name],
            'viewerRole' => (int) $contract->client_id === (int) $viewer->id ? 'client' : 'freelancer',
            'subject' => $contract->mission?->title ?? $contract->service?->title,
            'milestones' => $contract->milestones->map(fn (FreelanceMilestone $milestone) => [
                'publicId' => $milestone->public_id, 'title' => $milestone->title, 'description' => $milestone->description,
                'amountMinor' => (int) $milestone->amount_minor, 'amount' => $this->format((int) $milestone->amount_minor, $contract->currency),
                'status' => $milestone->status, 'dueDate' => $milestone->due_date?->toDateString(),
                'submittedAt' => $milestone->submitted_at?->toIso8601String(), 'approvedAt' => $milestone->approved_at?->toIso8601String(),
            ])->values()->all(),
        ];
    }

    private function format(int $minor, string $currency): string
    {
        return number_format($this->money->fromMinor($minor, $currency), $this->money->decimals($currency), '.', ' ');
    }
}
