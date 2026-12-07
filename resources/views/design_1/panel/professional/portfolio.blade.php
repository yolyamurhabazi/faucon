@extends('design_1.panel.layouts.panel')

@section('content')
    <div class="row">
        <div class="col-12 col-lg-7">
            <div class="bg-white rounded-16 p-20">
                <div class="d-flex justify-content-between align-items-center"><h2 class="font-18 font-weight-bold">{{ trans('professional.portfolio') }}</h2><x-action-button tag="a" icon="eye" :label="trans('professional.view_public_portfolio')" href="{{ $profile->public_url }}" target="_blank" class="btn btn-sm btn-outline-primary" icon-size="16" /></div>
                <form action="/panel/professional/portfolio" method="post" class="mt-20">@csrf
                    <div class="form-group"><label class="form-group-label">URL</label><input name="slug" class="form-control" value="{{ old('slug',$profile->slug) }}"></div>
                    <div class="form-group"><label class="form-group-label">{{ trans('auth.name') }}</label><input name="professional_title" class="form-control" value="{{ old('professional_title',$profile->professional_title) }}"></div>
                    <div class="form-group"><label class="form-group-label">{{ trans('public.summary') }}</label><textarea name="summary" rows="6" class="form-control">{{ old('summary',$profile->summary) }}</textarea></div>
                    <div class="row"><div class="col-md-6 form-group"><label class="form-group-label">{{ trans('professional.open_to_work') }}</label><select name="availability" class="form-control">@foreach(['unavailable','open_to_work','open_to_freelance','open_to_both'] as $status)<option value="{{ $status }}" @selected($profile->availability===$status)>{{ trans('professional.'.$status) }}</option>@endforeach</select></div><div class="col-md-6 form-group"><label class="form-group-label">{{ trans('update.location') }}</label><input name="location" class="form-control" value="{{ $profile->location }}"></div></div>
                    <div class="row"><div class="col-md-6 form-group"><label class="form-group-label">{{ trans('update.work_arrangement') }}</label><select name="preferred_work_arrangement" class="form-control"><option value=""></option>@foreach(['remote','hybrid','on_site'] as $value)<option @selected($profile->preferred_work_arrangement===$value) value="{{ $value }}">{{ ucfirst(str_replace('_',' ',$value)) }}</option>@endforeach</select></div><div class="col-md-6 form-group"><label class="form-group-label">{{ trans('admin/main.currency') }}</label><input name="preferred_currency" maxlength="3" class="form-control" value="{{ $profile->preferred_currency }}"></div></div>
                    <label class="d-flex align-items-center gap-8 mb-12"><input type="checkbox" name="is_public" value="1" @checked($profile->is_public)> <span>{{ trans('public.public') }}</span></label>
                    <label class="d-flex align-items-center gap-8 mb-20"><input type="checkbox" name="analytics_consent" value="1" @checked($profile->analytics_consent)> <span>Analytics consent</span></label>
                    <x-action-button icon="edit-2" :label="trans('public.save')" class="btn btn-primary" />
                </form>
            </div>
        </div>
        <div class="col-12 col-lg-5 mt-20 mt-lg-0">
            <div class="bg-white rounded-16 p-20"><h3 class="font-16 font-weight-bold">QR Portfolio</h3><div class="d-flex-center mt-16"><img width="180" height="180" src="/qr/{{ $profile->public_id }}/image.svg" alt="QR"></div><div class="font-12 text-gray-500 text-center mt-8">{{ url('/qr/'.$profile->public_id) }}</div></div>
            <div class="bg-white rounded-16 p-20 mt-20"><h3 class="font-16 font-weight-bold">{{ trans('professional.skills') }}</h3>
                <form action="/panel/professional/skills" method="post" class="mt-16">@csrf<div class="form-group"><select name="skill_id" class="form-control">@foreach($skillCatalog as $item)<option value="{{ $item->id }}">{{ $item->title }}</option>@endforeach</select></div><div class="row"><div class="col-6"><select name="level" class="form-control">@for($i=1;$i<=4;$i++)<option value="{{ $i }}">Level {{ $i }}</option>@endfor</select></div><div class="col-6"><select name="status" class="form-control"><option value="declared">Declared</option><option value="learning">Learning</option></select></div></div><x-action-button icon="user-add" :label="trans('public.add')" class="btn btn-outline-primary btn-block mt-12" /></form>
                @foreach($skills as $skill)<div class="d-flex justify-content-between align-items-center mt-16"><div><span class="font-13 font-weight-bold">{{ $skill->title }}</span><div class="font-10 text-gray-500">{{ $skill->pivot->status }} · {{ $skill->pivot->progress }}%</div></div><form action="/panel/professional/skills/{{ $skill->id }}/visibility" method="post">@csrf<button class="btn-transparent text-gray-500">{{ $skill->pivot->is_visible ? 'Visible' : 'Hidden' }}</button></form></div>@endforeach
            </div>
        </div>
    </div>
@endsection
