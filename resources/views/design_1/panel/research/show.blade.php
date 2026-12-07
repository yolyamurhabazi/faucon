@extends('design_1.panel.layouts.panel')
@section('content')
<div class="d-flex flex-wrap align-items-center justify-content-between gap-12"><div><a href="/panel/research" class="font-12 text-primary">← {{ trans('research.my_research') }}</a><h1 class="font-24 font-weight-bold mt-8">{{ $record->title }}</h1></div><span class="badge badge-{{ $record->status==='published'?'success':($record->status==='rejected'?'danger':'gray') }}">{{ trans('research.status_'.$record->status) }}</span></div>
@if($errors->any())<div class="alert alert-danger mt-20"><ul class="mb-0">@foreach($errors->all() as $error)<li>{{ $error }}</li>@endforeach</ul></div>@endif
<div class="row"><div class="col-12 col-xl-8 mt-24"><div class="bg-white rounded-16 p-20"><h2 class="font-18 font-weight-bold">{{ trans('research.metadata') }}</h2>@if(in_array($record->status,['draft','changes_requested']))<div class="mt-20">@include('design_1.panel.research._form')</div>@else<p class="font-13 text-gray-500 mt-16">{{ trans('research.metadata_locked_after_submission') }}</p>@endif</div></div>
<div class="col-12 col-xl-4 mt-24"><div class="bg-white rounded-16 p-20"><h2 class="font-18 font-weight-bold">{{ trans('research.workflow') }}</h2>
    @if(in_array($record->status,['draft','changes_requested']))<form action="/panel/research/{{ $record->public_id }}/submit" method="post" class="mt-16">@csrf<button class="btn btn-primary btn-block">{{ trans('research.submit_for_review') }}</button></form>@endif
    @foreach($record->editorialDecisions as $decision)<div class="border-bottom-gray-200 py-12"><div class="d-flex justify-content-between"><strong class="font-12">{{ trans('research.decision_'.$decision->decision) }}</strong><span class="font-10 text-gray-500">{{ $decision->created_at->diffForHumans() }}</span></div>@if($decision->reason)<p class="font-11 text-gray-600 mt-4">{{ $decision->reason }}</p>@endif</div>@endforeach
    @if(in_array($record->status,['draft','changes_requested']))<h3 class="font-15 font-weight-bold mt-20">{{ trans('research.upload_file') }}</h3><form action="/panel/research/{{ $record->public_id }}/files" method="post" enctype="multipart/form-data" class="mt-12">@csrf<input type="file" name="file" class="form-control" required><div class="row mt-8"><div class="col-6"><select name="role" class="form-control"><option value="primary">{{ trans('research.primary_file') }}</option><option value="supplement">{{ trans('research.supplement') }}</option><option value="dataset">{{ trans('research.type_dataset') }}</option></select></div><div class="col-6"><select name="access_level" class="form-control"><option value="inherit">{{ trans('research.inherit_access') }}</option><option value="public">{{ trans('research.access_public') }}</option><option value="authenticated">{{ trans('research.access_authenticated') }}</option><option value="private">{{ trans('research.access_private') }}</option></select></div></div><button class="btn btn-outline-primary btn-block mt-10">{{ trans('research.upload') }}</button></form>@endif
    <h3 class="font-15 font-weight-bold mt-20">{{ trans('research.files_and_versions') }}</h3>@foreach($record->versions as $version)<div class="rounded-12 border-gray-200 p-12 mt-10"><strong>v{{ $version->version_number }}</strong><span class="font-10 text-gray-500 ml-8">{{ $version->status }}</span>@foreach($version->files as $file)<div class="font-11 text-gray-600 mt-8 text-break">{{ $file->original_name }} · {{ $file->virus_scan_status }}</div>@endforeach</div>@endforeach
    @if(in_array($record->status,['draft','changes_requested']))<form action="/panel/research/{{ $record->public_id }}/versions" method="post" class="mt-16">@csrf<textarea name="change_summary" class="form-control" rows="2" placeholder="{{ trans('research.change_summary') }}" required></textarea><button class="btn btn-outline-primary btn-block mt-8">{{ trans('research.create_version') }}</button></form>@endif
</div></div></div>
<div class="bg-white rounded-16 p-20 mt-24">
    <h2 class="font-18 font-weight-bold">{{ trans('research.references') }}</h2>
    @forelse($record->references as $reference)
        <div class="d-flex align-items-start justify-content-between gap-12 py-12 border-bottom-gray-200">
            <div class="font-13 text-gray-600"><strong>{{ $reference->position }}.</strong> {{ $reference->raw_citation }} @if($reference->doi)<a href="https://doi.org/{{ $reference->doi }}" target="_blank" rel="noopener noreferrer">DOI</a>@endif</div>
            @if(in_array($record->status,['draft','changes_requested']))
                <form action="/panel/research/{{ $record->public_id }}/references/{{ $reference->id }}" method="post">@csrf @method('delete')<button class="btn btn-sm btn-outline-danger">{{ trans('public.delete') }}</button></form>
            @endif
        </div>
    @empty
        <p class="font-13 text-gray-500 mt-12">{{ trans('research.no_references') }}</p>
    @endforelse
    @if(in_array($record->status,['draft','changes_requested']))
        <form action="/panel/research/{{ $record->public_id }}/references" method="post" class="mt-20">@csrf
            <div class="row">
                <div class="col-12 col-lg-6"><label class="form-label">{{ trans('research.raw_citation') }} *</label><textarea name="raw_citation" rows="3" class="form-control" required></textarea></div>
                <div class="col-12 col-lg-3 mt-12 mt-lg-0"><label class="form-label">DOI</label><input name="doi" class="form-control"><label class="form-label mt-12">{{ trans('research.reference_year') }}</label><input type="number" min="1000" max="2100" name="publication_year" class="form-control"></div>
                <div class="col-12 col-lg-3 mt-12 mt-lg-0"><label class="form-label">URL</label><input type="url" name="url" class="form-control"><label class="form-label mt-12">{{ trans('research.reference_authors') }}</label><input name="authors" class="form-control" placeholder="Nom; Nom"></div>
            </div>
            <button class="btn btn-outline-primary mt-12">{{ trans('research.add_reference') }}</button>
        </form>
    @endif
</div>
<div class="bg-white rounded-16 p-20 mt-24">
    <h2 class="font-18 font-weight-bold">{{ trans('research.related_works') }}</h2>
    @foreach($record->relations as $relation)<div class="d-flex align-items-center justify-content-between gap-12 py-10 border-bottom-gray-200"><div class="font-13"><span class="badge badge-gray">{{ trans('research.relation_'.$relation->relation_type) }}</span> {{ $relation->relatedRecord?->title ?: ($relation->external_identifier ?: $relation->external_url) }}</div>@if(in_array($record->status,['draft','changes_requested']))<form action="/panel/research/{{ $record->public_id }}/relations/{{ $relation->id }}" method="post">@csrf @method('delete')<button class="btn btn-sm btn-outline-danger">{{ trans('public.delete') }}</button></form>@endif</div>@endforeach
    @if(in_array($record->status,['draft','changes_requested']))<form action="/panel/research/{{ $record->public_id }}/relations" method="post" class="row align-items-end mt-16">@csrf
        <div class="col-12 col-md-3"><label class="form-label">{{ trans('research.relation_role') }}</label><select name="relation_type" class="form-control">@foreach(['new_version_of','chapter_of','translation_of','cites','supplements','corrects','retracts'] as $type)<option value="{{ $type }}">{{ trans('research.relation_'.$type) }}</option>@endforeach</select></div>
        <div class="col-12 col-md-3 mt-12 mt-md-0"><label class="form-label">{{ trans('research.related_public_id') }}</label><input name="related_public_id" class="form-control" placeholder="UUID"></div>
        <div class="col-12 col-md-3 mt-12 mt-md-0"><label class="form-label">{{ trans('research.external_identifier') }}</label><input name="external_identifier" class="form-control"></div>
        <div class="col-12 col-md-3 mt-12 mt-md-0"><label class="form-label">URL</label><input type="url" name="external_url" class="form-control"></div>
        <div class="col-12 mt-12"><button class="btn btn-outline-primary">{{ trans('research.add_relation') }}</button></div>
    </form>@endif
</div>
<div class="bg-white rounded-16 p-20 mt-24">
    <h2 class="font-18 font-weight-bold">{{ trans('research.lms_integrations') }}</h2>
    <div class="row mt-12">
        @foreach([['course',$record->courses],['project',$record->projects],['startup',$record->startups]] as [$linkType,$links])
            @foreach($links as $linked)<div class="col-12 col-md-4 mt-8"><div class="d-flex align-items-center justify-content-between border-gray-200 rounded-12 p-12"><div><span class="badge badge-gray">{{ trans('research.link_'.$linkType) }}</span><div class="font-12 font-weight-bold mt-4">{{ $linkType==='startup' ? $linked->name : $linked->title }}</div><div class="font-10 text-gray-500">{{ trans('research.relation_'.$linked->pivot->relation_role) }}</div></div><form action="/panel/research/{{ $record->public_id }}/links" method="post">@csrf @method('delete')<input type="hidden" name="target_type" value="{{ $linkType }}"><input type="hidden" name="target_id" value="{{ $linkType==='course' ? $linked->id : $linked->public_id }}"><button class="btn btn-sm btn-outline-danger">×</button></form></div></div>@endforeach
        @endforeach
    </div>
    @if($linkableCourses->isNotEmpty() || $linkableProjects->isNotEmpty() || $linkableStartups->isNotEmpty())
        <form action="/panel/research/{{ $record->public_id }}/links" method="post" class="row align-items-end mt-16">@csrf
            <div class="col-12 col-md-3"><label class="form-label">{{ trans('research.resource_type') }}</label><select name="target_type" class="form-control js-research-target-type">@if($linkableCourses->isNotEmpty())<option value="course">{{ trans('research.link_course') }}</option>@endif @if($linkableProjects->isNotEmpty())<option value="project">{{ trans('research.link_project') }}</option>@endif @if($linkableStartups->isNotEmpty())<option value="startup">{{ trans('research.link_startup') }}</option>@endif</select></div>
            <div class="col-12 col-md-5 mt-12 mt-md-0"><label class="form-label">{{ trans('research.linked_resource') }}</label><select name="target_id" class="form-control js-research-target-id" required>@foreach($linkableCourses as $course)<option data-type="course" value="{{ $course->id }}">{{ $course->title }}</option>@endforeach @foreach($linkableProjects as $project)<option data-type="project" value="{{ $project->public_id }}" hidden>{{ $project->title }}</option>@endforeach @foreach($linkableStartups as $startup)<option data-type="startup" value="{{ $startup->public_id }}" hidden>{{ $startup->name }}</option>@endforeach</select></div>
            <div class="col-8 col-md-2 mt-12 mt-md-0"><label class="form-label">{{ trans('research.relation_role') }}</label><select name="relation_role" class="form-control">@foreach(['reference','resource','evidence','output'] as $role)<option value="{{ $role }}">{{ trans('research.relation_'.$role) }}</option>@endforeach</select></div>
            <div class="col-4 col-md-2 mt-12 mt-md-0"><button class="btn btn-outline-primary btn-block">{{ trans('research.link_resource') }}</button></div>
        </form>
    @endif
</div>
@endsection

@push('scripts_bottom')
<script>(function(){var type=document.querySelector('.js-research-target-type'),target=document.querySelector('.js-research-target-id');if(!type||!target)return;function sync(){var first=null;Array.from(target.options).forEach(function(option){var show=option.dataset.type===type.value;option.hidden=!show;option.disabled=!show;if(show&&!first)first=option;});if(first)target.value=first.value;}type.addEventListener('change',sync);sync();})();</script>
@endpush
