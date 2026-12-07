<?php

namespace App\Http\Requests\Research;

use App\Models\ResearchRecord;
use Illuminate\Foundation\Http\FormRequest;
use Illuminate\Validation\Rule;

class StoreResearchRecordRequest extends FormRequest
{
    public function authorize(): bool { return auth()->check() || auth('api')->check(); }

    protected function prepareForValidation(): void
    {
        $identifiers = collect((array) $this->input('identifiers'))->filter(fn ($item) => !empty($item['scheme']) && !empty($item['value']))->values()->all();
        $contributors = collect((array) $this->input('contributors'))->map(function ($contributor) {
            $contributor['affiliations'] = collect((array) ($contributor['affiliations'] ?? []))->filter(fn ($item) => !empty($item['name']))->values()->all();
            return $contributor;
        })->values()->all();
        $this->merge(['identifiers' => $identifiers, 'contributors' => $contributors]);
    }

    public function rules(): array
    {
        $maxEmbargoDate = now()->addMonths((int) app(\App\Services\Research\ResearchSettingsService::class)->get('max_embargo_months', 60))->toDateString();
        return [
            'type' => ['required', Rule::in(ResearchRecord::TYPES)],
            'language' => ['required', 'string', 'max:12', 'regex:/^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$/'],
            'locale' => ['nullable', 'string', 'max:12'],
            'title' => ['required', 'string', 'max:500'],
            'abstract' => ['nullable', 'string', 'max:30000'], 'description' => ['nullable', 'string', 'max:50000'],
            'methodology' => ['nullable', 'string', 'max:30000'], 'results' => ['nullable', 'string', 'max:30000'],
            'limitations' => ['nullable', 'string', 'max:20000'], 'context' => ['nullable', 'string', 'max:20000'],
            'publication_claim' => ['required', Rule::in(ResearchRecord::PUBLICATION_CLAIMS)],
            'access_level' => ['required', Rule::in(ResearchRecord::ACCESS_LEVELS)],
            'rights_confirmed' => ['accepted'], 'license_code' => ['required', 'string', 'max:40', Rule::in((array) app(\App\Services\Research\ResearchSettingsService::class)->get('allowed_licenses', []))],
            'license_url' => ['nullable', 'url', 'max:255'],
            'publication_date' => [Rule::requiredIf(fn () => in_array($this->input('publication_claim'), ['external_publication', 'peer_reviewed'], true)), 'nullable', 'date'],
            'embargo_until' => ['nullable', 'date', 'after:today', 'before_or_equal:' . $maxEmbargoDate], 'country' => ['nullable', 'string', 'size:2'],
            'external_url' => ['nullable', 'url', 'max:255'],
            'cover_image' => ['nullable', 'string', 'max:500'],
            'journal_title' => [Rule::requiredIf(fn () => $this->input('type') === 'journal_article'), 'nullable', 'string', 'max:255'],
            'volume' => ['nullable', 'string', 'max:40'], 'issue' => ['nullable', 'string', 'max:40'],
            'page_range' => ['nullable', 'string', 'max:60'],
            'publisher' => [Rule::requiredIf(fn () => in_array($this->input('type'), ['book', 'book_chapter'], true)), 'nullable', 'string', 'max:255'],
            'edition' => ['nullable', 'string', 'max:60'],
            'institution' => [Rule::requiredIf(fn () => $this->input('type') === 'thesis'), 'nullable', 'string', 'max:255'],
            'degree' => [Rule::requiredIf(fn () => $this->input('type') === 'thesis'), 'nullable', 'string', 'max:255'],
            'conference_name' => [Rule::requiredIf(fn () => $this->input('type') === 'conference_paper'), 'nullable', 'string', 'max:255'],
            'subject_ids' => ['required', 'array', 'min:1', 'max:10'], 'subject_ids.*' => ['integer', 'exists:research_subjects,id'],
            'skill_ids' => ['nullable', 'array', 'max:20'], 'skill_ids.*' => ['integer', 'exists:skills,id'],
            'keywords' => ['nullable'],
            'contributors' => ['required', 'array', 'min:1', 'max:50'],
            'contributors.*.display_name' => ['required', 'string', 'max:255'],
            'contributors.*.given_name' => ['nullable', 'string', 'max:120'], 'contributors.*.family_name' => ['nullable', 'string', 'max:120'],
            'contributors.*.role' => ['required', Rule::in(['author', 'editor', 'supervisor', 'translator', 'contributor'])],
            'contributors.*.orcid' => ['nullable', 'regex:/^(https:\/\/orcid\.org\/)?\d{4}-\d{4}-\d{4}-\d{3}[\dX]$/i'],
            'contributors.*.is_corresponding' => ['nullable', 'boolean'],
            'contributors.*.affiliations' => ['nullable', 'array', 'max:10'],
            'contributors.*.affiliations.*.name' => ['required', 'string', 'max:255'],
            'contributors.*.affiliations.*.department' => ['nullable', 'string', 'max:255'],
            'contributors.*.affiliations.*.country' => ['nullable', 'string', 'size:2'],
            'contributors.*.affiliations.*.ror_id' => ['nullable', 'regex:#^(https://ror\.org/)?[0-9a-z]{9}$#i'],
            'identifiers' => ['nullable', 'array', 'max:20'],
            'identifiers.*.scheme' => ['required', Rule::in(['doi', 'isbn', 'issn', 'pmid', 'handle', 'other'])],
            'identifiers.*.value' => ['required', 'string', 'max:255'],
        ];
    }
}
