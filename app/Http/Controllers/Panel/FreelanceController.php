<?php

namespace App\Http\Controllers\Panel;

use App\Http\Controllers\Controller;
use App\Models\FreelanceContract;
use App\Models\FreelanceMission;
use App\Models\FreelanceMilestone;
use App\Models\FreelanceProposal;
use App\Models\FreelanceService;
use App\Models\FreelanceServicePackage;
use App\Services\Professional\MarketplaceContractService;
use App\Services\Professional\MoneyService;
use App\Services\Professional\ProfessionalAuditService;
use App\Services\Professional\FreelanceWorkspaceService;
use App\Support\ReactModules;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Str;
use Inertia\Inertia;

class FreelanceController extends Controller
{
    public function index(Request $request, FreelanceWorkspaceService $workspace)
    {
        abort_if(empty(getFeaturesSettings('freelance_marketplace')), 404);
        $this->authorize('panel_freelance');
        if (ReactModules::enabled('react_freelance_panel') && $request->query('react') !== '0') {
            return Inertia::render('FreelanceWorkspace', $workspace->data($request->user(), (int) $request->query('page', 1)) + [
                'permissions' => [
                    'missions' => $request->user()->can('panel_freelance_missions'),
                    'services' => $request->user()->can('panel_freelance_services'),
                    'proposals' => $request->user()->can('panel_freelance_proposals'),
                    'contracts' => $request->user()->can('panel_freelance_contracts'),
                ],
                'labels' => $this->labels(),
            ]);
        }
        return view('design_1.panel.professional.freelance', [
            'pageTitle' => trans('professional.freelance_marketplace'),
            'missions' => FreelanceMission::query()->where('status', 'published')->with(['client', 'skills.translations'])->latest()->paginate(12),
            'myMissions' => auth()->user()->freelanceMissions()->latest()->get(),
            'myServices' => auth()->user()->freelanceServices()->with('packages')->latest()->get(),
            'contracts' => FreelanceContract::query()->where(fn ($q) => $q->where('client_id', auth()->id())->orWhere('freelancer_id', auth()->id()))->with(['client', 'freelancer', 'milestones'])->latest()->get(),
        ]);
    }

    public function storeMission(Request $request, MoneyService $money)
    {
        $this->enabled();
        $this->authorize('panel_freelance_missions');
        $data = $request->validate([
            'title' => 'required|string|max:160', 'description' => 'required|string|max:20000', 'budget_min' => 'nullable|numeric|min:0',
            'budget_max' => 'nullable|numeric|gte:budget_min', 'currency' => 'required|string|size:3', 'budget_type' => 'required|in:fixed,hourly,negotiable',
            'deadline' => 'nullable|date|after:today', 'visibility' => 'required|in:public,connections,invited',
        ]);
        FreelanceMission::query()->create([
            'client_id' => auth()->id(), 'slug' => Str::slug($data['title']) . '-' . Str::lower(Str::random(5)), 'title' => $data['title'],
            'description' => $data['description'], 'budget_min_minor' => isset($data['budget_min']) ? $money->toMinor($data['budget_min'], $data['currency']) : null,
            'budget_max_minor' => isset($data['budget_max']) ? $money->toMinor($data['budget_max'], $data['currency']) : null,
            'currency' => strtoupper($data['currency']), 'budget_type' => $data['budget_type'], 'deadline' => $data['deadline'] ?? null,
            'visibility' => $data['visibility'], 'status' => 'published',
        ]);
        return back();
    }

    public function storeService(Request $request, MoneyService $money)
    {
        $this->enabled();
        $this->authorize('panel_freelance_services');
        $data = $request->validate([
            'title' => 'required|string|max:160', 'description' => 'required|string|max:20000', 'tier' => 'required|in:basic,standard,premium',
            'package_title' => 'required|string|max:120', 'price' => 'required|numeric|min:0', 'currency' => 'required|string|size:3',
            'delivery_days' => 'required|integer|min:1|max:365', 'revisions' => 'required|integer|min:0|max:99',
        ]);
        DB::transaction(function () use ($data, $money) {
            $service = FreelanceService::query()->create(['freelancer_id' => auth()->id(), 'slug' => Str::slug($data['title']) . '-' . Str::lower(Str::random(5)), 'title' => $data['title'], 'description' => $data['description'], 'status' => 'published']);
            FreelanceServicePackage::query()->create(['service_id' => $service->id, 'tier' => $data['tier'], 'title' => $data['package_title'], 'price_minor' => $money->toMinor($data['price'], $data['currency']), 'currency' => strtoupper($data['currency']), 'delivery_days' => $data['delivery_days'], 'revisions' => $data['revisions']]);
        });
        return back();
    }

    public function propose(Request $request, string $publicId, MoneyService $money)
    {
        $this->enabled();
        $this->authorize('panel_freelance_proposals');
        $mission = FreelanceMission::query()->where('public_id', $publicId)->where('status', 'published')->firstOrFail();
        abort_if($mission->client_id === auth()->id(), 422);
        $data = $request->validate(['amount' => 'required|numeric|min:0', 'delivery_days' => 'required|integer|min:1|max:365', 'cover_letter' => 'required|string|max:10000']);
        FreelanceProposal::query()->updateOrCreate(['mission_id' => $mission->id, 'freelancer_id' => auth()->id()], ['amount_minor' => $money->toMinor($data['amount'], $mission->currency), 'currency' => $mission->currency, 'delivery_days' => $data['delivery_days'], 'cover_letter' => $data['cover_letter'], 'status' => 'submitted']);
        return back();
    }

    public function acceptProposal(string $publicId, MarketplaceContractService $contracts)
    {
        $this->enabled();
        $this->authorize('panel_freelance_contracts');
        $proposal = FreelanceProposal::query()->where('public_id', $publicId)->firstOrFail();
        $contracts->acceptProposal($proposal, auth()->id());
        return back();
    }

    public function acceptContract(string $publicId, MarketplaceContractService $contracts)
    {
        $this->enabled();
        $this->authorize('panel_freelance_contracts');
        $contract = FreelanceContract::query()->where('public_id', $publicId)->firstOrFail();
        $contracts->acceptContract($contract, auth()->id());
        return back();
    }

    public function storeMilestone(Request $request, string $publicId, MoneyService $money, ProfessionalAuditService $audit)
    {
        $this->enabled();
        $this->authorize('panel_freelance_contracts');
        $contract = FreelanceContract::query()->where('public_id', $publicId)
            ->where(fn ($query) => $query->where('client_id', auth()->id())->orWhere('freelancer_id', auth()->id()))
            ->whereIn('status', ['pending_acceptance', 'active'])->firstOrFail();
        $data = $request->validate(['title' => 'required|string|max:160', 'description' => 'nullable|string|max:5000', 'amount' => 'required|numeric|min:0.01', 'due_date' => 'nullable|date']);
        $milestone = DB::transaction(function () use ($contract, $data, $money) {
            $locked = FreelanceContract::query()->lockForUpdate()->findOrFail($contract->id);
            $amount = $money->toMinor($data['amount'], $locked->currency);
            $allocated = (int) $locked->milestones()->sum('amount_minor');
            abort_if($allocated + $amount > $locked->total_minor, 422, 'Milestone total exceeds the contract amount.');
            return $locked->milestones()->create([
                'title' => $data['title'], 'description' => $data['description'] ?? null, 'amount_minor' => $amount,
                'due_date' => $data['due_date'] ?? null, 'status' => 'pending',
            ]);
        });
        $audit->record('freelance.milestone.created', $milestone);
        return back();
    }

    public function submitMilestone(Request $request, string $publicId, string $milestoneId, ProfessionalAuditService $audit)
    {
        $this->enabled();
        $contract = FreelanceContract::query()->where('public_id', $publicId)->where('freelancer_id', auth()->id())->where('status', 'active')->firstOrFail();
        $milestone = $this->milestone($contract, $milestoneId)->whereIn('status', ['funded', 'revision_requested'])->firstOrFail();
        $data = $request->validate(['delivery_note' => 'required|string|max:10000', 'delivery_url' => 'nullable|url|max:1000']);
        $milestone->update(['status' => 'submitted', 'submitted_at' => now()]);
        $audit->record('freelance.milestone.submitted', $milestone, [], $data);
        return back();
    }

    public function reviewMilestone(Request $request, string $publicId, string $milestoneId, ProfessionalAuditService $audit)
    {
        $this->enabled();
        $contract = FreelanceContract::query()->where('public_id', $publicId)->where('client_id', auth()->id())->where('status', 'active')->firstOrFail();
        $milestone = $this->milestone($contract, $milestoneId)->where('status', 'submitted')->firstOrFail();
        $data = $request->validate(['action' => 'required|in:approve,request_revision', 'note' => 'nullable|string|max:5000']);
        $status = $data['action'] === 'approve' ? 'approved' : 'revision_requested';
        $milestone->update(['status' => $status, 'approved_at' => $status === 'approved' ? now() : null]);
        $audit->record("freelance.milestone.{$status}", $milestone, [], ['note' => $data['note'] ?? null]);
        return back();
    }

    private function enabled(): void
    {
        abort_if(empty(getFeaturesSettings('freelance_marketplace')), 404);
    }

    private function milestone(FreelanceContract $contract, string $identifier)
    {
        return $contract->milestones()->where(function ($query) use ($identifier) {
            $query->where('public_id', $identifier);
            if (ctype_digit($identifier)) $query->orWhere('id', (int) $identifier);
        });
    }

    private function labels(): array
    {
        return [
            'title' => trans('professional.freelance_marketplace'), 'missions' => trans('professional.missions'),
            'myMissions' => trans('react.my_missions'), 'services' => trans('professional.services'), 'proposals' => trans('react.proposals'),
            'contracts' => trans('professional.contracts'), 'createMission' => trans('professional.create_mission'),
            'createService' => trans('professional.create_service'), 'publish' => trans('public.publish'),
            'sendProposal' => trans('ui.send_proposal'), 'accept' => trans('public.accept'), 'submit' => trans('public.send'),
            'approve' => trans('react.approve'), 'requestRevision' => trans('react.request_revision'), 'milestone' => trans('react.milestone'),
            'noResults' => trans('panel.no_result'), 'amount' => trans('react.amount'), 'days' => trans('react.days'), 'currency' => trans('react.currency'),
            'missionTitle' => trans('react.mission_title'), 'scopeDeliverables' => trans('react.scope_deliverables'),
            'minimum' => trans('react.minimum'), 'maximum' => trans('react.maximum'), 'fixed' => trans('react.fixed'),
            'hourly' => trans('react.hourly'), 'negotiable' => trans('react.negotiable'), 'public' => trans('social.public'),
            'connections' => trans('social.connections'), 'invited' => trans('react.invited'), 'serviceTitle' => trans('react.service_title'),
            'description' => trans('react.description'), 'packageTitle' => trans('react.package_title'), 'basic' => trans('react.basic'),
            'standard' => trans('react.standard'), 'premium' => trans('react.premium'), 'price' => trans('react.price'),
            'revisions' => trans('react.revisions'), 'deliveryNote' => trans('react.delivery_note'), 'coverLetter' => trans('react.cover_letter'),
            'fieldTitle' => trans('react.title'),
        ];
    }
}
