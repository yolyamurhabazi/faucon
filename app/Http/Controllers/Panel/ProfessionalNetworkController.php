<?php

namespace App\Http\Controllers\Panel;

use App\Http\Controllers\Controller;
use App\Models\ProfessionalBlock;
use App\Models\ProfessionalProfile;
use App\Models\ProfessionalProject;
use App\Models\Skill;
use App\Models\Startup;
use App\Services\Professional\ProfessionalAuditService;
use App\Services\Professional\ProfessionalAccessService;
use App\Services\Professional\SocialIdempotencyService;
use App\User;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;

class ProfessionalNetworkController extends Controller
{
    public function connect(User $user, Request $request, ProfessionalAccessService $access, ProfessionalAuditService $audit, SocialIdempotencyService $idempotency)
    {
        $this->enabled();
        abort_if($user->id === auth()->id() || $access->usersAreBlocked(auth()->id(), $user->id), 403);

        $result = $idempotency->run(auth()->user(), $request->header('Idempotency-Key'), 'connection.request:'.$user->id, function () use ($user, $audit) {
            $existing = DB::table('professional_connections')->where(fn ($query) => $query
                ->where('requester_id', auth()->id())->where('addressee_id', $user->id))
                ->orWhere(fn ($query) => $query->where('requester_id', $user->id)->where('addressee_id', auth()->id()))
                ->lockForUpdate()->first();
            if (!$existing) {
                DB::table('professional_connections')->insert([
                    'requester_id' => auth()->id(), 'addressee_id' => $user->id, 'status' => 'pending', 'created_at' => now(), 'updated_at' => now(),
                ]);
                $audit->record('professional.connection.requested', $user);
            }
            return ['status' => $existing->status ?? 'pending', 'active' => true];
        });
        return $this->respondTo($request, $result);
    }

    public function respond(int $id, Request $request, ProfessionalAuditService $audit)
    {
        $this->enabled();
        $action = $request->validate(['action' => 'required|in:accept,decline'])['action'];
        $connection = DB::table('professional_connections')->where('id', $id)->where('addressee_id', auth()->id())->where('status', 'pending')->first();
        abort_if(!$connection, 404);
        $status = $action === 'accept' ? 'accepted' : 'declined';
        DB::table('professional_connections')->where('id', $id)->update(['status' => $status, 'updated_at' => now()]);
        $audit->record("professional.connection.{$status}", User::query()->find($connection->requester_id));
        return $this->respondTo($request, ['status' => $status]);
    }

    public function disconnect(int $id, Request $request, ProfessionalAuditService $audit)
    {
        $connection = DB::table('professional_connections')->where('id', $id)
            ->where(fn ($query) => $query->where('requester_id', auth()->id())->orWhere('addressee_id', auth()->id()))->first();
        abort_if(!$connection, 404);
        DB::table('professional_connections')->where('id', $id)->delete();
        $audit->record('professional.connection.removed');
        return $this->respondTo($request, ['removed' => true]);
    }

    public function follow(Request $request, string $type, string $publicId, ProfessionalAuditService $audit, ProfessionalAccessService $access, SocialIdempotencyService $idempotency)
    {
        $this->enabled();
        $target = $this->resolveTarget($type, $publicId);
        abort_if($target instanceof ProfessionalProfile && $target->user_id === auth()->id(), 422);
        $targetUserId = $target instanceof ProfessionalProfile ? $target->user_id : ($target->owner_id ?? null);
        abort_if($targetUserId && $access->usersAreBlocked((int) auth()->id(), (int) $targetUserId), 403);
        $identity = ['user_id' => auth()->id(), 'followable_type' => $target->getMorphClass(), 'followable_id' => $target->getKey()];
        $result = $idempotency->run(auth()->user(), $request->header('Idempotency-Key'), 'follow.toggle:'.$type.':'.$publicId, function () use ($identity, $audit, $target) {
            if (DB::table('professional_follows')->where($identity)->lockForUpdate()->exists()) {
                DB::table('professional_follows')->where($identity)->delete();
                $audit->record('professional.follow.removed', $target);
                $active = false;
            } else {
                DB::table('professional_follows')->insert($identity + ['created_at' => now(), 'updated_at' => now()]);
                $audit->record('professional.follow.created', $target);
                $active = true;
            }
            return ['active' => $active];
        });
        return $this->respondTo($request, $result);
    }

    public function block(User $user, Request $request, ProfessionalAuditService $audit)
    {
        $this->enabled();
        abort_if($user->id === auth()->id(), 422);
        ProfessionalBlock::query()->updateOrCreate(
            ['blocker_id' => auth()->id(), 'blocked_id' => $user->id],
            ['reason' => $request->validate(['reason' => 'nullable|string|max:1000'])['reason'] ?? null]
        );
        DB::table('professional_connections')->where(fn ($query) => $query
            ->where('requester_id', auth()->id())->where('addressee_id', $user->id))
            ->orWhere(fn ($query) => $query->where('requester_id', $user->id)->where('addressee_id', auth()->id()))->delete();
        $audit->record('professional.user.blocked', $user);
        return $this->respondTo($request, ['blocked' => true]);
    }

    public function blockUsername(string $username, Request $request, ProfessionalAuditService $audit)
    {
        return $this->block(User::query()->where('username', $username)->firstOrFail(), $request, $audit);
    }

    public function unblock(User $user, Request $request, ProfessionalAuditService $audit)
    {
        ProfessionalBlock::query()->where('blocker_id', auth()->id())->where('blocked_id', $user->id)->delete();
        $audit->record('professional.user.unblocked', $user);
        return $this->respondTo($request, ['blocked' => false]);
    }

    private function resolveTarget(string $type, string $publicId)
    {
        $model = match ($type) {
            'profile' => ProfessionalProfile::class,
            'startup' => Startup::class,
            'project' => ProfessionalProject::class,
            'skill' => Skill::class,
            default => abort(404),
        };
        return $model::query()->where('public_id', $publicId)->firstOrFail();
    }

    private function enabled(): void
    {
        abort_if(empty(getFeaturesSettings('professional_network')), 404);
        $this->authorize('panel_professional_network');
    }

    private function respondTo(Request $request, array $data)
    {
        return $request->expectsJson() || $request->ajax()
            ? response()->json(['success' => true, 'data' => $data, 'html' => (object) [], 'meta' => (object) [], 'message' => null])
            : back();
    }
}
