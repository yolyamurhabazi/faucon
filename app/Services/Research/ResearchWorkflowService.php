<?php

namespace App\Services\Research;

use App\Models\ResearchContributor;
use App\Models\ResearchIdentifier;
use App\Models\ResearchKeyword;
use App\Models\ResearchRecord;
use App\Models\ResearchVersion;
use App\Services\Professional\ProfessionalAuditService;
use App\User;
use Illuminate\Support\Arr;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Str;
use Illuminate\Validation\ValidationException;
use RuntimeException;

class ResearchWorkflowService
{
    public function __construct(private ProfessionalAuditService $audit, private ResearchNotificationService $notifications)
    {
    }

    public function createDraft(User $user, array $data): ResearchRecord
    {
        $limit = (int) app(ResearchSettingsService::class)->get('max_records_per_user', 500);
        if (!$user->isAdmin() && $limit > 0 && $user->researchRecords()->count() >= $limit) {
            throw ValidationException::withMessages(['title' => trans('research.record_quota_reached')]);
        }
        return DB::transaction(function () use ($user, $data) {
            $record = ResearchRecord::query()->create($this->recordData($data) + ['owner_id' => $user->id, 'status' => 'draft']);
            $this->syncMetadata($record, $data);
            ResearchVersion::query()->create([
                'research_record_id' => $record->id, 'version_number' => 1, 'created_by' => $user->id,
                'status' => 'current', 'change_summary' => trans('research.initial_version'),
                'metadata_snapshot' => $this->snapshot($record->fresh()),
            ]);
            $this->audit->record('research.created', $record, [], ['status' => 'draft'], $user->id);
            return $record->fresh();
        });
    }

    public function updateDraft(ResearchRecord $record, User $user, array $data): ResearchRecord
    {
        if ($record->owner_id !== $user->id || !in_array($record->status, ['draft', 'changes_requested'], true)) {
            throw new RuntimeException(trans('research.record_not_editable'));
        }
        return DB::transaction(function () use ($record, $user, $data) {
            $before = $record->toArray();
            $record->update($this->recordData($data));
            $this->syncMetadata($record, $data);
            $version = $record->currentVersion()->first();
            $version?->update(['metadata_snapshot' => $this->snapshot($record->fresh())]);
            $this->audit->record('research.updated', $record, $before, $record->fresh()->toArray(), $user->id);
            return $record->fresh();
        });
    }

    public function submit(ResearchRecord $record, User $user): ResearchRecord
    {
        if ($record->owner_id !== $user->id || !in_array($record->status, ['draft', 'changes_requested'], true)) {
            throw new RuntimeException(trans('research.record_not_submittable'));
        }
        if (!$record->rights_confirmed || !$record->title || !$record->contributors()->exists() || !$record->subjects()->exists()) {
            throw new RuntimeException(trans('research.submission_incomplete'));
        }
        $record->update(['status' => 'submitted', 'submitted_at' => now()]);
        $record->editorialDecisions()->create(['actor_id' => $user->id, 'decision' => 'submitted', 'reason' => null]);
        $this->audit->record('research.submitted', $record, ['status' => 'draft'], ['status' => 'submitted'], $user->id);
        if ($adminId = User::getMainAdminId()) {
            $this->notifications->notify((int) $adminId, trans('research.notification_submission_title'), trans('research.notification_submission_body', ['title' => $record->title]));
        }
        return $record->fresh();
    }

    public function decide(ResearchRecord $record, User $actor, string $decision, ?string $reason = null, array $metadata = []): ResearchRecord
    {
        $allowedFrom = [
            'approve' => ['submitted'], 'request_changes' => ['submitted'], 'reject' => ['submitted'],
            'withdraw' => ['published'], 'retract' => ['published', 'withdrawn'],
        ];
        if (!in_array($record->status, $allowedFrom[$decision] ?? [], true)) {
            throw new RuntimeException(trans('research.invalid_editorial_transition'));
        }
        $status = match ($decision) {
            'approve' => 'published', 'request_changes' => 'changes_requested', 'reject' => 'rejected',
            'withdraw' => 'withdrawn', 'retract' => 'retracted', default => throw new RuntimeException(trans('research.invalid_editorial_decision')),
        };
        return DB::transaction(function () use ($record, $actor, $decision, $reason, $metadata, $status) {
            $before = $record->status;
            $updates = ['status' => $status];
            if ($status === 'published') {
                if (!$record->rights_confirmed) throw new RuntimeException(trans('research.rights_required'));
                $updates['published_at'] = $record->published_at ?: now();
                $updates['publication_claim'] = $record->publication_claim === 'withdrawn' || $record->publication_claim === 'retracted' ? 'community_deposit' : $record->publication_claim;
                $record->currentVersion()->update(['published_at' => now()]);
            } elseif (in_array($status, ['withdrawn', 'retracted'], true)) {
                $updates['publication_claim'] = $status;
            }
            $record->update($updates);
            $record->editorialDecisions()->create(['actor_id' => $actor->id, 'decision' => $decision, 'reason' => $reason, 'metadata' => $metadata]);
            $this->audit->record('research.' . $decision, $record, ['status' => $before], ['status' => $status, 'reason' => $reason], $actor->id);
            if ((int) $record->owner_id !== (int) $actor->id) {
                $this->notifications->notify((int) $record->owner_id, trans('research.notification_decision_title'), trans('research.notification_decision_body', ['title' => $record->title, 'status' => trans('research.status_' . $status)]));
            }
            return $record->fresh();
        });
    }

    public function createVersion(ResearchRecord $record, User $user, string $summary): ResearchVersion
    {
        if ($record->owner_id !== $user->id && !$user->isAdmin()) throw new RuntimeException(trans('research.not_allowed'));
        return DB::transaction(function () use ($record, $user, $summary) {
            $record->versions()->where('status', 'current')->update(['status' => 'superseded']);
            return $record->versions()->create([
                'version_number' => ((int) $record->versions()->max('version_number')) + 1,
                'created_by' => $user->id, 'status' => 'current', 'change_summary' => $summary,
                'metadata_snapshot' => $this->snapshot($record),
            ]);
        });
    }

    private function recordData(array $data): array
    {
        $recordData = Arr::only($data, ['type', 'language', 'publication_claim', 'access_level', 'rights_confirmed', 'license_code', 'license_url',
            'publication_date', 'embargo_until', 'journal_title', 'volume', 'issue', 'page_range', 'publisher', 'edition',
            'institution', 'degree', 'conference_name', 'country', 'external_url', 'metadata']);
        $recordData['cover_image'] = $data['cover_image'] ?? null;
        if (!empty($recordData['license_code']) && empty($recordData['license_url'])) {
            $recordData['license_url'] = $this->licenseUrl($recordData['license_code']);
        }
        if (!empty($recordData['country'])) $recordData['country'] = strtoupper($recordData['country']);
        return $recordData;
    }

    private function syncMetadata(ResearchRecord $record, array $data): void
    {
        $locale = strtolower((string) ($data['locale'] ?? $data['language'] ?? app()->getLocale()));
        $translation = $record->translateOrNew($locale);
        $translation->fill(Arr::only($data, ['title', 'abstract', 'description', 'methodology', 'results', 'limitations', 'context']));
        $translation->save();
        if (!empty($data['title']) && ($record->wasRecentlyCreated || empty($record->slug))) {
            $record->updateQuietly(['slug' => Str::slug($data['title']) . '-' . Str::lower(Str::random(6))]);
        }
        if (array_key_exists('subject_ids', $data)) $record->subjects()->sync(array_filter((array) $data['subject_ids']));
        if (array_key_exists('skill_ids', $data)) $record->skills()->sync(array_filter((array) $data['skill_ids']));

        if (array_key_exists('keywords', $data)) {
            $record->keywords()->delete();
            foreach ($this->keywords($data['keywords']) as $keyword) {
                ResearchKeyword::query()->create(['research_record_id' => $record->id, 'keyword' => $keyword, 'normalized_keyword' => Str::lower($keyword), 'locale' => $locale]);
            }
        }
        if (array_key_exists('contributors', $data)) {
            $record->contributors()->delete();
            foreach (array_values((array) $data['contributors']) as $position => $contributor) {
                if (empty($contributor['display_name'])) continue;
                $created = ResearchContributor::query()->create([
                    'research_record_id' => $record->id, 'user_id' => $contributor['user_id'] ?? null,
                    'position' => $position + 1, 'role' => $contributor['role'] ?? 'author',
                    'given_name' => $contributor['given_name'] ?? null, 'family_name' => $contributor['family_name'] ?? null,
                    'display_name' => $contributor['display_name'], 'orcid' => $this->normalizeOrcid($contributor['orcid'] ?? null),
                    'orcid_verified' => false, 'is_corresponding' => !empty($contributor['is_corresponding']),
                ]);
                foreach ((array) ($contributor['affiliations'] ?? []) as $affiliation) {
                    if (!empty($affiliation['name'])) {
                        $affiliationData = Arr::only($affiliation, ['name', 'department', 'country', 'ror_id']);
                        if (!empty($affiliationData['country'])) $affiliationData['country'] = strtoupper($affiliationData['country']);
                        if (!empty($affiliationData['ror_id'])) $affiliationData['ror_id'] = preg_replace('#^https://ror\.org/#i', '', $affiliationData['ror_id']);
                        $created->affiliations()->create($affiliationData);
                    }
                }
            }
        }
        if (array_key_exists('identifiers', $data)) {
            foreach ((array) $data['identifiers'] as $identifier) {
                if (empty($identifier['scheme']) || empty($identifier['value'])) continue;
                $scheme = strtolower($identifier['scheme']);
                $normalized = $this->normalizeIdentifier($scheme, trim($identifier['value']));
                if (ResearchIdentifier::query()->where('scheme', $scheme)->where('normalized_value', $normalized)
                    ->where('research_record_id', '!=', $record->id)->exists()) {
                    throw ValidationException::withMessages(['identifiers' => trans('research.duplicate_external_identifier')]);
                }
            }
            $record->identifiers()->delete();
            foreach ((array) $data['identifiers'] as $identifier) {
                if (empty($identifier['scheme']) || empty($identifier['value'])) continue;
                $scheme = strtolower($identifier['scheme']); $value = trim($identifier['value']);
                ResearchIdentifier::query()->create([
                    'research_record_id' => $record->id, 'scheme' => $scheme, 'value' => $value,
                    'normalized_value' => $this->normalizeIdentifier($scheme, $value), 'verified' => false,
                    'resolver_url' => $this->resolverUrl($scheme, $value),
                ]);
            }
        }
    }

    private function keywords($value): array
    {
        $items = is_array($value) ? $value : preg_split('/[,;]+/', (string) $value);
        return collect($items)->map(fn ($item) => trim((string) $item))->filter()->unique(fn ($item) => Str::lower($item))->take(30)->values()->all();
    }

    private function normalizeIdentifier(string $scheme, string $value): string
    {
        return $scheme === 'doi' ? strtolower(trim(preg_replace('#^https?://(dx\.)?doi\.org/#i', '', $value))) : strtolower(preg_replace('/[\s-]+/', '', $value));
    }
    private function normalizeOrcid(?string $value): ?string { return $value ? trim(preg_replace('#^https?://orcid\.org/#i', '', $value)) : null; }
    private function resolverUrl(string $scheme, string $value): ?string { return match ($scheme) { 'doi' => 'https://doi.org/' . $this->normalizeIdentifier($scheme, $value), 'orcid' => 'https://orcid.org/' . $value, default => null }; }
    private function licenseUrl(string $code): ?string
    {
        return match ($code) {
            'CC-BY-4.0' => 'https://creativecommons.org/licenses/by/4.0/',
            'CC-BY-SA-4.0' => 'https://creativecommons.org/licenses/by-sa/4.0/',
            'CC-BY-NC-4.0' => 'https://creativecommons.org/licenses/by-nc/4.0/',
            'CC-BY-NC-SA-4.0' => 'https://creativecommons.org/licenses/by-nc-sa/4.0/',
            'CC0-1.0' => 'https://creativecommons.org/publicdomain/zero/1.0/',
            default => null,
        };
    }
    private function snapshot(ResearchRecord $record): array { return Arr::except($record->loadMissing('translations')->toArray(), ['owner', 'versions', 'files']); }
}
