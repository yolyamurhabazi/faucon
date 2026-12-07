@extends('admin.layouts.app')

@section('content')
<section class="section">
    <div class="section-header"><h1>{{ $pageTitle }}</h1></div>
    <div class="section-body">
        <div class="row">
            <div class="col-12 col-lg-8">
                <div class="card">
                    <div class="card-header"><h4>{{ trans('research.moderation_queue') }}</h4></div>
                    <div class="card-body">
                        @forelse($queue as $record)
                            <div class="border-bottom pb-4 mb-4">
                                <div class="d-flex justify-content-between">
                                    <div><strong>{{ $record->title }}</strong><div class="text-small text-gray-500">{{ $record->owner->full_name }} · {{ trans('research.type_'.$record->type) }} · {{ optional($record->submitted_at)->diffForHumans() }}</div></div>
                                    <span class="badge badge-warning">{{ trans('research.status_'.$record->status) }}</span>
                                </div>
                                <p class="mt-2">{{ Str::limit(strip_tags((string) $record->abstract), 220) }}</p>
                                <form action="{{ getAdminPanelUrl('/research/records/'.$record->public_id.'/decision') }}" method="post" class="row align-items-end">@csrf
                                    <div class="col-12 col-md-3"><select name="decision" class="form-control"><option value="approve">{{ trans('research.decision_approve') }}</option><option value="request_changes">{{ trans('research.decision_request_changes') }}</option><option value="reject">{{ trans('research.decision_reject') }}</option></select></div>
                                    <div class="col-12 col-md-7"><textarea name="reason" class="form-control" rows="2" placeholder="{{ trans('research.decision_reason') }}"></textarea></div>
                                    <div class="col-12 col-md-2"><button class="btn btn-primary btn-block">{{ trans('public.apply') }}</button></div>
                                </form>
                            </div>
                        @empty
                            <p class="text-gray-500">{{ trans('research.queue_empty') }}</p>
                        @endforelse
                    </div>
                    <div class="card-footer">{{ $queue->links() }}</div>
                </div>
            </div>
            <div class="col-12 col-lg-4">
                <div class="card">
                    <div class="card-header"><h4>{{ trans('research.repository_settings') }}</h4></div>
                    <div class="card-body">
                        <form action="{{ getAdminPanelUrl('/research/settings') }}" method="post">@csrf
                            <div class="form-group"><label>{{ trans('research.max_file_size_mb') }}</label><input type="number" name="max_file_size_mb" value="{{ data_get($settings, 'max_file_size_mb') }}" class="form-control"></div>
                            <div class="form-group"><label>{{ trans('research.max_files_per_version') }}</label><input type="number" name="max_files_per_version" value="{{ data_get($settings, 'max_files_per_version') }}" class="form-control"></div>
                            <div class="form-group"><label>{{ trans('research.max_records_per_user') }}</label><input type="number" name="max_records_per_user" value="{{ data_get($settings, 'max_records_per_user') }}" class="form-control"></div>
                            <div class="form-group"><label>{{ trans('research.max_embargo_months') }}</label><input type="number" name="max_embargo_months" value="{{ data_get($settings, 'max_embargo_months') }}" class="form-control"></div>
                            <div class="form-group"><label>{{ trans('research.supplementary_extensions') }}</label><textarea name="supplementary_extensions" class="form-control">{{ implode(', ', data_get($settings, 'supplementary_extensions', [])) }}</textarea></div>
                            <div class="form-group"><label>{{ trans('research.allowed_licenses') }}</label><textarea name="allowed_licenses" class="form-control">{{ implode(', ', data_get($settings, 'allowed_licenses', [])) }}</textarea></div>
                            <div class="form-group"><label>{{ trans('research.oai_repository_name') }}</label><input name="oai_repository_name" value="{{ data_get($settings, 'oai_repository_name') }}" class="form-control"></div>
                            <div class="form-group"><label>{{ trans('research.oai_admin_email') }}</label><input type="email" name="oai_admin_email" value="{{ data_get($settings, 'oai_admin_email') }}" class="form-control"></div>
                            @foreach(['require_antivirus','submission_requires_verified_user','comments_require_moderation'] as $option)<label class="d-flex align-items-center mb-3"><input type="checkbox" name="{{ $option }}" value="1" @checked(data_get($settings, $option))><span class="ml-2">{{ trans('research.'.$option) }}</span></label>@endforeach
                            <button class="btn btn-primary">{{ trans('public.save') }}</button>
                        </form>
                    </div>
                </div>
            </div>
        </div>

        <div class="card">
            <div class="card-header"><h4>{{ trans('research.published_governance') }}</h4></div>
            <div class="card-body">
                @forelse($publishedRecords as $record)
                    <div class="row align-items-center border-bottom pb-3 mb-3">
                        <div class="col-12 col-lg-5"><a href="{{ $record->canonical_url }}" target="_blank"><strong>{{ $record->title }}</strong></a><div class="text-small text-gray-500">{{ $record->owner->full_name }} · {{ trans('research.status_'.$record->status) }}</div></div>
                        <div class="col-12 col-lg-7"><form action="{{ getAdminPanelUrl('/research/records/'.$record->public_id.'/decision') }}" method="post" class="row align-items-end">@csrf
                            <div class="col-4"><select name="decision" class="form-control">@if($record->status === 'published')<option value="withdraw">{{ trans('research.decision_withdraw') }}</option>@endif<option value="retract">{{ trans('research.decision_retract') }}</option></select></div>
                            <div class="col-6"><input name="reason" class="form-control" placeholder="{{ trans('research.decision_reason') }}" required></div>
                            <div class="col-2"><button class="btn btn-danger btn-block">{{ trans('public.apply') }}</button></div>
                        </form></div>
                    </div>
                @empty
                    <p class="text-gray-500">{{ trans('research.no_published_records') }}</p>
                @endforelse
            </div>
        </div>

        <div class="card">
            <div class="card-header"><h4>{{ trans('research.file_quarantine') }}</h4></div>
            <div class="card-body">@forelse($scanFiles as $file)<div class="d-flex justify-content-between align-items-start border-bottom pb-3 mb-3"><div><strong>{{ $file->version?->record?->title ?: trans('research.unknown_record') }}</strong><div class="text-small text-gray-500">{{ $file->original_name }} · SHA-256 {{ Str::limit($file->checksum_sha256, 16, '') }}</div>@if($file->scan_message)<div class="text-small mt-1">{{ $file->scan_message }}</div>@endif</div><span class="badge badge-{{ $file->virus_scan_status==='infected'?'danger':'warning' }}">{{ $file->virus_scan_status }}</span></div>@empty<p class="text-gray-500">{{ trans('research.quarantine_empty') }}</p>@endforelse</div>
        </div>

        <div class="row">
            <div class="col-12 col-lg-5"><div class="card"><div class="card-header"><h4>{{ trans('research.add_subject') }}</h4></div><div class="card-body"><form action="{{ getAdminPanelUrl('/research/subjects') }}" method="post">@csrf<div class="form-group"><label>Slug</label><input name="slug" class="form-control"></div>@foreach(['en','fr'] as $locale)<div class="form-group"><label>{{ trans('research.title') }} {{ strtoupper($locale) }}</label><input name="title_{{ $locale }}" class="form-control" required></div><div class="form-group"><label>{{ trans('research.description') }} {{ strtoupper($locale) }}</label><textarea name="description_{{ $locale }}" class="form-control"></textarea></div>@endforeach<div class="form-group"><label>{{ trans('research.subject_synonyms') }}</label><textarea name="synonyms" class="form-control" placeholder="AI; artificial intelligence"></textarea></div><button class="btn btn-primary">{{ trans('public.save') }}</button></form></div></div></div>
            <div class="col-12 col-lg-7"><div class="card"><div class="card-header"><h4>{{ trans('research.subjects') }}</h4></div><div class="table-responsive"><table class="table table-striped"><thead><tr><th>{{ trans('research.title') }}</th><th>Slug</th><th>{{ trans('research.publications') }}</th><th>{{ trans('research.status') }}</th></tr></thead><tbody>@foreach($subjects as $subject)<tr><td>{{ $subject->title }}</td><td>{{ $subject->slug }}</td><td>{{ $subject->records_count }}</td><td>{{ $subject->active ? 'Active' : 'Inactive' }}</td></tr>@endforeach</tbody></table></div></div></div>
        </div>
    </div>
</section>
@endsection
