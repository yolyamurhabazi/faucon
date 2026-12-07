<?php

namespace App\Http\Controllers\Web;

use App\Http\Controllers\Controller;
use App\Http\Controllers\Web\Concerns\UsesSingleCatalogSearch;
use App\Models\ProfessionalComment;
use App\Models\ProfessionalReaction;
use App\Models\ProfessionalReport;
use App\Models\ResearchContributor;
use App\Models\ResearchFile;
use App\Models\ResearchRecord;
use App\Models\ResearchSavedSearch;
use App\Services\Professional\ProfessionalAccessService;
use App\Services\Professional\ProfessionalAuditService;
use App\Services\Professional\SocialIdempotencyService;
use App\Services\Research\Contracts\ResearchSearchEngine;
use App\Services\Research\ResearchCitationService;
use App\Services\Research\ResearchMetricsService;
use App\Services\Research\ResearchNotificationService;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Storage;
use Illuminate\Support\Arr;

class ResearchController extends Controller
{
    use UsesSingleCatalogSearch;

    public function index(Request $request, ResearchSearchEngine $search)
    {
        $this->feature();
        $this->prepareSingleCatalogSearch($request);
        if (!$request->filled('search') && !$request->filled('q')) {
            $request->attributes->set('catalog_force_newest', true);
        }
        $viewerId = auth('web')->id();
        $records = $search->query($request, $viewerId)->paginate(12)->withQueryString();
        $data = [
            'pageTitle' => trans('research.library'), 'pageDescription' => trans('research.library_description'),
            'records' => $records,
        ];
        if ($request->ajax()) {
            return response()->json([
                'data' => (string) view('design_1.web.research.cards', $data),
                'pagination' => (string) $records->links('vendor.pagination.design_1'), 'no_result' => $records->isEmpty(),
                'result_count' => $records->total(),
                'specific_content' => ['el' => '.js-research-result-count', 'html' => (string) $records->total()],
            ]);
        }
        return view('design_1.web.research.index', $data);
    }

    public function show(Request $request, string $publicId, ?string $slug, ResearchMetricsService $metrics, ProfessionalAccessService $access)
    {
        $this->feature();
        $blocked = auth('web')->check() ? $access->blockedUserIds((int) auth('web')->id()) : [];
        $record = ResearchRecord::query()->where('public_id', $publicId)->publicCatalog()
            ->when($blocked, fn ($q) => $q->whereNotIn('owner_id', $blocked))
            ->with([
                'translations', 'owner.professionalProfile', 'subjects.translations', 'keywords', 'contributors.affiliations',
                'identifiers', 'versions.files', 'references.citedRecord.translations',
                'relations.relatedRecord' => fn ($q) => $q->publicCatalog()->with('translations'),
                'incomingRelations.record' => fn ($q) => $q->publicCatalog()->with('translations'),
                'skills.translations',
                'editorialDecisions.actor',
                'courses' => fn ($q) => $q->where('status', 'active')->with('translations'),
                'projects' => fn ($q) => $q->where('status', 'published')->where('visibility', 'public'),
                'startups' => fn ($q) => $q->where('status', 'published'),
                'comments' => fn ($q) => $q->where('status', 'published')->whereNull('parent_id')
                    ->when($blocked, fn ($comments) => $comments->whereNotIn('user_id', $blocked))
                    ->with(['user.professionalProfile', 'replies' => fn ($replies) => $replies->where('status', 'published')
                        ->when($blocked, fn ($nested) => $nested->whereNotIn('user_id', $blocked))->with('user.professionalProfile')]),
            ])->withCount([
                'comments' => fn ($q) => $q->where('status', 'published'), 'bookmarks', 'reactions', 'references',
                'metricEvents as views_count' => fn ($q) => $q->where('event_type', 'view'),
                'metricEvents as downloads_count' => fn ($q) => $q->where('event_type', 'download'),
            ])->firstOrFail();
        if ($slug !== $record->slug) return redirect($record->canonical_url, 301);
        $metrics->record($record, 'view', $request);
        return view('design_1.web.research.show', [
            'pageTitle' => $record->title, 'pageDescription' => $record->abstract ?: $record->description,
            'record' => $record, 'jsonLd' => $this->jsonLd($record),
        ]);
    }

    public function subject(string $slug) { return redirect('/research?subject=' . urlencode($slug)); }

    public function author(string $publicId, ResearchSearchEngine $search)
    {
        $this->feature();
        $contributor = ResearchContributor::query()->where('public_id', $publicId)->with('affiliations')->firstOrFail();
        $request = request()->merge(['author' => $contributor->orcid ?: $contributor->display_name]);
        $records = $search->query($request, auth('web')->id())->paginate(12)->withQueryString();
        return view('design_1.web.research.author', ['pageTitle' => $contributor->display_name, 'contributor' => $contributor, 'records' => $records]);
    }

    public function cite(string $publicId, string $format, ResearchCitationService $citations)
    {
        $this->feature();
        abort_unless(in_array($format, ['bib', 'ris', 'json'], true), 404);
        $record = $this->publicRecord($publicId);
        $citation = $citations->render($record, $format);
        return response($citation['body'])->header('Content-Type', $citation['mime'] . '; charset=UTF-8')
            ->header('Content-Disposition', 'attachment; filename="' . $record->slug . '.' . $citation['extension'] . '"');
    }

    public function file(Request $request, string $publicId, string $filePublicId, string $disposition, ResearchMetricsService $metrics)
    {
        $this->feature();
        $file = ResearchFile::query()->where('public_id', $filePublicId)->whereHas('version.record', fn ($q) => $q->where('public_id', $publicId))
            ->with('version.record')->firstOrFail();
        $this->authorize('view', $file);
        abort_unless(Storage::disk($file->storage_disk)->exists($file->storage_path), 404);
        $recorded = $metrics->record($file->version->record, $disposition === 'download' ? 'download' : 'file_view', $request, $file);
        if ($disposition === 'download' && $recorded) {
            ResearchFile::query()->whereKey($file->id)->increment('download_count');
        }
        $safeName = preg_replace('/[\r\n"]+/', '', $file->original_name) ?: 'research-file';
        $headers = ['Content-Type' => $file->mime_type, 'X-Content-Type-Options' => 'nosniff', 'Cache-Control' => 'private, no-store',
            'Content-Disposition' => ($disposition === 'download' ? 'attachment' : 'inline') . '; filename="' . $safeName . '"'];
        return Storage::disk($file->storage_disk)->response($file->storage_path, $file->original_name, $headers);
    }

    public function comment(Request $request, string $publicId, ProfessionalAccessService $access, ResearchNotificationService $notifications, SocialIdempotencyService $idempotency)
    {
        $record = $this->publicRecord($publicId);
        abort_if($access->usersAreBlocked((int) auth('web')->id(), (int) $record->owner_id), 403);
        $data = $request->validate(['body' => 'required|string|max:5000', 'parent_id' => 'nullable|integer|exists:professional_comments,id']);
        if (!empty($data['parent_id'])) {
            $parent = ProfessionalComment::query()->whereKey($data['parent_id'])->where('commentable_type', $record->getMorphClass())->where('commentable_id', $record->id)->first();
            abort_unless($parent, 422);
            abort_if($access->usersAreBlocked((int) auth('web')->id(), (int) $parent->user_id), 403);
        }
        $result = $idempotency->run(auth()->user(), $request->header('Idempotency-Key'), 'research.comment:'.$record->public_id, function () use ($record, $data, $notifications) {
            $comment = $record->comments()->create($data + ['user_id' => auth('web')->id(), 'status' => app(\App\Services\Research\ResearchSettingsService::class)->get('comments_require_moderation') ? 'pending' : 'published']);
            if ((int) $record->owner_id !== (int) auth('web')->id()) {
                $notifications->notify((int) $record->owner_id, trans('research.notification_comment_title'), trans('research.notification_comment_body', ['title' => $record->title]));
            }
            $comment->load(['user.professionalProfile', 'replies.user.professionalProfile']);
            return [
                'success' => true,
                'data' => ['count' => $record->comments()->where('status', 'published')->count(), 'published' => $comment->status === 'published'],
                'html' => ['fragment' => $comment->status === 'published' ? (string) view('design_1.web.research.partials.comment', ['record' => $record, 'comment' => $comment, 'isReply' => !empty($data['parent_id'])]) : ''],
                'meta' => ['counts' => ['count' => $record->comments()->where('status', 'published')->count()]],
                'message' => trans('research.comment_added'),
            ];
        });
        if ($request->expectsJson()) return response()->json($result, 201);
        return back()->with('toast', ['title' => trans('public.success'), 'msg' => trans('research.comment_added'), 'status' => 'success']);
    }

    public function react(Request $request, string $publicId, ProfessionalAccessService $access, SocialIdempotencyService $idempotency)
    {
        $record = $this->publicRecord($publicId);
        abort_if($access->usersAreBlocked((int) auth('web')->id(), (int) $record->owner_id), 403);
        $type = $request->validate(['type' => 'required|in:like,celebrate,support,insightful'])['type'];
        $result = $idempotency->run(auth()->user(), $request->header('Idempotency-Key'), 'research.react:'.$record->public_id, function () use ($record, $type) {
            $identity = ['user_id' => auth('web')->id(), 'reactable_type' => $record->getMorphClass(), 'reactable_id' => $record->id];
            $existing = ProfessionalReaction::query()->where($identity)->lockForUpdate()->first();
            if ($existing?->type === $type) { $existing->delete(); $active = false; }
            else { ProfessionalReaction::query()->updateOrCreate($identity, ['type' => $type]); $active = true; }
            $count = $record->reactions()->count();
            return ['success' => true, 'data' => ['active' => $active, 'count' => $count], 'html' => [], 'meta' => ['counts' => ['count' => $count]], 'message' => null];
        });
        if ($request->expectsJson()) {
            return response()->json($result);
        }
        return back();
    }

    public function bookmark(Request $request, string $publicId, SocialIdempotencyService $idempotency)
    {
        $record = $this->publicRecord($publicId);
        $key = ['user_id' => auth('web')->id(), 'bookmarkable_type' => $record->getMorphClass(), 'bookmarkable_id' => $record->id];
        $result = $idempotency->run(auth()->user(), $request->header('Idempotency-Key'), 'research.bookmark:'.$record->public_id, function () use ($record, $key) {
            $active = !DB::table('professional_bookmarks')->where($key)->exists();
            $active ? DB::table('professional_bookmarks')->insert($key + ['created_at' => now(), 'updated_at' => now()]) : DB::table('professional_bookmarks')->where($key)->delete();
            $count = DB::table('professional_bookmarks')->where('bookmarkable_type', $record->getMorphClass())->where('bookmarkable_id', $record->id)->count();
            return ['success' => true, 'data' => ['active' => $active, 'count' => $count], 'html' => [], 'meta' => ['counts' => ['count' => $count]], 'message' => null];
        });
        if ($request->expectsJson()) {
            return response()->json($result);
        }
        return back();
    }

    public function saveSearch(Request $request)
    {
        $data = $request->validate(['name' => 'required|string|max:120', 'alerts_enabled' => 'nullable|boolean', 'filters' => 'nullable|array']);
        $filters = collect(Arr::only($data['filters'] ?? [], ['search', 'type', 'subject', 'author', 'institution', 'language', 'country', 'year_from', 'year_to', 'availability', 'license_code', 'publication_claim', 'sort']))
            ->filter(fn ($value) => is_scalar($value) && (string) $value !== '')->map(fn ($value) => mb_substr((string) $value, 0, 255))->all();
        ResearchSavedSearch::query()->create(['user_id' => auth('web')->id(), 'name' => $data['name'], 'alerts_enabled' => $request->boolean('alerts_enabled'), 'filters' => $filters]);
        if ($request->expectsJson()) {
            return response()->json(['success' => true, 'data' => [], 'html' => [], 'meta' => [], 'message' => trans('research.search_saved')]);
        }
        return back()->with('toast', ['title' => trans('public.success'), 'msg' => trans('research.search_saved'), 'status' => 'success']);
    }

    public function report(Request $request, string $publicId, ProfessionalAuditService $audit, ResearchNotificationService $notifications)
    {
        $record = $this->publicRecord($publicId);
        abort_if((int) $record->owner_id === (int) auth('web')->id(), 422);
        $data = $request->validate([
            'reason' => 'required|in:spam,harassment,dangerous_link,fraud,illegal,copyright,metadata_error,other',
            'details' => 'nullable|string|max:5000',
        ]);
        $risk = in_array($data['reason'], ['dangerous_link', 'fraud', 'illegal', 'copyright'], true) ? 80 : ($data['reason'] === 'harassment' ? 60 : 30);
        $report = ProfessionalReport::query()
            ->where('reporter_id', auth('web')->id())->where('reportable_type', $record->getMorphClass())
            ->where('reportable_id', $record->id)->whereIn('status', ['open', 'reviewing'])->first();
        if (!$report) {
            $report = ProfessionalReport::query()->create($data + [
                'reporter_id' => auth('web')->id(), 'reportable_type' => $record->getMorphClass(),
                'reportable_id' => $record->id, 'risk_score' => $risk,
            ]);
            $audit->record('research.reported', $report, [], ['reason' => $data['reason']], auth('web')->id());
            if ($adminId = \App\User::getMainAdminId()) {
                $notifications->notify((int) $adminId, trans('research.notification_report_title'), trans('research.notification_report_body', ['title' => $record->title]));
            }
        }
        if ($request->expectsJson()) {
            return response()->json(['success' => true, 'data' => [], 'html' => [], 'meta' => [], 'message' => trans('research.report_received')]);
        }
        return back()->with('toast', ['title' => trans('public.success'), 'msg' => trans('research.report_received'), 'status' => 'success']);
    }

    private function publicRecord(string $publicId): ResearchRecord
    {
        $this->feature();
        $query = ResearchRecord::query()->where('public_id', $publicId)->publicCatalog();
        if ($viewerId = auth('web')->id()) {
            $query = app(ProfessionalAccessService::class)->excludeBlockedAuthors($query, 'owner_id', (int) $viewerId);
        }
        return $query->firstOrFail();
    }
    private function feature(): void { abort_if(empty(getFeaturesSettings('research_repository')), 404); }

    private function jsonLd(ResearchRecord $record): array
    {
        $type = match ($record->type) { 'book', 'book_chapter' => 'Book', 'dataset' => 'Dataset', default => 'ScholarlyArticle' };
        return array_filter(['@context' => 'https://schema.org', '@type' => $type, 'name' => $record->title,
            'description' => strip_tags((string) $record->abstract), 'url' => $record->canonical_url,
            'datePublished' => optional($record->publication_date)->toDateString(), 'inLanguage' => $record->language,
            'author' => $record->contributors->where('role', 'author')->map(fn ($author) => ['@type' => 'Person', 'name' => $author->display_name, 'sameAs' => $author->orcid_verified ? 'https://orcid.org/' . $author->orcid : null])->values()->all(),
            'publisher' => $record->publisher ? ['@type' => 'Organization', 'name' => $record->publisher] : null,
            'license' => $record->license_url, 'keywords' => $record->keywords->pluck('keyword')->implode(', '),
            'identifier' => $record->identifiers->map(fn ($id) => strtoupper($id->scheme) . ':' . $id->value)->values()->all(),
            'citation' => $record->references->map(fn ($reference) => $reference->raw_citation)->values()->all(),
        ], fn ($value) => $value !== null && $value !== '');
    }
}
