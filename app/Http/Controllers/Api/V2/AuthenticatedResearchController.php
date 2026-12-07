<?php

namespace App\Http\Controllers\Api\V2;

use App\Http\Controllers\Controller;
use App\Http\Requests\Research\StoreResearchRecordRequest;
use App\Http\Requests\Research\UploadResearchFileRequest;
use App\Models\ResearchRecord;
use App\Services\Research\ResearchFileService;
use App\Services\Research\ResearchWorkflowService;
use Illuminate\Http\Request;

class AuthenticatedResearchController extends Controller
{
    public function store(StoreResearchRecordRequest $request, ResearchWorkflowService $workflow)
    {
        $user = $this->user(); $this->authorizeForUser($user, 'create', ResearchRecord::class);
        $record = $workflow->createDraft($user, $request->validated());
        return $this->success(app(ResearchController::class)->payload($record), 201);
    }
    public function update(StoreResearchRecordRequest $request, string $publicId, ResearchWorkflowService $workflow)
    {
        $user = $this->user(); $record = $this->owned($user->id, $publicId); $this->authorizeForUser($user, 'update', $record);
        return $this->success(app(ResearchController::class)->payload($workflow->updateDraft($record, $user, $request->validated())));
    }
    public function submit(string $publicId, ResearchWorkflowService $workflow)
    {
        $user = $this->user(); $record = $this->owned($user->id, $publicId); $this->authorizeForUser($user, 'submit', $record);
        return $this->success(app(ResearchController::class)->payload($workflow->submit($record, $user)));
    }
    public function version(Request $request, string $publicId, ResearchWorkflowService $workflow)
    {
        $user = $this->user(); $record = $this->owned($user->id, $publicId); $this->authorizeForUser($user, 'update', $record);
        $summary = $request->validate(['change_summary' => 'required|string|max:2000'])['change_summary'];
        $version = $workflow->createVersion($record, $user, $summary);
        return $this->success(['public_id' => $version->public_id, 'version_number' => $version->version_number, 'status' => $version->status], 201);
    }
    public function file(UploadResearchFileRequest $request, string $publicId, ResearchFileService $files)
    {
        $user = $this->user(); $record = $this->owned($user->id, $publicId); $this->authorizeForUser($user, 'upload', $record);
        $file = $files->store($record, $record->currentVersion()->firstOrFail(), $request->file('file'), $request->input('role'), $request->input('access_level'), $request->input('embargo_until'));
        return $this->success(['public_id' => $file->public_id, 'name' => $file->original_name, 'role' => $file->role, 'scan_status' => $file->virus_scan_status], 201);
    }
    private function owned(int $userId, string $publicId): ResearchRecord { return ResearchRecord::query()->where('owner_id', $userId)->where('public_id', $publicId)->firstOrFail(); }
    private function user() { $user = auth('api')->user() ?: auth()->user(); abort_unless($user, 401); return $user; }
    private function success($data, int $status = 200) { return response()->json(['success' => true, 'data' => $data, 'meta' => ['api_version' => 'v2']], $status); }
}
