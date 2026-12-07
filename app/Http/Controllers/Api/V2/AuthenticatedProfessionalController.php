<?php

namespace App\Http\Controllers\Api\V2;

use App\Http\Controllers\Controller;
use App\Http\Requests\Api\V2\StoreProfessionalPostRequest;
use App\Http\Requests\Api\V2\StoreProfessionalProjectRequest;
use App\Http\Requests\Api\V2\UpdateProfessionalProfileRequest;
use App\Models\FreelanceContract;
use App\Models\FreelanceDispute;
use App\Models\FreelanceMission;
use App\Models\FreelanceProposal;
use App\Models\Job;
use App\Models\JobRequest;
use App\Models\MarketplacePaymentLedger;
use App\Models\ProfessionalConversation;
use App\Models\ProfessionalMessage;
use App\Models\ProfessionalPost;
use App\Models\ProfessionalProfile;
use App\Models\ProfessionalProject;
use App\Services\Professional\MarketplacePaymentOrchestrator;
use App\Services\Professional\MoneyService;
use App\Services\Professional\ProfessionalAccessService;
use App\Services\Professional\ProfessionalAuditService;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Str;

class AuthenticatedProfessionalController extends Controller
{
    public function meSkills()
    {
        $items = $this->user()->professionalSkills()->with('translations')->get()->map(fn ($skill) => [
            'public_id' => $skill->public_id, 'slug' => $skill->slug, 'title' => $skill->title,
            'level' => (int) $skill->pivot->level, 'progress' => (int) $skill->pivot->progress,
            'status' => $skill->pivot->status, 'visible' => (bool) $skill->pivot->is_visible,
            'evidences' => $this->user()->skillEvidences()->where('skill_id', $skill->id)->count(),
        ]);
        return $this->success($items);
    }

    public function updateProfile(UpdateProfessionalProfileRequest $request, ProfessionalAuditService $audit)
    {
        abort_if(empty(getFeaturesSettings('professional_portfolio')), 404);
        $profile = ProfessionalProfile::query()->firstOrCreate(['user_id' => $this->user()->id], [
            'slug' => $this->user()->username . '-' . Str::lower(Str::random(5)),
        ]);
        $this->authorize('update', $profile);
        $before = $profile->only(array_keys($request->validated()));
        $profile->update($request->validated());
        $audit->record('professional.profile.updated', $profile, $before, $profile->only(array_keys($request->validated())), $this->user()->id);
        return $this->success(['public_id' => $profile->public_id, 'slug' => $profile->slug]);
    }

    public function storeProject(StoreProfessionalProjectRequest $request, ProfessionalAuditService $audit)
    {
        abort_if(empty(getFeaturesSettings('professional_projects')), 404);
        $data = $request->safe()->except('skill_ids');
        $project = ProfessionalProject::query()->create($data + [
            'owner_id' => $this->user()->id, 'slug' => Str::slug($data['title']) . '-' . Str::lower(Str::random(5)), 'status' => 'published',
        ]);
        if ($request->filled('skill_ids')) {
            $project->skills()->sync(collect($request->input('skill_ids'))->mapWithKeys(fn ($id) => [$id => ['importance' => 'related', 'target_level' => 1, 'weight' => 1]])->all());
        }
        $audit->record('professional.project.created', $project, [], [], $this->user()->id);
        return $this->success(['public_id' => $project->public_id, 'slug' => $project->slug], 201);
    }

    public function storePost(StoreProfessionalPostRequest $request, ProfessionalAuditService $audit)
    {
        abort_if(empty(getFeaturesSettings('professional_network')), 404);
        $post = ProfessionalPost::query()->create($request->validated() + ['author_id' => $this->user()->id, 'status' => 'published']);
        $audit->record('professional.post.created', $post, [], [], $this->user()->id);
        return $this->success(['public_id' => $post->public_id], 201);
    }

    public function applyToJob(Request $request, string $slug, ProfessionalAuditService $audit)
    {
        $job = Job::query()->where('slug', $slug)->where('status', 'publish')->firstOrFail();
        abort_if($job->creator_id === $this->user()->id, 422);
        $data = $request->validate(['description' => 'nullable|string|max:10000', 'resume_id' => 'nullable|exists:user_resumes,id']);
        if (!empty($data['resume_id'])) {
            abort_unless($this->user()->resumes()->where('id', $data['resume_id'])->exists(), 403);
        }
        abort_if(JobRequest::query()->where('job_id', $job->id)->where('user_id', $this->user()->id)->whereIn('pipeline_status', ['received', 'shortlisted', 'interview', 'offer', 'accepted'])->exists(), 422);
        $application = JobRequest::query()->create([
            'user_id' => $this->user()->id, 'job_id' => $job->id, 'user_resume_id' => $data['resume_id'] ?? null,
            'description' => $data['description'] ?? null, 'status' => 'pending', 'pipeline_status' => 'received', 'created_at' => time(), 'updated_at' => now(),
        ]);
        $audit->record('job.application.created', $application, [], [], $this->user()->id);
        return $this->success(['application_id' => $application->id, 'pipeline_status' => $application->pipeline_status], 201);
    }

    public function propose(Request $request, string $publicId, MoneyService $money, ProfessionalAuditService $audit)
    {
        abort_if(empty(getFeaturesSettings('freelance_marketplace')), 404);
        $mission = FreelanceMission::query()->where('public_id', $publicId)->firstOrFail();
        $this->authorize('propose', $mission);
        $data = $request->validate(['amount' => 'required|numeric|min:0.01', 'delivery_days' => 'required|integer|min:1|max:365', 'cover_letter' => 'required|string|max:10000']);
        $proposal = FreelanceProposal::query()->updateOrCreate(['mission_id' => $mission->id, 'freelancer_id' => $this->user()->id], [
            'amount_minor' => $money->toMinor($data['amount'], $mission->currency), 'currency' => $mission->currency,
            'delivery_days' => $data['delivery_days'], 'cover_letter' => $data['cover_letter'], 'status' => 'submitted',
        ]);
        $audit->record('freelance.proposal.submitted', $proposal, [], [], $this->user()->id);
        return $this->success(['public_id' => $proposal->public_id, 'status' => $proposal->status], 201);
    }

    public function conversations()
    {
        $items = $this->user()->professionalConversations()->with(['participants.professionalProfile', 'messages' => fn ($query) => $query->latest()->limit(1)])->latest('professional_conversations.updated_at')->get()->map(fn ($conversation) => [
            'public_id' => $conversation->public_id, 'type' => $conversation->type, 'title' => $conversation->title,
            'participants' => $conversation->participants->map(fn ($participant) => ['name' => $participant->full_name, 'avatar' => url($participant->getAvatar()), 'portfolio_slug' => $participant->professionalProfile?->slug]),
            'last_message' => optional($conversation->messages->first())->body,
        ]);
        return $this->success($items);
    }

    public function messages(string $publicId)
    {
        $conversation = ProfessionalConversation::query()->where('public_id', $publicId)->firstOrFail();
        $this->authorize('view', $conversation);
        $messages = $conversation->messages()->with('sender.professionalProfile')->latest()->cursorPaginate(50);
        $messages->setCollection($messages->getCollection()->map(fn ($message) => [
            'public_id' => $message->public_id, 'type' => $message->type, 'body' => $message->body,
            'sender' => $message->sender ? ['name' => $message->sender->full_name, 'portfolio_slug' => $message->sender->professionalProfile?->slug] : null,
            'sent_at' => $message->created_at?->toIso8601String(),
        ]));
        return $this->success($messages);
    }

    public function sendMessage(Request $request, string $publicId, ProfessionalAccessService $access, ProfessionalAuditService $audit)
    {
        $conversation = ProfessionalConversation::query()->where('public_id', $publicId)->firstOrFail();
        $this->authorize('send', $conversation);
        foreach ($conversation->participants()->where('users.id', '!=', $this->user()->id)->pluck('users.id') as $participantId) {
            abort_if($access->usersAreBlocked($this->user()->id, (int) $participantId), 403);
        }
        $data = $request->validate(['body' => 'required|string|max:10000', 'reply_to_id' => 'nullable|exists:professional_messages,id']);
        $message = $conversation->messages()->create($data + ['sender_id' => $this->user()->id, 'type' => 'text']);
        $conversation->touch();
        $audit->record('professional.message.sent', $message, [], [], $this->user()->id);
        return $this->success(['public_id' => $message->public_id], 201);
    }

    public function payments()
    {
        $items = MarketplacePaymentLedger::query()->whereHas('contract', fn ($query) => $query->where('client_id', $this->user()->id)->orWhere('freelancer_id', $this->user()->id))->latest()->paginate(30);
        return $this->success($items);
    }

    public function createPaymentIntent(Request $request, string $contractPublicId, MarketplacePaymentOrchestrator $payments)
    {
        $contract = FreelanceContract::query()->where('public_id', $contractPublicId)->firstOrFail();
        $this->authorize('update', $contract);
        abort_unless($contract->client_id === $this->user()->id, 403);
        $data = $request->validate(['milestone_id' => 'required|exists:freelance_milestones,id', 'method' => 'required|in:card,wallet,mobile_money,bank_transfer,offline', 'country' => 'required|string|size:2', 'idempotency_key' => 'required|string|max:100']);
        $milestone = $contract->milestones()->where('id', $data['milestone_id'])->firstOrFail();
        return $this->success($payments->registerIntent($contract, $milestone, $data['method'], $data['country'], $data['idempotency_key']), 201);
    }

    public function payouts()
    {
        $items = MarketplacePaymentLedger::query()->where('operation', 'payout')->whereHas('contract', fn ($query) => $query->where('freelancer_id', $this->user()->id))->latest()->paginate(30);
        return $this->success($items);
    }

    public function openDispute(Request $request, string $contractPublicId, ProfessionalAuditService $audit)
    {
        $contract = FreelanceContract::query()->where('public_id', $contractPublicId)->firstOrFail();
        $this->authorize('update', $contract);
        $data = $request->validate(['milestone_id' => 'nullable|exists:freelance_milestones,id', 'reason' => 'required|string|max:10000']);
        if (!empty($data['milestone_id'])) {
            abort_unless($contract->milestones()->where('id', $data['milestone_id'])->exists(), 422);
        }
        $dispute = DB::transaction(function () use ($contract, $data) {
            $dispute = FreelanceDispute::query()->create($data + ['contract_id' => $contract->id, 'opened_by' => $this->user()->id, 'status' => 'open']);
            $contract->update(['status' => 'disputed']);
            return $dispute;
        });
        $audit->record('freelance.dispute.opened', $dispute, [], [], $this->user()->id);
        return $this->success(['public_id' => $dispute->public_id, 'status' => $dispute->status], 201);
    }

    private function user() { return auth('api')->user(); }
    private function success($data, int $status = 200) { return response()->json(['success' => true, 'data' => $data, 'meta' => ['api_version' => 'v2']], $status); }
}
