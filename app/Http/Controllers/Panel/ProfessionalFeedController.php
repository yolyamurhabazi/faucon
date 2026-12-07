<?php

namespace App\Http\Controllers\Panel;

use App\Http\Controllers\Controller;
use App\Models\ProfessionalComment;
use App\Models\ProfessionalPost;
use App\Models\ProfessionalReport;
use App\Models\ProfessionalReaction;
use App\Services\Professional\ProfessionalAccessService;
use App\Services\Professional\ProfessionalAuditService;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;

class ProfessionalFeedController extends Controller
{
    public function index(ProfessionalAccessService $access)
    {
        abort_if(empty(getFeaturesSettings('professional_network')), 404);
        $this->authorize('panel_professional_network');
        return redirect('/', 302);
    }

    public function store(Request $request)
    {
        $this->enabled();
        $data = $request->validate(['body' => 'required|string|max:10000', 'visibility' => 'required|in:public,connections']);
        ProfessionalPost::query()->create($data + ['author_id' => auth()->id(), 'status' => 'published']);
        return back();
    }

    public function react(string $publicId, Request $request)
    {
        $this->enabled();
        $post = ProfessionalPost::query()->where('public_id', $publicId)->firstOrFail();
        $type = $request->validate(['type' => 'required|in:like,celebrate,support,insightful'])['type'];
        ProfessionalReaction::query()->updateOrCreate(['user_id' => auth()->id(), 'reactable_type' => $post->getMorphClass(), 'reactable_id' => $post->id], ['type' => $type]);
        return back();
    }

    public function comment(string $publicId, Request $request, ProfessionalAccessService $access, ProfessionalAuditService $audit)
    {
        $this->enabled();
        $post = ProfessionalPost::query()->where('public_id', $publicId)->where('status', 'published')->firstOrFail();
        abort_if($access->usersAreBlocked(auth()->id(), $post->author_id), 403);
        $data = $request->validate(['body' => 'required|string|max:5000', 'parent_id' => 'nullable|exists:professional_comments,id']);
        if (!empty($data['parent_id'])) {
            abort_unless(ProfessionalComment::query()->where('id', $data['parent_id'])->where('commentable_type', $post->getMorphClass())->where('commentable_id', $post->id)->exists(), 422);
        }
        $comment = $post->comments()->create($data + ['user_id' => auth()->id(), 'status' => 'published']);
        $audit->record('professional.post.commented', $comment);
        return back();
    }

    public function bookmark(string $publicId)
    {
        $this->enabled();
        $post = ProfessionalPost::query()->where('public_id', $publicId)->where('status', 'published')->firstOrFail();
        $identity = ['user_id' => auth()->id(), 'bookmarkable_type' => $post->getMorphClass(), 'bookmarkable_id' => $post->id];
        DB::table('professional_bookmarks')->where($identity)->exists()
            ? DB::table('professional_bookmarks')->where($identity)->delete()
            : DB::table('professional_bookmarks')->insert($identity + ['created_at' => now(), 'updated_at' => now()]);
        return back();
    }

    public function repost(string $publicId, Request $request)
    {
        $this->enabled();
        $post = ProfessionalPost::query()->where('public_id', $publicId)->where('visibility', 'public')->where('status', 'published')->firstOrFail();
        ProfessionalPost::query()->create([
            'author_id' => auth()->id(), 'repost_of_id' => $post->id,
            'body' => $request->validate(['body' => 'nullable|string|max:5000'])['body'] ?? null,
            'post_type' => 'post', 'visibility' => 'public', 'status' => 'published',
        ]);
        return back();
    }

    public function report(string $publicId, Request $request, ProfessionalAuditService $audit)
    {
        $this->enabled();
        $post = ProfessionalPost::query()->where('public_id', $publicId)->firstOrFail();
        $data = $request->validate(['reason' => 'required|in:spam,harassment,dangerous_link,fraud,illegal,other', 'details' => 'nullable|string|max:5000']);
        $risk = in_array($data['reason'], ['dangerous_link', 'fraud', 'illegal'], true) ? 80 : ($data['reason'] === 'harassment' ? 60 : 30);
        $report = ProfessionalReport::query()->create($data + [
            'reporter_id' => auth()->id(), 'reportable_type' => $post->getMorphClass(), 'reportable_id' => $post->id, 'risk_score' => $risk,
        ]);
        $audit->record('professional.content.reported', $report);
        return back();
    }

    private function enabled(): void
    {
        abort_if(empty(getFeaturesSettings('professional_network')), 404);
        $this->authorize('panel_professional_network');
    }
}
