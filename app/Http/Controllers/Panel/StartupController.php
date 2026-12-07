<?php

namespace App\Http\Controllers\Panel;

use App\Http\Controllers\Controller;
use App\Models\IncubationApplication;
use App\Models\IncubationProgram;
use App\Models\Startup;
use App\Models\StartupMilestone;
use App\Services\Professional\ProfessionalAuditService;
use App\User;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Str;

class StartupController extends Controller
{
    public function index()
    {
        abort_if(empty(getFeaturesSettings('startup_ecosystem')), 404);
        $this->authorize('panel_startups');
        return view('design_1.panel.professional.startups', [
            'pageTitle' => trans('professional.startups'),
            'startups' => Startup::query()->where('status', 'published')->with(['owner', 'members'])->latest()->paginate(12),
            'mine' => Startup::query()->where('owner_id', auth()->id())->orWhereHas('members', fn ($q) => $q->where('users.id', auth()->id())->where('startup_members.status', 'active'))->latest()->get(),
            'invitations' => Startup::query()->whereHas('members', fn ($q) => $q->where('users.id', auth()->id())->where('startup_members.status', 'invited'))->get(),
            'programs' => IncubationProgram::query()->whereIn('status', ['open', 'active'])->with('organization')->latest()->get(),
        ]);
    }

    public function store(Request $request, ProfessionalAuditService $audit)
    {
        $this->enabled();
        $this->authorize('panel_startups_manage');
        $data = $request->validate([
            'name' => 'required|string|max:160', 'tagline' => 'nullable|string|max:255', 'pitch' => 'nullable|string|max:20000',
            'sector' => 'nullable|string|max:120', 'stage' => 'required|in:idea,prototype,mvp,early,growth,scale',
            'country' => 'nullable|string|size:2', 'website' => 'nullable|url|max:255',
            'logo' => 'nullable|string|max:500', 'cover_image' => 'nullable|string|max:500',
        ]);
        $startup = Startup::query()->create($data + ['owner_id' => auth()->id(), 'slug' => Str::slug($data['name']) . '-' . Str::lower(Str::random(5)), 'status' => 'published']);
        $startup->members()->attach(auth()->id(), ['role' => 'owner', 'status' => 'active']);
        $audit->record('startup.created', $startup);
        return back();
    }

    public function invite(Request $request, string $publicId, ProfessionalAuditService $audit)
    {
        $this->enabled();
        $startup = $this->managedStartup($publicId, ['owner', 'admin']);
        $data = $request->validate(['email' => 'required|email|exists:users,email', 'role' => 'required|in:admin,editor,recruiter,finance,member', 'title' => 'nullable|string|max:120']);
        $user = User::query()->where('email', $data['email'])->firstOrFail();
        abort_if($user->id === $startup->owner_id, 422);
        $startup->members()->syncWithoutDetaching([$user->id => ['role' => $data['role'], 'title' => $data['title'] ?? null, 'status' => 'invited']]);
        $audit->record('startup.member.invited', $startup, [], ['user_id' => $user->id, 'role' => $data['role']]);
        return back();
    }

    public function respondToInvitation(Request $request, string $publicId, ProfessionalAuditService $audit)
    {
        $this->enabled();
        $startup = Startup::query()->where('public_id', $publicId)
            ->whereHas('members', fn ($query) => $query->where('users.id', auth()->id())->where('startup_members.status', 'invited'))->firstOrFail();
        $status = $request->validate(['action' => 'required|in:accept,decline'])['action'] === 'accept' ? 'active' : 'declined';
        $startup->members()->updateExistingPivot(auth()->id(), ['status' => $status]);
        $audit->record("startup.member.{$status}", $startup);
        return back();
    }

    public function storeMilestone(Request $request, string $publicId, ProfessionalAuditService $audit)
    {
        $this->enabled();
        $startup = $this->managedStartup($publicId, ['owner', 'admin', 'editor']);
        $data = $request->validate(['title' => 'required|string|max:160', 'description' => 'nullable|string|max:5000', 'target_date' => 'nullable|date', 'status' => 'required|in:planned,in_progress,completed,blocked']);
        if ($data['status'] === 'completed') {
            $data['completed_at'] = now()->toDateString();
        }
        $milestone = $startup->milestones()->create($data);
        $audit->record('startup.milestone.created', $milestone);
        return back();
    }

    public function storeProgram(Request $request, ProfessionalAuditService $audit)
    {
        abort_if(empty(getFeaturesSettings('startup_incubation')), 404);
        $this->authorize('panel_startups_incubation');
        abort_unless(auth()->user()->isOrganization() || auth()->user()->isTeacher(), 403);
        $data = $request->validate([
            'title' => 'required|string|max:160', 'description' => 'nullable|string|max:20000',
            'applications_open_at' => 'nullable|date', 'applications_close_at' => 'nullable|date|after_or_equal:applications_open_at',
            'starts_at' => 'nullable|date', 'ends_at' => 'nullable|date|after_or_equal:starts_at', 'capacity' => 'nullable|integer|min:1|max:10000',
        ]);
        $program = IncubationProgram::query()->create($data + ['organization_id' => auth()->id(), 'slug' => Str::slug($data['title']) . '-' . Str::lower(Str::random(5)), 'status' => 'open']);
        $audit->record('incubation.program.created', $program);
        return back();
    }

    public function applyToProgram(Request $request, string $publicId, ProfessionalAuditService $audit)
    {
        abort_if(empty(getFeaturesSettings('startup_incubation')), 404);
        $this->authorize('panel_startups_incubation');
        $program = IncubationProgram::query()->where('public_id', $publicId)->where('status', 'open')->firstOrFail();
        $data = $request->validate(['startup_id' => 'required|exists:startups,id', 'motivation' => 'required|string|max:10000']);
        $startup = Startup::query()->where('id', $data['startup_id'])->where(fn ($query) => $query->where('owner_id', auth()->id())->orWhereHas('members', fn ($members) => $members->where('users.id', auth()->id())->where('startup_members.status', 'active')->whereIn('startup_members.role', ['owner', 'admin'])))->firstOrFail();
        $application = IncubationApplication::query()->updateOrCreate(['program_id' => $program->id, 'startup_id' => $startup->id], ['motivation' => $data['motivation'], 'status' => 'submitted']);
        $audit->record('incubation.application.submitted', $application);
        return back();
    }

    private function managedStartup(string $publicId, array $roles): Startup
    {
        return Startup::query()->where('public_id', $publicId)->where(fn ($query) => $query
            ->where('owner_id', auth()->id())
            ->orWhereHas('members', fn ($members) => $members->where('users.id', auth()->id())->where('startup_members.status', 'active')->whereIn('startup_members.role', $roles)))
            ->firstOrFail();
    }

    private function enabled(): void
    {
        abort_if(empty(getFeaturesSettings('startup_ecosystem')), 404);
        $this->authorize('panel_startups_manage');
    }
}
